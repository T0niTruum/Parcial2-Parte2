package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"backend_engine/backend/inventory"
	"backend_engine/backend/service_gen"
	"backend_engine/backend/ssh_client"
)

// UploadHandler struct encapsulates the handler dependencies
type UploadHandler struct {
	InventoryManager *inventory.Manager
	UploadDir        string
}

// HandleUpload is the main entry point for the HTTP request
func (uh *UploadHandler) HandleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Limit upload size (e.g., 50 MB max memory before it writes to temp files)
	err := r.ParseMultipartForm(50 << 20)
	if err != nil {
		sendError(w, "Error parsing multipart form", err, http.StatusBadRequest)
		return
	}

	// Get form values
	vmAlias := r.FormValue("vm_alias")
	remotePath := r.FormValue("remote_path")
	parameters := r.FormValue("parameters")
	executableName := r.FormValue("executable_name")
	daemonName := r.FormValue("daemon_name")

	if vmAlias == "" || remotePath == "" || executableName == "" || daemonName == "" {
		sendError(w, "Missing required fields in request form", nil, http.StatusBadRequest)
		return
	}

	// Retrieve VM from inventory
	vm, exists := uh.InventoryManager.GetVM(vmAlias)
	if !exists {
		sendError(w, fmt.Sprintf("VM with alias '%s' not found", vmAlias), nil, http.StatusNotFound)
		return
	}

	// Retrieve the file from form data
	file, handler, err := r.FormFile("file")
	if err != nil {
		sendError(w, "Error retrieving file from form", err, http.StatusBadRequest)
		return
	}
	defer file.Close()

	if filepath.Ext(handler.Filename) != ".zip" {
		sendError(w, "Only .zip files are allowed", nil, http.StatusBadRequest)
		return
	}

	// Create local upload folder if it doesn't exist
	if err := os.MkdirAll(uh.UploadDir, 0755); err != nil {
		sendError(w, "Failed to create local temp uploads directory", err, http.StatusInternalServerError)
		return
	}

	// Create local file to hold the upload
	localZipPath := filepath.Join(uh.UploadDir, handler.Filename)
	dst, err := os.Create(localZipPath)
	if err != nil {
		sendError(w, "Failed to create local destination file", err, http.StatusInternalServerError)
		return
	}

	// Copy data to local file
	if _, err := io.Copy(dst, file); err != nil {
		dst.Close()
		sendError(w, "Failed to save file to local disk", err, http.StatusInternalServerError)
		return
	}
	dst.Close()

	// Generate the systemd service file locally
	svcConfig := service_gen.ServiceConfig{
		ServiceName:      daemonName,
		Description:      fmt.Sprintf("Service for %s", executableName),
		WorkingDirectory: remotePath,
		ExecStart:        fmt.Sprintf("%s/%s %s", remotePath, executableName, parameters),
	}
	localSvcPath := filepath.Join(uh.UploadDir, daemonName)
	if err := service_gen.GenerateServiceFile(svcConfig, localSvcPath); err != nil {
		os.Remove(localZipPath)
		sendError(w, "Failed to generate systemd service file", err, http.StatusInternalServerError)
		return
	}

	// Connect to VM via SSH
	client, err := ssh_client.Connect(vm)
	if err != nil {
		os.Remove(localZipPath)
		os.Remove(localSvcPath)
		sendError(w, "Failed to connect to VM via SSH", err, http.StatusInternalServerError)
		return
	}
	defer client.Close()

	// Transfer, Extract and setup Systemd
	err = ssh_client.TransferExtractAndSetupSystemd(client, localZipPath, localSvcPath, remotePath, daemonName, executableName)
	if err != nil {
		os.Remove(localZipPath)
		os.Remove(localSvcPath)
		sendError(w, "Failed during transfer and systemd setup process on VM", err, http.StatusInternalServerError)
		return
	}

	// Clean up temp files locally
	os.Remove(localZipPath)
	os.Remove(localSvcPath)

	// Send success response
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": fmt.Sprintf("File successfully deployed and extracted to %s on %s", remotePath, vmAlias),
	})
}

// sendError forms a unified JSON error response
func sendError(w http.ResponseWriter, message string, err error, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	errStr := ""
	if err != nil {
		errStr = err.Error()
	}
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "error",
		"message": message,
		"details": errStr,
	})
}
