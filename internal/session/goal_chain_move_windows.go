package session

import "golang.org/x/sys/windows"

func moveGoalChainFile(consumed, path string) error {
	from, err := windows.UTF16PtrFromString(consumed)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFile(from, to)
}
