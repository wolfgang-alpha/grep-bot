package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"grep-bot/internal/session"
	"grep-bot/pkg/logger"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

type GenerateRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

type GenerateResponse struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

type StreamCallback func(chunk string) error

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

func (c *Client) Generate(ctx context.Context, prompt string, callback StreamCallback) (string, error) {
	url := fmt.Sprintf("%s/api/generate", c.baseURL)

	reqBody := GenerateRequest{
		Model:  "devstral",
		Prompt: prompt,
		Stream: true,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	logger.Info().Str("url", url).Msg("Sending request to Ollama")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("ollama returned status %d: %s", resp.StatusCode, string(body))
	}

	var fullResponse strings.Builder
	decoder := json.NewDecoder(resp.Body)

	for {
		var genResp GenerateResponse
		if err := decoder.Decode(&genResp); err != nil {
			if err == io.EOF {
				break
			}
			return "", fmt.Errorf("failed to decode response: %w", err)
		}

		fullResponse.WriteString(genResp.Response)

		if callback != nil {
			if err := callback(genResp.Response); err != nil {
				return "", fmt.Errorf("callback error: %w", err)
			}
		}

		if genResp.Done {
			break
		}
	}

	return fullResponse.String(), nil
}

func (c *Client) Chat(ctx context.Context, userMessage string, files []string, history []session.ChatMessage, callback StreamCallback) (string, error) {
	prompt := BuildPrompt(userMessage, files, history)
	return c.Generate(ctx, prompt, callback)
}
