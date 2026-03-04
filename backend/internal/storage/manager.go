package storage

import (
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"grep-bot/pkg/logger"
	"grep-bot/pkg/utils"
)

type Manager struct {
	maxFileSize int64
}

type FileInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Path string `json:"path"`
}

func NewManager(maxFileSize int64) *Manager {
	return &Manager{
		maxFileSize: maxFileSize,
	}
}

func (m *Manager) SaveUpload(file multipart.File, header *multipart.FileHeader, destDir string) (*FileInfo, error) {
	// Validate file size
	if header.Size > m.maxFileSize {
		return nil, fmt.Errorf("file size %d exceeds maximum allowed size %d", header.Size, m.maxFileSize)
	}

	// Sanitize filename
	filename := utils.SanitizeFilename(header.Filename)
	if filename == "" {
		return nil, fmt.Errorf("invalid filename")
	}

	// Create destination path
	destPath := filepath.Join(destDir, filename)

	// Create destination file
	dst, err := os.Create(destPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dst.Close()

	// Copy file content
	written, err := io.Copy(dst, file)
	if err != nil {
		return nil, fmt.Errorf("failed to save file: %w", err)
	}

	logger.Info().
		Str("filename", filename).
		Int64("size", written).
		Str("path", destPath).
		Msg("File uploaded successfully")

	return &FileInfo{
		Name: filename,
		Size: written,
		Path: destPath,
	}, nil
}

func (m *Manager) ListFiles(dir string) ([]FileInfo, error) {
	var files []FileInfo

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			logger.Warn().Err(err).Str("file", entry.Name()).Msg("Failed to get file info")
			continue
		}

		files = append(files, FileInfo{
			Name: entry.Name(),
			Size: info.Size(),
			Path: filepath.Join(dir, entry.Name()),
		})
	}

	return files, nil
}

func (m *Manager) ValidateDownloadPath(sessionDir, filename string) (string, error) {
	// Sanitize filename
	filename = utils.SanitizeFilename(filename)
	if filename == "" {
		return "", fmt.Errorf("invalid filename")
	}

	// Construct full path
	fullPath := filepath.Join(sessionDir, filename)

	// Ensure the path is within session directory (prevent directory traversal)
	absSessionDir, err := filepath.Abs(sessionDir)
	if err != nil {
		return "", fmt.Errorf("failed to get absolute path: %w", err)
	}

	absFullPath, err := filepath.Abs(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to get absolute path: %w", err)
	}

	if !strings.HasPrefix(absFullPath, absSessionDir) {
		return "", fmt.Errorf("path traversal attempt detected")
	}

	// Check if file exists
	if _, err := os.Stat(absFullPath); os.IsNotExist(err) {
		return "", fmt.Errorf("file not found")
	}

	return absFullPath, nil
}
