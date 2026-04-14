package vbox

import (
	"fmt"
	"os/exec"
	"strings"
)

// ListLocalVMs queries VirtualBox (VBoxManage list vms) and parses out the virtual machine names.
func ListLocalVMs() ([]string, error) {
	cmd := exec.Command("VBoxManage", "list", "vms")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to run VBoxManage: %v. Is VirtualBox installed?", err)
	}

	raw := string(out)
	lines := strings.Split(raw, "\n")
	var vms []string

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// VirtualBox format expected: "MachineName" {uuid}
		// Split by the space before {uuid} or simply parse quotes
		parts := strings.SplitN(line, "\"", 3)
		if len(parts) >= 2 {
			vmName := parts[1] // The content between the first pair of quotes
			vms = append(vms, vmName)
		}
	}

	return vms, nil
}
