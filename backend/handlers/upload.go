package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"backend_engine/backend/inventory"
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

	if vmAlias == "" || remotePath == "" {
		sendError(w, "Missing vm_alias or remote_path in request form", nil, http.StatusBadRequest)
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

	// Connect to VM via SSH
	client, err := ssh_client.Connect(vm)
	if err != nil {
		// Attempting connection cleanup on remote server
		os.Remove(localZipPath)
		sendError(w, "Failed to connect to VM via SSH", err, http.StatusInternalServerError)
		return
	}
	defer client.Close()

	// Transfer and Extract
	err = ssh_client.TransferAndExtract(client, localZipPath, remotePath)
	if err != nil {
		os.Remove(localZipPath) // Cleanup
		sendError(w, "Failed during transfer/extract process on VM", err, http.StatusInternalServerError)
		return
	}

	// Clean up temp file locally
	os.Remove(localZipPath)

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
		"status": "error",
		"message": message,
		"details": errStr,
	})
}
