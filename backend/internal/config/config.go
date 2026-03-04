package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	ServerPort      string
	OllamaURL       string
	SessionTimeout  time.Duration
	MaxFileSize     int64
	ToolImage       string
	ContainerCPUs   string
	ContainerMemory string
	MaxContainers   int
	CleanupInterval time.Duration
	CommandTimeout  time.Duration
	SessionsDir     string
	HostSessionsDir string
}

func Load() *Config {
	sessionsDir := getEnv("SESSIONS_DIR", "/app/sessions")
	return &Config{
		ServerPort:      getEnv("SERVER_PORT", "8081"),
		OllamaURL:       getEnv("OLLAMA_URL", "http://192.168.0.60:11434"),
		SessionTimeout:  getDurationEnv("SESSION_TIMEOUT", 30*time.Minute),
		MaxFileSize:     getInt64Env("MAX_FILE_SIZE", 100*1024*1024), // 100MB
		ToolImage:       getEnv("TOOL_IMAGE", "ubuntu:latest"),
		ContainerCPUs:   getEnv("CONTAINER_CPUS", "1"),
		ContainerMemory: getEnv("CONTAINER_MEMORY", "512m"),
		MaxContainers:   getIntEnv("MAX_CONTAINERS", 50),
		CleanupInterval: getDurationEnv("CLEANUP_INTERVAL", 5*time.Minute),
		CommandTimeout:  getDurationEnv("COMMAND_TIMEOUT", 2*time.Minute),
		SessionsDir:     sessionsDir,
		HostSessionsDir: getEnv("HOST_SESSIONS_DIR", sessionsDir),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getIntEnv(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getInt64Env(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.ParseInt(value, 10, 64); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getDurationEnv(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}
