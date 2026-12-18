//go:build !windows

package link

// restrictFile is a no-op where the 0600 mode already limits access.
func restrictFile(string) error { return nil }
