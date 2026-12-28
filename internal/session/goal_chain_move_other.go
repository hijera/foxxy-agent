//go:build !windows && !linux && !darwin

package session

import "errors"

func moveGoalChainFile(consumed, path string) error {
	return errors.New("atomic goal restoration without hard links is unavailable")
}
