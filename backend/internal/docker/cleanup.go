package docker

import (
	"context"
	"strings"

	"grep-bot/pkg/logger"
)

func (c *Client) CleanupContainer(sessionID, containerID string) error {
	ctx := context.Background()

	logger.Info().
		Str("session_id", sessionID).
		Str("container_id", containerID).
		Msg("Cleaning up container")

	// Check if container exists
	exists, err := c.ContainerExists(ctx, containerID)
	if err != nil {
		return err
	}

	if !exists {
		logger.Info().
			Str("container_id", containerID).
			Msg("Container does not exist, skipping cleanup")
		return nil
	}

	// Stop the container
	if err := c.StopContainer(ctx, containerID); err != nil {
		logger.Error().
			Err(err).
			Str("container_id", containerID).
			Msg("Failed to stop container, will try to remove anyway")
	}

	// Remove the container (ignore "no such container" — stop may have already removed it)
	if err := c.RemoveContainer(ctx, containerID); err != nil {
		if !strings.Contains(err.Error(), "No such container") {
			return err
		}
		logger.Info().
			Str("container_id", containerID).
			Msg("Container already removed after stop")
	}

	return nil
}
