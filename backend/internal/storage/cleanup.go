package storage

import (
	"os"

	"grep-bot/pkg/logger"
)

func CleanupSessionFiles(sessionDir string) error {
	logger.Info().Str("path", sessionDir).Msg("Cleaning up session files")

	if err := os.RemoveAll(sessionDir); err != nil {
		return err
	}

	logger.Info().Str("path", sessionDir).Msg("Session files cleaned up")
	return nil
}
