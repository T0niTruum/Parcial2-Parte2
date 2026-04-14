package service_gen

import (
	"fmt"
	"os"
)

// ServiceConfig holds the configuration needed for the systemd service.
type ServiceConfig struct {
	ServiceName     string
	Description     string
	ExecStart       string
	WorkingDirectory string
}

// GenerateServiceFile creates the .service file content and writes it to a local path.
func GenerateServiceFile(config ServiceConfig, localPath string) error {
	// The content uses Restart=always and RestartSec=120s as requested.
	content := fmt.Sprintf(`[Unit]
Description=%s
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=%s
ExecStart=%s
Restart=always
RestartSec=120s

[Install]
WantedBy=multi-user.target
`, config.Description, config.WorkingDirectory, config.ExecStart)

	// Write the locally generated file
	err := os.WriteFile(localPath, []byte(content), 0644)
	if err != nil {
		return fmt.Errorf("failed to write systemd service file locally: %v", err)
	}

	return nil
}
