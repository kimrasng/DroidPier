//go:build !linux

package host

import (
	"context"
	"io"
)

// Run handles Linux host and AVD commands.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	return ErrUnavailable
}

func (Manager) List(context.Context) ([]AVD, error) { return nil, ErrUnavailable }
func (Manager) Create(context.Context, string, int, string, []byte) (AVD, error) {
	return AVD{}, ErrUnavailable
}
func (Manager) SetRunning(context.Context, string, bool) error { return ErrUnavailable }
func (Manager) Rekey(context.Context, string, []byte) error    { return ErrUnavailable }
func (Manager) ConsoleToken(context.Context, string) (string, error) {
	return "", ErrUnavailable
}
