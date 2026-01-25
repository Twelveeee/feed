package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Twelveeee/self-feed/pkg/config"
)

// Client LLM客户端
type Client struct {
	cfg        *config.LLMConfig
	httpClient *http.Client
	limiter    *RateLimiter
}

// NewClient 创建LLM客户端
func NewClient(cfg *config.LLMConfig) *Client {
	return &Client{
		cfg:        cfg,
		httpClient: &http.Client{},
		limiter:    NewRateLimiter(cfg.RPM),
	}
}

// ChatRequest OpenAI兼容的聊天请求
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

// Message 消息结构
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatResponse OpenAI兼容的聊天响应
type ChatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
}

// Complete 调用LLM完成文本生成
func (c *Client) Complete(ctx context.Context, prompt string) (string, error) {
	// 等待限速器
	if err := c.limiter.Wait(ctx); err != nil {
		return "", fmt.Errorf("rate limiter wait failed: %w", err)
	}

	// 构建请求
	reqBody := ChatRequest{
		Model: c.cfg.Model,
		Messages: []Message{
			{Role: "user", Content: prompt},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	// 确定API端点
	apiURL := c.getAPIURL()

	req, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)

	// 发送请求
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var chatResp ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("no choices in response")
	}

	slog.DebugContext(ctx, "llm Complete", "llm name", c.cfg.Name)
	return strings.TrimSpace(chatResp.Choices[0].Message.Content), nil
}

// getAPIURL 获取API端点URL
func (c *Client) getAPIURL() string {
	if c.cfg.BaseURL != "" {
		return strings.TrimSuffix(c.cfg.BaseURL, "/") + "/chat/completions"
	}

	// 根据provider返回默认URL
	switch c.cfg.Provider {
	case "openai":
		return "https://api.openai.com/v1/chat/completions"
	case "deepseek":
		return "https://api.deepseek.com/v1/chat/completions"
	case "gemini":
		return "https://generativelanguage.googleapis.com/v1beta/chat/completions"
	default:
		return "https://api.openai.com/v1/chat/completions"
	}
}

// Close 关闭客户端
func (c *Client) Close() {
	if c.limiter != nil {
		c.limiter.Stop()
	}
}
