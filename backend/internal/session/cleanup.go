package session

import (
	"context"
	"time"

	"grep-bot/pkg/logger"
)

type CleanupFunc func(sessionID, containerID string) error

func (m *Manager) StartCleanup(ctx context.Context, interval, timeout time.Duration, dockerCleanup CleanupFunc) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	logger.Info().Msg("Starting session cleanup goroutine")

	for {
		select {
		case <-ctx.Done():
			logger.Info().Msg("Stopping session cleanup goroutine")
			return
		case <-ticker.C:
			m.cleanupExpiredSessions(timeout, dockerCleanup)
		}
	}
}

func (m *Manager) cleanupExpiredSessions(timeout time.Duration, dockerCleanup CleanupFunc) {
	sessions := m.store.List()
	now := time.Now()

	for _, session := range sessions {
		lastActivity := session.GetLastActivity()
		if now.Sub(lastActivity) > timeout {
			logger.Info().
				Str("session_id", session.ID).
				Time("last_activity", lastActivity).
				Msg("Cleaning up expired session")

			// Stop and remove Docker container if exists
			if session.ContainerID != "" && dockerCleanup != nil {
				if err := dockerCleanup(session.ID, session.ContainerID); err != nil {
					logger.Error().
						Err(err).
						Str("session_id", session.ID).
						Str("container_id", session.ContainerID).
						Msg("Failed to cleanup Docker container")
				}
			}

			// Delete session
			if err := m.Delete(session.ID); err != nil {
				logger.Error().
					Err(err).
					Str("session_id", session.ID).
					Msg("Failed to delete session")
			} else {
				logger.Info().
					Str("session_id", session.ID).
					Msg("Session cleaned up successfully")
			}
		}
	}
}
