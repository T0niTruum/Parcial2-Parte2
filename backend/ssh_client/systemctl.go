package ssh_client

import (
	"fmt"
	"io"
	"os"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// runSudoCommand executes a command remotely using sudo.
// For automated deployment, we assume the user has passwordless sudo setup.
func runSudoCommand(client *ssh.Client, cmd string) error {
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create SSH session: %v", err)
	}
	defer session.Close()

	out, err := session.CombinedOutput("sudo " + cmd)
	if err != nil {
		return fmt.Errorf("command execution failed ('%s'): %v, output: %s", cmd, err, string(out))
	}
	return nil
}

// DeployService uploads the locally generated service file to the remote VM 
// and triggers systemctl daemon-reload.
func DeployService(client *ssh.Client, localServicePath string, serviceName string) error {
	// 1. Open SFTP client over existing SSH connection
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("failed to start sftp subsystem: %v", err)
	}
	defer sftpClient.Close()

	// 2. Open local service file
	localFile, err := os.Open(localServicePath)
	if err != nil {
		return fmt.Errorf("failed to open local service file: %v", err)
	}
	defer localFile.Close()

	// 3. Create temporary remote file since we can't write directly to /etc as non-root via SFTP
	tmpRemotePath := fmt.Sprintf("/tmp/%s.service", serviceName)
	remoteFile, err := sftpClient.Create(tmpRemotePath)
	if err != nil {
		return fmt.Errorf("failed to create temporary file on remote system: %v", err)
	}

	// 4. Stream data to remote tmp file
	if _, err := io.Copy(remoteFile, localFile); err != nil {
		remoteFile.Close()
		return fmt.Errorf("failed during sftp transfer: %v", err)
	}
	remoteFile.Close()

	// 5. Move file to /etc/systemd/system/ using sudo
	mvCmd := fmt.Sprintf("mv %s /etc/systemd/system/%s.service", tmpRemotePath, serviceName)
	if err := runSudoCommand(client, mvCmd); err != nil {
		return fmt.Errorf("failed to move service file to systemd directory: %v", err)
	}

	// 6. Set proper ownership
	chownCmd := fmt.Sprintf("chown root:root /etc/systemd/system/%s.service", serviceName)
	if err := runSudoCommand(client, chownCmd); err != nil {
		return fmt.Errorf("failed to change ownership of service file: %v", err)
	}

	// 7. Reload systemd daemon
	if err := runSudoCommand(client, "systemctl daemon-reload"); err != nil {
		return fmt.Errorf("failed to reload systemd daemon: %v", err)
	}

	return nil
}

// SystemctlStart executes systemctl start [name]
func SystemctlStart(client *ssh.Client, serviceName string) error {
	return runSudoCommand(client, fmt.Sprintf("systemctl start %s", serviceName))
}

// SystemctlStop executes systemctl stop [name]
func SystemctlStop(client *ssh.Client, serviceName string) error {
	return runSudoCommand(client, fmt.Sprintf("systemctl stop %s", serviceName))
}

// SystemctlRestart executes systemctl restart [name]
func SystemctlRestart(client *ssh.Client, serviceName string) error {
	return runSudoCommand(client, fmt.Sprintf("systemctl restart %s", serviceName))
}

// SystemctlEnable executes systemctl enable [name]
func SystemctlEnable(client *ssh.Client, serviceName string) error {
	return runSudoCommand(client, fmt.Sprintf("systemctl enable %s", serviceName))
}

// SystemctlDisable executes systemctl disable [name]
func SystemctlDisable(client *ssh.Client, serviceName string) error {
	return runSudoCommand(client, fmt.Sprintf("systemctl disable %s", serviceName))
}

// SystemctlStatus executes systemctl status [name] and captures the output
func SystemctlStatus(client *ssh.Client, serviceName string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("failed to create SSH session: %v", err)
	}
	defer session.Close()

	out, err := session.CombinedOutput(fmt.Sprintf("sudo systemctl status %s", serviceName))
	
	// 'systemctl status' can exit with non-zero code even when working correctly (e.g. state is inactive)
	// We want to return the output regardless, alongside the error (if actual execution failed).
	return string(out), err
}
