package handlers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"

	"backend_engine/backend/inventory"
	"backend_engine/backend/ssh_client"
)

type SystemctlHandler struct {
	InventoryManager *inventory.Manager
}

type ActionRequest struct {
	VMAlias     string `json:"vm_alias"`
	ServiceName string `json:"service_name"`
	Action      string `json:"action"` // start, stop, restart, enable, disable
}

func (h *SystemctlHandler) HandleAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendError(w, "Method not allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	var req ActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendError(w, "Invalid JSON body", err, http.StatusBadRequest)
		return
	}

	if req.VMAlias == "" || req.ServiceName == "" || req.Action == "" {
		sendError(w, "Missing fields", nil, http.StatusBadRequest)
		return
	}

	vm, exists := h.InventoryManager.GetVM(req.VMAlias)
	if !exists {
		sendError(w, "VM not found", nil, http.StatusNotFound)
		return
	}

	client, err := ssh_client.Connect(vm)
	if err != nil {
		sendError(w, "Failed to connect via SSH", err, http.StatusInternalServerError)
		return
	}
	defer client.Close()

	var actionErr error
	switch req.Action {
	case "start":
		actionErr = ssh_client.SystemctlStart(client, req.ServiceName)
	case "stop":
		actionErr = ssh_client.SystemctlStop(client, req.ServiceName)
	case "restart":
		actionErr = ssh_client.SystemctlRestart(client, req.ServiceName)
	case "enable":
		actionErr = ssh_client.SystemctlEnable(client, req.ServiceName)
	case "disable":
		actionErr = ssh_client.SystemctlDisable(client, req.ServiceName)
	default:
		sendError(w, "Invalid action", nil, http.StatusBadRequest)
		return
	}

	if actionErr != nil {
		sendError(w, "Syscall action failed", actionErr, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": "Action '" + req.Action + "' successfully executed.",
	})
}

func (h *SystemctlHandler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendError(w, "Method not allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	vmAlias := r.URL.Query().Get("vm")
	serviceName := r.URL.Query().Get("service")

	if vmAlias == "" || serviceName == "" {
		sendError(w, "Missing query parameters", nil, http.StatusBadRequest)
		return
	}

	vm, exists := h.InventoryManager.GetVM(vmAlias)
	if !exists {
		sendError(w, "VM not found", nil, http.StatusNotFound)
		return
	}

	client, err := ssh_client.Connect(vm)
	if err != nil {
		sendError(w, "Failed to connect via SSH", err, http.StatusInternalServerError)
		return
	}
	defer client.Close()

	output, traceErr := ssh_client.SystemctlStatus(client, serviceName)
	// We do not fail entirely on traceErr because systemctl status can return non-zero exit mode
	// when the service is fully stopped but we still want the printed status payload.

	errStr := ""
	if traceErr != nil {
		errStr = traceErr.Error()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "success",
		"output":    output,
		"ssh_error": errStr,
	})
}

// HandleLogStream opens a long-lived text/event-stream connection representing a `tail -f` output
func (h *SystemctlHandler) HandleLogStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	vmAlias := r.URL.Query().Get("vm")
	logFilePath := r.URL.Query().Get("file")

	if vmAlias == "" || logFilePath == "" {
		fmt.Fprintf(w, "data: Falta el nombre del nodo o la ruta del archivo.\n\n")
		flusher.Flush()
		return
	}

	vm, exists := h.InventoryManager.GetVM(vmAlias)
	if !exists {
		fmt.Fprintf(w, "data: Nodo no encontrado.\n\n")
		flusher.Flush()
		return
	}

	client, err := ssh_client.Connect(vm)
	if err != nil {
		fmt.Fprintf(w, "data: Error conectando: %v\n\n", err)
		flusher.Flush()
		return
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		fmt.Fprintf(w, "data: Error creando sesion: %v\n\n", err)
		flusher.Flush()
		return
	}
	defer session.Close()

	stdout, err := session.StdoutPipe()
	if err != nil {
		fmt.Fprintf(w, "data: Fallo tubería stdout: %v\n\n", err)
		flusher.Flush()
		return
	}

	// This exactly simulates: tail -f [path] (or tail -n 20 -f if we want some old context)
	err = session.Start(fmt.Sprintf("tail -n 20 -f %s", logFilePath))
	if err != nil {
		fmt.Fprintf(w, "data: Fallo iniciar el proceso tail: %v\n\n", err)
		flusher.Flush()
		return
	}

	// Make sure process quits when user closes the webpage
	ctx := r.Context()
	go func() {
		<-ctx.Done()
		session.Close() // this breaks the pipe, scanner exits
	}()

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		fmt.Fprintf(w, "data: %s\n\n", line)
		flusher.Flush()
	}

	// When tail ends (e.g. process killed on VM or connection drop via context finish)
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(w, "data: [Error en lectura]: %v\n\n", err)
		flusher.Flush()
	}
}
