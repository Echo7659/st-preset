package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"stpreset/internal/domain"
)

// Response 保留上游状态、响应头和正文流，调用方负责关闭正文。
type Response struct {
	StatusCode int
	Header     http.Header
	Body       io.ReadCloser
}

// Client 负责向 OpenAI Chat Completions 兼容上游发送请求。
type Client struct{}

// Send 使用上游配置发送已经编译完成的 JSON 请求。
func (Client) Send(ctx context.Context, configuration domain.Upstream, payload []byte) (Response, error) {
	endpoint, err := completionEndpoint(configuration.BaseURL)
	if err != nil {
		return Response{}, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return Response{}, fmt.Errorf("create upstream request: %w", err)
	}
	applyHeaders(request, configuration, "application/json, text/event-stream")

	timeout := time.Duration(configuration.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	client := &http.Client{Timeout: timeout}
	response, err := client.Do(request)
	if err != nil {
		return Response{}, fmt.Errorf("call upstream: %w", err)
	}
	return Response{StatusCode: response.StatusCode, Header: response.Header.Clone(), Body: response.Body}, nil
}

// ListModels 调用渠道的 OpenAI-compatible models 接口并规范化结果。
func (Client) ListModels(ctx context.Context, configuration domain.Upstream) ([]domain.UpstreamModel, error) {
	endpoint, err := modelsEndpoint(configuration.BaseURL)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create models request: %w", err)
	}
	applyHeaders(request, configuration, "application/json")
	timeout := time.Duration(configuration.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	response, err := (&http.Client{Timeout: timeout}).Do(request)
	if err != nil {
		return nil, fmt.Errorf("call upstream models: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream models returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	models, err := decodeModels(body)
	if err != nil {
		return nil, err
	}
	return models, nil
}

func applyHeaders(request *http.Request, configuration domain.Upstream, accept string) {
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", accept)
	if configuration.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+configuration.APIKey)
	}
	for key, value := range configuration.Headers {
		request.Header.Set(key, value)
	}
}

func decodeModels(body []byte) ([]domain.UpstreamModel, error) {
	type modelValue struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		OwnedBy string `json:"owned_by"`
	}
	var envelope struct {
		Data   []modelValue `json:"data"`
		Models []modelValue `json:"models"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode upstream models: %w", err)
	}
	values := envelope.Data
	if len(values) == 0 {
		values = envelope.Models
	}
	if len(values) == 0 {
		var direct []modelValue
		if json.Unmarshal(body, &direct) == nil {
			values = direct
		}
	}
	models := make([]domain.UpstreamModel, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		id := strings.TrimSpace(value.ID)
		if id == "" {
			id = strings.TrimPrefix(strings.TrimSpace(value.Name), "models/")
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, domain.UpstreamModel{ID: id, Name: value.Name, OwnedBy: value.OwnedBy})
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("upstream models response contains no model identifiers")
	}
	return models, nil
}

func completionEndpoint(baseURL string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid upstream base URL %q", baseURL)
	}
	switch {
	case strings.HasSuffix(parsed.Path, "/chat/completions"):
		return parsed.String(), nil
	case parsed.Path != "" && parsed.Path != "/":
		parsed.Path += "/chat/completions"
	default:
		parsed.Path = "/v1/chat/completions"
	}
	return parsed.String(), nil
}

func modelsEndpoint(baseURL string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid upstream base URL %q", baseURL)
	}
	switch {
	case strings.HasSuffix(parsed.Path, "/models"):
		return parsed.String(), nil
	case strings.HasSuffix(parsed.Path, "/chat/completions"):
		parsed.Path = strings.TrimSuffix(parsed.Path, "/chat/completions") + "/models"
	case parsed.Path != "" && parsed.Path != "/":
		parsed.Path += "/models"
	default:
		parsed.Path = "/v1/models"
	}
	return parsed.String(), nil
}
