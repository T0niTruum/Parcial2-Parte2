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

// TransferAndExtract copies a local zip file to the remote machine and executes standard unzip.
func TransferAndExtract(client *ssh.Client, localZipPath string, remoteDestPath string) error {
	// 1. Create remote destination path if it doesn't exist
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create SSH session for mkdir: %v", err)
	}
	// We run mkdir -p remotely
	err = session.Run(fmt.Sprintf("mkdir -p %s", remoteDestPath))
	session.Close()
	if err != nil {
		return fmt.Errorf("failed to create remote directory %s: %v", remoteDestPath, err)
	}

	// 2. Open SFTP client over existing SSH connection
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("failed to start sftp subsystem: %v", err)
	}
	defer sftpClient.Close()

	// 3. Open local file
	localFile, err := os.Open(localZipPath)
	if err != nil {
		return fmt.Errorf("failed to open local base zip file: %v", err)
	}
	defer localFile.Close()

	// 4. Create remote file
	remoteFilePath := filepath.ToSlash(filepath.Join(remoteDestPath, filepath.Base(localZipPath)))
	remoteFile, err := sftpClient.Create(remoteFilePath)
	if err != nil {
		return fmt.Errorf("failed to create file on remote system: %v", err)
	}
	
	// 5. Stream data to remote file
	if _, err := io.Copy(remoteFile, localFile); err != nil {
		remoteFile.Close()
		return fmt.Errorf("failed during data transfer: %v", err)
	}
	remoteFile.Close()

	// 6. Unzip the file on the remote machine
	sessionUnzip, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create SSH session for unzip: %v", err)
	}
	defer sessionUnzip.Close()

	unzipCmd := fmt.Sprintf("unzip -o %s -d %s", remoteFilePath, remoteDestPath)
	
	// Optionally capture output/errors for logging
	out, err := sessionUnzip.CombinedOutput(unzipCmd)
	if err != nil {
		return fmt.Errorf("failed to extract zip file remotely: %v \nOutput: %s", err, string(out))
	}

	return nil
}
