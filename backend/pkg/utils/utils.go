package utils

import (
	"path/filepath"
	"strings"
)

// SanitizeFilename removes potentially dangerous characters from filenames
func SanitizeFilename(filename string) string {
	// Get base name to prevent directory traversal
	filename = filepath.Base(filename)

	// Remove any remaining path separators
	filename = strings.ReplaceAll(filename, "/", "_")
	filename = strings.ReplaceAll(filename, "\\", "_")

	// Remove potentially dangerous characters
	dangerous := []string{"..", "$", "`", ";", "|", "&", "<", ">", "(", ")", "{", "}"}
	for _, char := range dangerous {
		filename = strings.ReplaceAll(filename, char, "_")
	}

	return filename
}

// IsValidPath checks if a path is within the allowed workspace
func IsValidPath(path string) bool {
	// Ensure path starts with /workspace/
	if !strings.HasPrefix(path, "/workspace/") {
		return false
	}

	// Check for directory traversal attempts
	if strings.Contains(path, "..") {
		return false
	}

	return true
}

// ContainsAny checks if a string contains any of the given substrings
func ContainsAny(s string, substrs []string) bool {
	for _, substr := range substrs {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}
