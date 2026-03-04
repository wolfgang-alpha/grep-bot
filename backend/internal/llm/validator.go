package llm

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"grep-bot/pkg/utils"
)

var (
	ErrNoCommandFound    = errors.New("no valid command found in response")
	ErrInvalidCommand    = errors.New("invalid or unsafe command")
	ErrDangerousOperator = errors.New("command contains dangerous shell operators")
	ErrInvalidPath       = errors.New("command contains paths outside /workspace/")
	ErrForbiddenCommand  = errors.New("command uses a forbidden tool")
)

var (
	// Allowed command prefixes
	allowedCommands = []string{
		"grep", "cat", "sort", "awk", "sed", "head", "tail",
		"wc", "uniq", "cut", "tr", "find", "diff", "less", "xargs", "tee",
	}

	// Forbidden commands
	forbiddenCommands = []string{
		"rm", "mv", "chmod", "chown", "curl", "wget", "nc", "ssh", "scp",
		"apt", "yum", "pip", "npm", "bash", "sh", "python", "perl", "ruby",
		"dd", "mkfs", "fdisk", "mount", "umount",
	}

	// Dangerous shell operators (pipe | and redirect > are allowed)
	dangerousOperators = []string{";", "&", "$", "`", "$(", "${", ">>", "<<"}

	// Network protocols
	networkProtocols = []string{"http://", "https://", "ftp://", "tcp://", "udp://"}

	// Regex to extract commands from LLM response
	// Matches lines starting with an allowed command name
	commandRegex *regexp.Regexp
)

func init() {
	// Build regex dynamically from allowed commands (arguments are optional)
	pattern := fmt.Sprintf(`(?m)^\s*(%s)(\s+.+)?$`, strings.Join(allowedCommands, "|"))
	commandRegex = regexp.MustCompile(pattern)
}

type ValidatedCommand struct {
	Command     string
	Description string
	IsValid     bool
	Error       string
}

func ExtractCommand(llmResponse string) (string, error) {
	// Try to find command in code blocks first
	lines := strings.Split(llmResponse, "\n")
	inCodeBlock := false
	var codeBlockLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if inCodeBlock {
				// End of code block - check if we collected a valid command
				if len(codeBlockLines) > 0 {
					cmd := strings.Join(codeBlockLines, " ")
					cmd = strings.TrimSpace(cmd)
					if isAllowedCommandStart(cmd) {
						return cmd, nil
					}
				}
				codeBlockLines = nil
				inCodeBlock = false
			} else {
				inCodeBlock = true
				codeBlockLines = nil
			}
			continue
		}
		if inCodeBlock && trimmed != "" {
			codeBlockLines = append(codeBlockLines, trimmed)
		}
	}

	// Fallback: try regex matching
	matches := commandRegex.FindAllStringSubmatch(llmResponse, -1)
	if len(matches) > 0 {
		// Return the longest match (most complete command)
		best := ""
		for _, m := range matches {
			cmd := strings.TrimSpace(m[0])
			if len(cmd) > len(best) {
				best = cmd
			}
		}
		if best != "" {
			return best, nil
		}
	}

	// Final fallback: look for any line starting with an allowed command
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// Remove markdown formatting
		trimmed = strings.TrimPrefix(trimmed, "```bash")
		trimmed = strings.TrimPrefix(trimmed, "```sh")
		trimmed = strings.TrimPrefix(trimmed, "```")
		trimmed = strings.TrimSuffix(trimmed, "```")
		trimmed = strings.TrimSpace(trimmed)

		if isAllowedCommandStart(trimmed) {
			return trimmed, nil
		}
	}

	return "", ErrNoCommandFound
}

func isAllowedCommandStart(cmd string) bool {
	lower := strings.ToLower(cmd)
	for _, allowed := range allowedCommands {
		if lower == allowed || strings.HasPrefix(lower, allowed+" ") || strings.HasPrefix(lower, allowed+"\t") {
			return true
		}
	}
	return false
}

func ValidateCommand(command string) error {
	// Check the first command in a pipe chain starts with an allowed tool
	firstCmd := strings.TrimSpace(strings.SplitN(command, "|", 2)[0])
	if !isAllowedCommandStart(firstCmd) {
		return fmt.Errorf("%w: must start with an allowed tool (grep, cat, sort, awk, sed, head, tail, wc, uniq, cut, tr, find, diff, less, xargs, tee)", ErrInvalidCommand)
	}

	// Check all commands in pipe chain are allowed
	pipeSegments := strings.Split(command, "|")
	for _, segment := range pipeSegments {
		seg := strings.TrimSpace(segment)
		if seg == "" {
			continue
		}

		// Check for forbidden commands
		cmdName := strings.Fields(seg)[0]
		cmdNameLower := strings.ToLower(cmdName)
		for _, forbidden := range forbiddenCommands {
			if cmdNameLower == forbidden {
				return fmt.Errorf("%w: '%s' is not allowed", ErrForbiddenCommand, cmdName)
			}
		}

		// Verify it's an allowed command
		if !isAllowedCommandStart(seg) {
			return fmt.Errorf("%w: '%s' is not an allowed tool", ErrInvalidCommand, cmdName)
		}
	}

	// Check for dangerous shell operators
	if utils.ContainsAny(command, dangerousOperators) {
		return fmt.Errorf("%w: found dangerous shell operators", ErrDangerousOperator)
	}

	// Check for network protocols
	lowerCmd := strings.ToLower(command)
	if utils.ContainsAny(lowerCmd, networkProtocols) {
		return fmt.Errorf("%w: network access not allowed", ErrForbiddenCommand)
	}

	// Validate all file paths
	if err := validatePaths(command); err != nil {
		return err
	}

	return nil
}

func validatePaths(command string) error {
	// Extract potential file paths (anything starting with /)
	pathRegex := regexp.MustCompile(`(?:^|\s)(/\S+?)(?:\s|$)`)
	matches := pathRegex.FindAllStringSubmatch(command, -1)

	for _, match := range matches {
		if len(match) > 1 {
			path := match[1]
			if strings.HasPrefix(path, "/") {
				if !utils.IsValidPath(path) {
					return fmt.Errorf("%w: path '%s' is not allowed", ErrInvalidPath, path)
				}
			}
		}
	}

	return nil
}

func ProcessResponse(llmResponse string) (*ValidatedCommand, error) {
	// Extract command
	command, err := ExtractCommand(llmResponse)
	if err != nil {
		return &ValidatedCommand{
			IsValid: false,
			Error:   err.Error(),
		}, err
	}

	// Validate command
	if err := ValidateCommand(command); err != nil {
		return &ValidatedCommand{
			Command: command,
			IsValid: false,
			Error:   err.Error(),
		}, err
	}

	return &ValidatedCommand{
		Command:     command,
		IsValid:     true,
		Description: extractDescription(llmResponse, command),
	}, nil
}

func extractDescription(response, command string) string {
	lines := strings.Split(response, "\n")
	var description strings.Builder

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// Skip the command line itself and code blocks
		if isAllowedCommandStart(trimmed) || strings.HasPrefix(trimmed, "```") {
			continue
		}
		if len(trimmed) > 0 {
			description.WriteString(trimmed)
			description.WriteString(" ")
		}
	}

	desc := strings.TrimSpace(description.String())
	if desc == "" {
		return "Command ready to execute"
	}
	return desc
}
