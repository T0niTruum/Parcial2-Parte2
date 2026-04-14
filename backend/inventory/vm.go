package inventory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// VM represents a Virtual Machine configuration.
type VM struct {
	Alias          string `json:"alias"`
	IP             string `json:"ip"`
	User           string `json:"user"`
	PrivateKeyPath string `json:"private_key_path"`
}

// Manager handles the Virtual Machine inventory.
type Manager struct {
	mu       sync.RWMutex
	vms      map[string]VM
	filePath string
}

// NewManager creates a new VM manager, loading data from disk if the file exists.
func NewManager(filePath string) (*Manager, error) {
	m := &Manager{
		vms:      make(map[string]VM),
		filePath: filePath,
	}

	if err := m.Load(); err != nil {
		return nil, fmt.Errorf("failed to load inventory: %v", err)
	}

	return m, nil
}

// Load reads the VMs from the JSON file.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// If file doesn't exist, we start with an empty map.
	if _, err := os.Stat(m.filePath); os.IsNotExist(err) {
		m.vms = make(map[string]VM)
		return nil
	}

	data, err := os.ReadFile(m.filePath)
	if err != nil {
		return err
	}

	if len(data) == 0 {
		m.vms = make(map[string]VM)
		return nil
	}

	return json.Unmarshal(data, &m.vms)
}

// Save writes the current VM map to the JSON file.
func (m *Manager) Save() error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Ensure the directory exists
	dir := filepath.Dir(m.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %v", err)
	}

	data, err := json.MarshalIndent(m.vms, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(m.filePath, data, 0644)
}

// AddVM adds or updates a VM in the inventory.
func (m *Manager) AddVM(vm VM) error {
	m.mu.Lock()
	m.vms[vm.Alias] = vm
	m.mu.Unlock() // Unlock early so Save (which acquires RLock) doesn't deadlock

	return m.Save()
}

// GetVM retrieves a VM by its alias.
func (m *Manager) GetVM(alias string) (VM, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	vm, exists := m.vms[alias]
	return vm, exists
}

// ListVMs returns all VMs as a slice.
func (m *Manager) ListVMs() []VM {
	m.mu.RLock()
	defer m.mu.RUnlock()

	list := make([]VM, 0, len(m.vms))
	for _, vm := range m.vms {
		list = append(list, vm)
	}
	return list
}
