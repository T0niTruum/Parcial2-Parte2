package handlers

import (
	"encoding/json"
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
		"status": "success",
		"output": output,
		"ssh_error": errStr,
	})
}
