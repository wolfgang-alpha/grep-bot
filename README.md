# grep-bot

An AI-powered CLI tool assistant for log and error analysis. Upload log files, ask questions in natural language, and let an LLM suggest and automatically execute safe shell commands to analyze them — all in your browser.

![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)

## Overview

grep-bot combines a Go backend, a vanilla JS frontend, and an Ollama-hosted LLM (Devstral) to provide an interactive chat interface for log analysis. The LLM suggests commands (`grep`, `awk`, `sed`, etc.) which are automatically validated and executed in isolated Docker containers. Results stream back in real time.

### Architecture

```
┌─────────────────────────────────────────────────┐
│  Browser                                        │
│                                                 │
│  ┌──────────┬──────────────┬──────────────────┐ │
│  │  Files   │   Console    │      Chat        │ │
│  │ (Upload) │  (Output)    │  (LLM + Input)   │ │
│  └──────────┴──────────────┴──────────────────┘ │
└────────────────────┬────────────────────────────┘
                     │ HTTP / WebSocket
                     ▼
            ┌─────────────────┐
            │   Go Backend    │ (:8081)
            │  (chi router)   │
            └──────┬──────────┘
          ┌────────┼────────────┐
          ▼        ▼            ▼
    ┌──────────┐ ┌──────────┐ ┌──────────────────┐
    │  Ollama  │ │  Docker  │ │  Session Storage │
    │ Devstral │ │  Exec    │ │  (uploads/output)│
    └──────────┘ └──────────┘ └──────────────────┘
```

**Services:**

| Service  | Port | Description |
|----------|------|-------------|
| Frontend | 4547 | Nginx serving the single-page app |
| Backend  | 4548 | Go API server (REST + WebSocket) |

**Key components:**
- **Session management** — UUID-based sessions with 30-minute idle timeout
- **Container isolation** — one Docker container per session (`ubuntu:latest`, no network, 1 CPU / 512 MB RAM)
- **LLM integration** — Ollama at a configurable URL, streaming responses via WebSocket
- **Command validation** — strict whitelist of allowed tools; forbidden operators and path traversal blocked
- **File management** — separate `uploads/` and `outputs/` directories per session, max 100 MB per file

## Prerequisites

- Docker and Docker Compose
- An [Ollama](https://ollama.com) instance running the `devstral` model (default: `http://192.168.0.60:11434`)

## Quick Start

```bash
git clone https://github.com/wolfgang-alpha/grep-bot.git
cd grep-bot
docker compose up --build
```

Open `http://localhost:4547` in your browser.

> **Note:** The microphone feature (speech-to-text) requires HTTPS or `localhost`. It may not work over a plain HTTP LAN address.

## Configuration

All backend settings are passed as environment variables in `docker-compose.yml`:

| Variable | Default | Description |
|---|---|---|
| `SERVER_PORT` | `8081` | Backend listen port |
| `OLLAMA_URL` | `http://192.168.0.60:11434` | Ollama base URL |
| `SESSION_TIMEOUT` | `30m` | Idle session timeout |
| `MAX_FILE_SIZE` | `104857600` | Max upload size in bytes (100 MB) |
| `TOOL_IMAGE` | `ubuntu:latest` | Docker image for command execution |
| `CONTAINER_CPUS` | `1` | CPU limit per container |
| `CONTAINER_MEMORY` | `512m` | Memory limit per container |
| `MAX_CONTAINERS` | `50` | Maximum concurrent containers |
| `CLEANUP_INTERVAL` | `5m` | Session cleanup poll interval |
| `COMMAND_TIMEOUT` | `2m` | Max execution time per command |
| `SESSIONS_DIR` | `/app/sessions` | Sessions directory inside container |
| `HOST_SESSIONS_DIR` | _(absolute host path)_ | Host path for session volume mount |

To use a different Ollama host or model, edit `docker-compose.yml` and `backend/internal/llm/prompts.go`.

## Usage

1. **Upload files** — drag and drop or browse for log files in the left panel.
2. **Ask a question** — type a question in the chat input (e.g. *"How many ERROR lines are in the log?"*).
3. **Review & execute** — the LLM suggests a command; if it passes validation it runs automatically and the output streams to the console.
4. **Download results** — output files saved to `/workspace/outputs/` appear in the file panel for download.

### Allowed Commands

The LLM is restricted to this set of tools:

`grep` `cat` `sort` `awk` `sed` `head` `tail` `wc` `uniq` `cut` `tr` `find` `diff` `xargs` `tee`

Pipes (`|`) and output redirection (`>`) are allowed. Command substitution (`$(…)`), semicolons, `&&`, and backticks are forbidden. All file paths must be inside `/workspace/`.

## Security

- Commands run in an **isolated container** with no network access and limited resources.
- A **strict whitelist** prevents dangerous commands (`rm`, `curl`, `bash`, etc.).
- **Path validation** blocks directory traversal outside `/workspace/`.
- Sessions are automatically cleaned up after 30 minutes of inactivity.
- The Docker socket is mounted in the backend container to manage tool containers — deploy accordingly (trusted network only).

## Development

### Project Structure

```
grep-bot/
├── backend/
│   ├── Dockerfile
│   ├── main.go
│   └── internal/
│       ├── api/          # HTTP handlers, routes, WebSocket hub
│       ├── config/       # Environment-based configuration
│       ├── docker/       # Docker client, container management, executor
│       ├── llm/          # Ollama client, validator, system prompt
│       ├── session/      # Session lifecycle and storage
│       └── storage/      # File upload/download management
├── frontend/
│   ├── Dockerfile
│   ├── nginx.conf
│   └── public/
│       ├── index.html
│       ├── js/           # app.js, api.js, chat.js, upload.js, mic.js
│       └── css/          # styles.css (dark/light theme)
└── docker-compose.yml
```

### Adding Allowed Commands

1. Add the command to `allowedCommands` in `backend/internal/llm/validator.go`.
2. Update the system prompt in `backend/internal/llm/prompts.go`.

### Tech Stack

- **Backend:** Go 1.24, [chi](https://github.com/go-chi/chi), [gorilla/websocket](https://github.com/gorilla/websocket), [Docker SDK](https://github.com/docker/docker), [zerolog](https://github.com/rs/zerolog)
- **Frontend:** Vanilla JS, Nginx (bitnami)
- **LLM:** [Ollama](https://ollama.com) / Devstral

## License

Copyright (C) 2026 Wolfgang Flachberger

This program is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version.

See [LICENSE](LICENSE) for the full license text.
