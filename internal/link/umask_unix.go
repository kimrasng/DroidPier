//go:build !windows

package link

import "syscall"

// umask makes the control socket owner-only from the moment it is created.
func umask(mask int) int { return syscall.Umask(mask) }
