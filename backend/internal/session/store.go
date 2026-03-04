package session

import (
	"sync"
	"time"
)

type ChatMessage struct {
	Role    string `json:"role"`    // user, assistant, system
	Content string `json:"content"`
	Command string `json:"command,omitempty"`
	Output  string `json:"output,omitempty"`
}

type Session struct {
	ID           string        `json:"id"`
	CreatedAt    time.Time     `json:"created_at"`
	LastActivity time.Time     `json:"last_activity"`
	ContainerID  string        `json:"container_id,omitempty"`
	Files        []string      `json:"files"`
	ChatHistory  []ChatMessage `json:"chat_history,omitempty"`
	mu           sync.RWMutex
}

const maxChatHistory = 20

func (s *Session) UpdateActivity() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastActivity = time.Now()
}

func (s *Session) SetContainerID(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ContainerID = id
}

func (s *Session) AddFile(filename string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Files = append(s.Files, filename)
}

func (s *Session) GetLastActivity() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.LastActivity
}

func (s *Session) AddChatMessage(msg ChatMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ChatHistory = append(s.ChatHistory, msg)
	// Cap history to prevent prompt overflow
	if len(s.ChatHistory) > maxChatHistory {
		s.ChatHistory = s.ChatHistory[len(s.ChatHistory)-maxChatHistory:]
	}
}

func (s *Session) GetChatHistory() []ChatMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	history := make([]ChatMessage, len(s.ChatHistory))
	copy(history, s.ChatHistory)
	return history
}

type Store struct {
	sessions map[string]*Session
	mu       sync.RWMutex
}

func NewStore() *Store {
	return &Store{
		sessions: make(map[string]*Session),
	}
}

func (s *Store) Create(session *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session.ID] = session
}

func (s *Store) Get(id string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, exists := s.sessions[id]
	return session, exists
}

func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

func (s *Store) List() []*Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sessions := make([]*Session, 0, len(s.sessions))
	for _, session := range s.sessions {
		sessions = append(sessions, session)
	}
	return sessions
}

func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.sessions)
}
