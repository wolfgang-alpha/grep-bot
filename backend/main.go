package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"grep-bot/internal/api"
	"grep-bot/internal/config"
	"grep-bot/internal/docker"
	"grep-bot/internal/llm"
	"grep-bot/internal/session"
	"grep-bot/internal/storage"
	"grep-bot/pkg/logger"
)

func main() {
	// Initialize logger
	logger.Init()
	logger.Info().Msg("Starting Grep Bot Backend")

	// Load configuration
	cfg := config.Load()
	logger.Info().
		Str("server_port", cfg.ServerPort).
		Str("ollama_url", cfg.OllamaURL).
		Str("tool_image", cfg.ToolImage).
		Msg("Configuration loaded")

	// Create sessions directory
	if err := os.MkdirAll(cfg.SessionsDir, 0755); err != nil {
		logger.Fatal().Err(err).Msg("Failed to create sessions directory")
	}

	// Initialize Docker client
	dockerCli, err := docker.NewClient(cfg.ToolImage)
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to create Docker client")
	}
	defer dockerCli.Close()

	// Verify Docker connection
	ctx := context.Background()
	if err := dockerCli.Ping(ctx); err != nil {
		logger.Fatal().Err(err).Msg("Failed to connect to Docker daemon")
	}
	logger.Info().Msg("Docker client initialized")

	// Pull tool image
	logger.Info().Str("image", cfg.ToolImage).Msg("Pulling tool image")
	if err := dockerCli.PullImage(ctx); err != nil {
		logger.Warn().Err(err).Msg("Failed to pull image, will try to use existing")
	}

	// Initialize LLM client
	llmClient := llm.NewClient(cfg.OllamaURL)
	logger.Info().Str("url", cfg.OllamaURL).Msg("LLM client initialized")

	// Initialize storage manager
	storageMgr := storage.NewManager(cfg.MaxFileSize)
	logger.Info().Int64("max_file_size", cfg.MaxFileSize).Msg("Storage manager initialized")

	// Initialize session manager
	sessionMgr := session.NewManager(cfg.SessionsDir)
	logger.Info().Msg("Session manager initialized")

	// Start session cleanup goroutine
	cleanupCtx, cancelCleanup := context.WithCancel(ctx)
	defer cancelCleanup()

	go sessionMgr.StartCleanup(
		cleanupCtx,
		cfg.CleanupInterval,
		cfg.SessionTimeout,
		dockerCli.CleanupContainer,
	)
	logger.Info().
		Dur("interval", cfg.CleanupInterval).
		Dur("timeout", cfg.SessionTimeout).
		Msg("Session cleanup started")

	// Initialize API server
	server := api.NewServer(
		sessionMgr,
		dockerCli,
		llmClient,
		storageMgr,
		cfg.CommandTimeout,
		cfg.ContainerCPUs,
		cfg.ContainerMemory,
		cfg.HostSessionsDir,
	)

	router := server.SetupRoutes()

	// HTTP server
	httpServer := &http.Server{
		Addr:         ":" + cfg.ServerPort,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info().Str("port", cfg.ServerPort).Msg("Starting HTTP server")
		serverErrors <- httpServer.ListenAndServe()
	}()

	// Wait for interrupt signal
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		logger.Fatal().Err(err).Msg("Server error")

	case sig := <-shutdown:
		logger.Info().Str("signal", sig.String()).Msg("Shutdown signal received")

		// Graceful shutdown
		shutdownCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()

		// Stop HTTP server
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Error().Err(err).Msg("HTTP server shutdown error")
			httpServer.Close()
		}

		// Stop cleanup goroutine
		cancelCleanup()

		// Cleanup all sessions
		logger.Info().Msg("Cleaning up all sessions")
		sessions := sessionMgr.GetStore().List()
		for _, sess := range sessions {
			if sess.ContainerID != "" {
				if err := dockerCli.CleanupContainer(sess.ID, sess.ContainerID); err != nil {
					logger.Error().
						Err(err).
						Str("session_id", sess.ID).
						Msg("Failed to cleanup container")
				}
			}
		}

		logger.Info().Msg("Shutdown complete")
	}
}
