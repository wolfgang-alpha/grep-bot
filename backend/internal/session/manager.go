package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

var (
	ErrSessionNotFound = errors.New("session not found")
	ErrInvalidSession  = errors.New("invalid session ID")
)

type Manager struct {
	store       *Store
	sessionsDir string
}

func NewManager(sessionsDir string) *Manager {
	return &Manager{
		store:       NewStore(),
		sessionsDir: sessionsDir,
	}
}

func (m *Manager) Create() (*Session, error) {
	// Generate UUID v4
	id := uuid.New().String()

	// Create session directories
	uploadsDir := filepath.Join(m.sessionsDir, id, "uploads")
	outputsDir := filepath.Join(m.sessionsDir, id, "outputs")

	if err := os.MkdirAll(uploadsDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create uploads directory: %w", err)
	}

	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create outputs directory: %w", err)
	}

	now := time.Now()
	session := &Session{
		ID:           id,
		CreatedAt:    now,
		LastActivity: now,
		Files:        make([]string, 0),
	}

	m.store.Create(session)

	return session, nil
}

func (m *Manager) Get(id string) (*Session, error) {
	if id == "" {
		return nil, ErrInvalidSession
	}

	session, exists := m.store.Get(id)
	if !exists {
		return nil, ErrSessionNotFound
	}

	return session, nil
}

func (m *Manager) Update(id string) error {
	session, err := m.Get(id)
	if err != nil {
		return err
	}

	session.UpdateActivity()
	return nil
}

func (m *Manager) Delete(id string) error {
	_, err := m.Get(id)
	if err != nil {
		return err
	}

	// Delete session directory
	sessionDir := filepath.Join(m.sessionsDir, id)
	if err := os.RemoveAll(sessionDir); err != nil {
		return fmt.Errorf("failed to delete session directory: %w", err)
	}

	// Remove from store
	m.store.Delete(id)

	return nil
}

func (m *Manager) GetSessionDir(id string) string {
	return filepath.Join(m.sessionsDir, id)
}

func (m *Manager) GetUploadsDir(id string) string {
	return filepath.Join(m.sessionsDir, id, "uploads")
}

func (m *Manager) GetOutputsDir(id string) string {
	return filepath.Join(m.sessionsDir, id, "outputs")
}

func (m *Manager) GetStore() *Store {
	return m.store
}
