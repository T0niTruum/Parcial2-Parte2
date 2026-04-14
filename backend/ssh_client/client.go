package ssh_client

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"backend_engine/backend/inventory"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Connect establishes an SSH connection to a VM using its private key.
func Connect(vm inventory.VM) (*ssh.Client, error) {
	key, err := os.ReadFile(vm.PrivateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("unable to read private key for VM %s: %v", vm.Alias, err)
	}

	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("unable to parse private key: %v", err)
	}

	config := &ssh.ClientConfig{
		User: vm.User,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		// InsecureIgnoreHostKey is used here for simplicity in automation,
		// but in production consider using ssh.FixedHostKey or knownhosts callback.
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	// Assuming standard SSH port 22
	client, err := ssh.Dial("tcp", fmt.Sprintf("%s:22", vm.IP), config)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s@%s: %v", vm.User, vm.IP, err)
	}

	return client, nil
}

// TransferExtractAndSetupSystemd copies the app zip and the auto-generated systemd .service file to /tmp,
// extracts the app to remoteDestPath using sudo, sets up the service in systemd, and starts it.
func TransferExtractAndSetupSystemd(client *ssh.Client, localZipPath string, localSvcPath string, remoteDestPath string, daemonName string, executableName string) error {
	// 1. Open SFTP client
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("failed to start sftp subsystem: %v", err)
	}
	defer sftpClient.Close()

	// 2. Open local zip
	localFile, err := os.Open(localZipPath)
	if err != nil {
		return fmt.Errorf("failed to open local base zip file: %v", err)
	}
	defer localFile.Close()

	// 3. Send zip to remote /tmp instead of directly to destination to avoid permission denied
	remoteZipTmp := filepath.ToSlash(filepath.Join("/tmp", filepath.Base(localZipPath)))
	remoteFile, err := sftpClient.Create(remoteZipTmp)
	if err != nil {
		return fmt.Errorf("failed to create zip file on remote system (/tmp): %v", err)
	}
	if _, err := io.Copy(remoteFile, localFile); err != nil {
		remoteFile.Close()
		return fmt.Errorf("failed during data transfer to /tmp: %v", err)
	}
	remoteFile.Close()

	// 4. Send .service to remote /tmp
	localSvc, err := os.Open(localSvcPath)
	if err != nil {
		return fmt.Errorf("failed to open local systemd service file: %v", err)
	}
	defer localSvc.Close()

	remoteSvcTmp := filepath.ToSlash(filepath.Join("/tmp", daemonName))
	remoteSvcFile, err := sftpClient.Create(remoteSvcTmp)
	if err != nil {
		return fmt.Errorf("failed to create service file on remote system (/tmp): %v", err)
	}
	if _, err := io.Copy(remoteSvcFile, localSvc); err != nil {
		remoteSvcFile.Close()
		return fmt.Errorf("failed during service file transfer to /tmp: %v", err)
	}
	remoteSvcFile.Close()

	// 5. Create absolute destination dir and Unzip file with sudo
	sessionUnzip, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create SSH session for unzip: %v", err)
	}
	defer sessionUnzip.Close()

	unzipCmd := fmt.Sprintf("sudo mkdir -p %s && sudo unzip -o %s -d %s", remoteDestPath, remoteZipTmp, remoteDestPath)
	out, err := sessionUnzip.CombinedOutput(unzipCmd)
	if err != nil {
		return fmt.Errorf("failed to extract zip file remotely: %v \nOutput: %s", err, string(out))
	}

	// 6. Make executable, move systemd file, reload, enable and start service
	sessionSetup, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create SSH session for systemd setup: %v", err)
	}
	defer sessionSetup.Close()

	setupCmd := fmt.Sprintf(
		"sudo chmod +x %s/%s && sudo mv %s /etc/systemd/system/%s && sudo systemctl daemon-reload && sudo systemctl enable %s && sudo systemctl start %s",
		remoteDestPath, executableName,
		remoteSvcTmp, daemonName,
		daemonName, daemonName,
	)
	setupOut, err := sessionSetup.CombinedOutput(setupCmd)
	if err != nil {
		return fmt.Errorf("failed to setup and start systemd service remotely: %v \nOutput: %s", err, string(setupOut))
	}

	return nil
}
