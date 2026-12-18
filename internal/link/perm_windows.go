package link

import (
	"fmt"
	"os/exec"
	"strings"

	"golang.org/x/sys/windows"
)

// restrictFile removes inherited access so that only the current user can
// read the file. Windows OpenSSH refuses private keys readable by others.
func restrictFile(path string) error {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	output, err := exec.Command("icacls.exe", icaclsArgs(path, user.User.Sid.String())...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("restrict access to %s: %s: %w", path, strings.TrimSpace(string(output)), err)
	}
	return nil
}
