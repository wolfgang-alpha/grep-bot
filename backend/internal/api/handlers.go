package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"grep-bot/internal/docker"
	"grep-bot/internal/llm"
	"grep-bot/internal/session"
	"grep-bot/internal/storage"
	"grep-bot/pkg/logger"
)

type Server struct {
	sessionMgr      *session.Manager
	dockerCli       *docker.Client
	llmClient       *llm.Client
	storageMgr      *storage.Manager
	wsHub           *WSHub
	commandTimeout  time.Duration
	containerCPUs   string
	containerMem    string
	hostSessionsDir string
	cleanupTimers   map[string]*time.Timer
	cleanupMu       sync.Mutex
}

func NewServer(
	sessionMgr *session.Manager,
	dockerCli *docker.Client,
	llmClient *llm.Client,
	storageMgr *storage.Manager,
	commandTimeout time.Duration,
	containerCPUs, containerMem string,
	hostSessionsDir string,
) *Server {
	return &Server{
		sessionMgr:      sessionMgr,
		dockerCli:       dockerCli,
		llmClient:       llmClient,
		storageMgr:      storageMgr,
		wsHub:           NewWSHub(),
		commandTimeout:  commandTimeout,
		containerCPUs:   containerCPUs,
		containerMem:    containerMem,
		hostSessionsDir: hostSessionsDir,
		cleanupTimers:   make(map[string]*time.Timer),
	}
}

// Health check
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// Create session
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.sessionMgr.Create()
	if err != nil {
		logger.Error().Err(err).Msg("Failed to create session")
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"session_id": sess.ID,
		"created_at": sess.CreatedAt,
		"expires_at": sess.CreatedAt.Add(30 * 60 * 1000000000), // 30 minutes
	})
}

// Get session info
func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sess)
}

// Delete session
func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionID")

	sess, err := s.sessionMgr.Get(sessionID)
	if err != nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	// Cleanup container if exists
	if sess.ContainerID != "" {
		if err := s.dockerCli.CleanupContainer(sessionID, sess.ContainerID); err != nil {
			logger.Error().Err(err).Msg("Failed to cleanup container")
		}
	}

	// Delete session
	if err := s.sessionMgr.Delete(sessionID); err != nil {
		logger.Error().Err(err).Msg("Failed to delete session")
		http.Error(w, "failed to delete session", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Upload file
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	// Parse multipart form
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32MB max memory
		http.Error(w, "failed to parse form", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Save file
	uploadsDir := s.sessionMgr.GetUploadsDir(sess.ID)
	fileInfo, err := s.storageMgr.SaveUpload(file, header, uploadsDir)
	if err != nil {
		logger.Error().Err(err).Msg("Failed to save upload")
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Add to session files
	sess.AddFile(fileInfo.Name)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(fileInfo)
}

// List files
func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	fileType := r.URL.Query().Get("type")
	var dir string

	switch fileType {
	case "outputs":
		dir = s.sessionMgr.GetOutputsDir(sess.ID)
	default:
		dir = s.sessionMgr.GetUploadsDir(sess.ID)
	}

	files, err := s.storageMgr.ListFiles(dir)
	if err != nil {
		logger.Error().Err(err).Msg("Failed to list files")
		http.Error(w, "failed to list files", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"files": files,
	})
}

// Download file
func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	filename := chi.URLParam(r, "filename")
	fileType := r.URL.Query().Get("type")

	var baseDir string
	switch fileType {
	case "outputs":
		baseDir = s.sessionMgr.GetOutputsDir(sess.ID)
	default:
		baseDir = s.sessionMgr.GetUploadsDir(sess.ID)
	}

	filePath, err := s.storageMgr.ValidateDownloadPath(baseDir, filename)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	http.ServeFile(w, r, filePath)
}

// Chat with LLM
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	var req struct {
		Message string `json:"message"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.Message == "" {
		http.Error(w, "message required", http.StatusBadRequest)
		return
	}

	// Store user message in chat history
	sess.AddChatMessage(session.ChatMessage{
		Role:    "user",
		Content: req.Message,
	})

	// Stream LLM response via WebSocket
	callback := func(chunk string) error {
		return s.wsHub.Broadcast(sess.ID, WSMessage{
			Type: "llm_response",
			Data: map[string]string{"chunk": chunk},
		})
	}

	response, err := s.llmClient.Chat(r.Context(), req.Message, sess.Files, sess.GetChatHistory(), callback)
	if err != nil {
		logger.Error().Err(err).Msg("LLM request failed")
		s.wsHub.Broadcast(sess.ID, WSMessage{
			Type:  "error",
			Error: "Failed to get response from LLM",
		})
		http.Error(w, "LLM request failed", http.StatusInternalServerError)
		return
	}

	// Store assistant response in chat history
	sess.AddChatMessage(session.ChatMessage{
		Role:    "assistant",
		Content: response,
	})

	// Validate and extract command
	validated, err := llm.ProcessResponse(response)
	if err != nil {
		logger.Warn().
			Err(err).
			Str("llm_response", response).
			Msg("Failed to extract valid command from LLM response")
		// Not an error - the LLM just gave a text-only response
	} else if validated.IsValid {
		// Auto-execute: send executing message and run
		s.wsHub.Broadcast(sess.ID, WSMessage{
			Type: "command_executing",
			Data: map[string]string{
				"command":     validated.Command,
				"description": validated.Description,
			},
		})

		// Auto-execute the command
		go s.executeCommand(context.Background(), sess, validated.Command)
	} else {
		s.wsHub.Broadcast(sess.ID, WSMessage{
			Type:  "command_invalid",
			Error: validated.Error,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"response": response,
		"command":  validated,
	})
}

// Execute command (kept for manual re-runs)
func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	var req struct {
		Command string `json:"command"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	// Validate command
	if err := llm.ValidateCommand(req.Command); err != nil {
		http.Error(w, fmt.Sprintf("invalid command: %v", err), http.StatusBadRequest)
		return
	}

	// Create container if not exists
	if sess.ContainerID == "" {
		hostSessionDir := filepath.Join(s.hostSessionsDir, sess.ID)
		containerID, err := s.dockerCli.CreateContainer(r.Context(), docker.ContainerConfig{
			SessionID:   sess.ID,
			SessionDir:  hostSessionDir,
			CPUs:        s.containerCPUs,
			Memory:      s.containerMem,
			NetworkMode: "none",
		})
		if err != nil {
			logger.Error().Err(err).Msg("Failed to create container")
			http.Error(w, "failed to create container", http.StatusInternalServerError)
			return
		}
		sess.SetContainerID(containerID)
	}

	go s.executeCommand(context.Background(), sess, req.Command)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "executing",
		"message": "Command started",
	})
}

func (s *Server) executeCommand(ctx context.Context, sess *session.Session, command string) {
	// Create container if not exists
	if sess.ContainerID == "" {
		hostSessionDir := filepath.Join(s.hostSessionsDir, sess.ID)
		containerID, err := s.dockerCli.CreateContainer(ctx, docker.ContainerConfig{
			SessionID:   sess.ID,
			SessionDir:  hostSessionDir,
			CPUs:        s.containerCPUs,
			Memory:      s.containerMem,
			NetworkMode: "none",
		})
		if err != nil {
			logger.Error().Err(err).Msg("Failed to create container")
			s.wsHub.Broadcast(sess.ID, WSMessage{
				Type:  "execution_failed",
				Error: "Failed to create container",
			})
			return
		}
		sess.SetContainerID(containerID)
	}

	// Output callback - stream each line via WebSocket
	outputCallback := func(line string) {
		s.wsHub.Broadcast(sess.ID, WSMessage{
			Type: "command_output",
			Data: map[string]string{"line": line},
		})
	}

	// Execute command
	result, err := s.dockerCli.ExecuteCommand(
		ctx,
		sess.ContainerID,
		command,
		s.commandTimeout,
		outputCallback,
	)

	if err != nil {
		output := ""
		if result != nil {
			output = result.Output
		}
		logger.Error().Err(err).Str("output", output).Msg("Command execution failed")
		s.wsHub.Broadcast(sess.ID, WSMessage{
			Type:    "execution_failed",
			Error:   err.Error(),
			Message: output,
		})
		// Store failed execution in history
		sess.AddChatMessage(session.ChatMessage{
			Role:    "system",
			Command: command,
			Output:  "Error: " + err.Error() + "\n" + output,
		})
		return
	}

	// Store execution in history
	sess.AddChatMessage(session.ChatMessage{
		Role:    "system",
		Command: command,
		Output:  result.Output,
	})

	// List output files
	outputsDir := s.sessionMgr.GetOutputsDir(sess.ID)
	files, err := s.storageMgr.ListFiles(outputsDir)
	if err != nil {
		logger.Error().Err(err).Msg("Failed to list output files")
	}

	s.wsHub.Broadcast(sess.ID, WSMessage{
		Type: "execution_complete",
		Data: map[string]interface{}{
			"output":    result.Output,
			"exit_code": result.ExitCode,
			"files":     files,
		},
	})
}
