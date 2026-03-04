package docker

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types"

	"grep-bot/pkg/logger"
)

type OutputCallback func(line string)

type ExecResult struct {
	Output   string
	ExitCode int
}

func (c *Client) ExecuteCommand(ctx context.Context, containerID, command string, timeout time.Duration, callback OutputCallback) (*ExecResult, error) {
	logger.Info().
		Str("container_id", containerID).
		Str("command", command).
		Msg("Executing command")

	// Create exec instance
	execConfig := types.ExecConfig{
		Cmd:          []string{"sh", "-c", command},
		AttachStdout: true,
		AttachStderr: true,
	}

	execID, err := c.cli.ContainerExecCreate(ctx, containerID, execConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create exec: %w", err)
	}

	// Attach to exec
	resp, err := c.cli.ContainerExecAttach(ctx, execID.ID, types.ExecStartCheck{})
	if err != nil {
		return nil, fmt.Errorf("failed to attach to exec: %w", err)
	}
	defer resp.Close()

	// Create timeout context
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Read output and stream line-by-line
	outputChan := make(chan string, 1)
	errChan := make(chan error, 1)

	go func() {
		output, err := c.readExecOutput(resp.Reader, callback)
		if err != nil {
			errChan <- err
			return
		}
		outputChan <- output
	}()

	// Wait for completion or timeout
	select {
	case <-timeoutCtx.Done():
		return nil, fmt.Errorf("command execution timeout after %v", timeout)
	case err := <-errChan:
		return nil, err
	case output := <-outputChan:
		// Check exec exit code
		inspect, err := c.cli.ContainerExecInspect(ctx, execID.ID)
		if err != nil {
			return &ExecResult{Output: output, ExitCode: -1}, fmt.Errorf("failed to inspect exec: %w", err)
		}

		result := &ExecResult{
			Output:   output,
			ExitCode: inspect.ExitCode,
		}

		// Exit code 0 = success, 1 = normal for grep (no match) / diff (differences found)
		// Only treat exit code >= 2 as actual errors
		if inspect.ExitCode >= 2 {
			return result, fmt.Errorf("command failed with exit code %d", inspect.ExitCode)
		}

		logger.Info().
			Str("container_id", containerID).
			Int("exit_code", inspect.ExitCode).
			Msg("Command executed successfully")

		return result, nil
	}
}

func (c *Client) readExecOutput(reader io.Reader, callback OutputCallback) (string, error) {
	var output strings.Builder
	scanner := bufio.NewScanner(reader)

	for scanner.Scan() {
		line := scanner.Text()
		output.WriteString(line)
		output.WriteString("\n")

		// Stream each line via callback
		if callback != nil {
			callback(line)
		}
	}

	if err := scanner.Err(); err != nil {
		return output.String(), fmt.Errorf("error reading output: %w", err)
	}

	return output.String(), nil
}
