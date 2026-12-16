//go:build !darwin && !linux && !windows

package link

import "context"

func installService(context.Context, string) (string, error) { return "", errServiceUnsupported }
func uninstallService(context.Context) error                 { return errServiceUnsupported }
