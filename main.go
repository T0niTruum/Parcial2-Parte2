package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"backend_engine/backend/handlers"
	"backend_engine/backend/inventory"
	"backend_engine/backend/vbox"
)

func main() {
	// Initialize Inventory Manager
	invManager, err := inventory.NewManager("vms.json")
	if err != nil {
		log.Fatalf("Failed to initialize inventory manager: %v\n", err)
	}

	// For testing purposes, you could add an initial mock VM if empty
	if len(invManager.ListVMs()) == 0 {
		fmt.Println("No VMs found in vms.json. Adding a sample test VM...")
		sample := inventory.VM{
			Alias:          "vm-test",
			IP:             "192.168.1.100",
			User:           "root",
			PrivateKeyPath: "/path/to/private/key",
		}
		invManager.AddVM(sample)
	}

	// Initialize Handlers
	uploadHandler := &handlers.UploadHandler{
		InventoryManager: invManager,
		UploadDir:        "uploads",
	}

	sysctlHandler := &handlers.SystemctlHandler{
		InventoryManager: invManager,
	}

	// Setup Server routes
	mux := http.NewServeMux()

	// API Mappings
	mux.HandleFunc("/api/upload", uploadHandler.HandleUpload)
	mux.HandleFunc("/api/service/action", sysctlHandler.HandleAction)
	mux.HandleFunc("/api/service/status", sysctlHandler.HandleStatus)
	mux.HandleFunc("/api/service/log", sysctlHandler.HandleLogStream)

	// Modified /api/vms: Synchronize dynamically with VBoxManage before responding
	mux.HandleFunc("/api/vms", func(w http.ResponseWriter, r *http.Request) {
		// 1. Fetch system VMs from VBoxManage
		vmsVbox, err := vbox.ListLocalVMs()
		if err == nil {
			// 2. Cross-reference with our Inventory
			for _, vmName := range vmsVbox {
				if _, exists := invManager.GetVM(vmName); !exists {
					// Add an empty template so it shows up in vms.json for the user to edit later
					emptyTpl := inventory.VM{
						Alias:          vmName,
						IP:             "REPLACE_WITH_IP",
						User:           "vagrant",
						PrivateKeyPath: "C:\\path\\to\\private\\key",
					}
					invManager.AddVM(emptyTpl)
				}
			}
		}

		// 3. Return the fully synchronized list
		vms := invManager.ListVMs()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(vms)
	})

	// Static files for Frontend UI
	fs := http.FileServer(http.Dir("./frontend"))
	mux.Handle("/", fs)

	fmt.Println("Server is running on port 8080...")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
