//go:build !linux

package host

import (
	"context"
	"errors"
	"io"
)

// Run handles Linux host and AVD commands.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	return errors.New("host and avd commands require a Linux host (Ubuntu 24.04 x86-64 is the target)")
}
