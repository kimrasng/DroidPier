package profile

import "golang.org/x/sys/windows"

func replaceFile(oldPath, newPath string) error {
	source, err := windows.UTF16PtrFromString(oldPath)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(newPath)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(source, target, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
