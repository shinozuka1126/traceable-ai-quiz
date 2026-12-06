// Package gateway 是组卷领域调用课程网关的客户端。
//
// 约束（design.md D8）：出站只允许服务端配置的课程网关，origin 与端口精确匹配，
// 默认 HTTPS；禁止跨 origin 重定向；密钥只在服务端使用，不写日志、不回传。
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"traceable-ai-quiz/internal/quiz/prompt"
)

var (
	// ErrTimeout 表示网关调用超出预算。
	ErrTimeout = errors.New("网关调用超时")
	// ErrBlocked 表示出站地址不在允许范围（含跨 origin 重定向）。
	ErrBlocked = errors.New("出站地址不在白名单")
	// ErrUpstream 表示网关返回非 200 或响应结构不符。
	ErrUpstream = errors.New("网关返回错误")
)

// Config 是网关客户端配置。
type Config struct {
	BaseURL string
	APIKey  string
	Model   string
	Timeout time.Duration
}

// Client 只能访问构造时给定的网关地址。
type Client struct {
	endpoint *url.URL
	origin   string
	apiKey   string
	model    string
	http     *http.Client
}

// New 校验配置并构造客户端。BaseURL 必须是 http/https 的绝对地址。
func New(cfg Config) (*Client, error) {
	base, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("网关地址无效")
	}
	if base.Scheme != "https" && base.Scheme != "http" {
		return nil, fmt.Errorf("网关地址必须是 http 或 https")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, fmt.Errorf("缺少对话模型名")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	endpoint := *base
	endpoint.Path = path.Join(base.Path, "chat/completions")
	// 只允许访问配置的 origin：任何重定向都直接失败，不跟随到别的地址。
	return &Client{
		endpoint: &endpoint,
		origin:   base.Scheme + "://" + base.Host,
		apiKey:   cfg.APIKey,
		model:    cfg.Model,
		http: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return ErrBlocked
			},
		},
	}, nil
}

// Endpoint 返回组装后的请求地址，供诊断与测试断言；不含密钥。
func (c *Client) Endpoint() string { return c.endpoint.String() }

type chatRequest struct {
	Model       string           `json:"model"`
	Messages    []prompt.Message `json:"messages"`
	Temperature float64          `json:"temperature"`
	Stream      bool             `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Chat 发起一次非流式对话并返回助手正文。
func (c *Client) Chat(ctx context.Context, messages []prompt.Message) (string, error) {
	payload, err := json.Marshal(chatRequest{Model: c.model, Messages: messages, Temperature: 0, Stream: false})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	response, err := c.http.Do(request)
	if err != nil {
		if errors.Is(err, ErrBlocked) {
			return "", ErrBlocked
		}
		if isTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
			return "", ErrTimeout
		}
		return "", fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", ErrUpstream
	}
	if response.StatusCode != http.StatusOK {
		// 只报状态码，不回传响应体，避免把上游细节写进错误与日志。
		return "", fmt.Errorf("%w: 状态码 %d", ErrUpstream, response.StatusCode)
	}
	var decoded chatResponse
	if err = json.Unmarshal(body, &decoded); err != nil || len(decoded.Choices) == 0 {
		return "", fmt.Errorf("%w: 响应结构不符", ErrUpstream)
	}
	return decoded.Choices[0].Message.Content, nil
}

func isTimeout(err error) bool {
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}
	return false
}
