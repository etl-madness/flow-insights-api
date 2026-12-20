package rest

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
)

type Operation struct {
	Name       string            `json:"name"`
	Method     string            `json:"method"`
	Path       string            `json:"path"`
	QueryNames []string          `json:"query_names,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
}

type Connector struct {
	BaseURL      string
	AllowedHosts []string
	Operations   map[string]Operation
	Timeout      time.Duration
	MaxBody      int64
	Client       *http.Client
}

func New(baseURL string, allowedHosts []string, operations []Operation, timeout time.Duration) (*Connector, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return nil, fmt.Errorf("base URL scheme is not http or https")
	}
	allowMap := make(map[string]Operation, len(operations))
	for _, operation := range operations {
		method := strings.ToUpper(strings.TrimSpace(operation.Method))
		if method != http.MethodGet && method != http.MethodPost {
			return nil, fmt.Errorf("unsupported REST operation method %q", operation.Method)
		}
		operation.Method = method
		if operation.Name == "" || operation.Path == "" {
			return nil, fmt.Errorf("REST operation name and path are required")
		}
		allowMap[operation.Name] = operation
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Connector{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		AllowedHosts: allowedHosts,
		Operations:   allowMap,
		Timeout:      timeout,
		MaxBody:      10 << 20,
		Client:       &http.Client{Timeout: timeout},
	}, nil
}

func (c *Connector) Execute(ctx context.Context, operationName string, parameters map[string]any) (map[string]any, error) {
	operation, ok := c.Operations[operationName]
	if !ok {
		return nil, fmt.Errorf("REST operation is not allow-listed")
	}
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, err
	}
	if !c.hostAllowed(base.Hostname()) {
		return nil, fmt.Errorf("REST host is not allow-listed")
	}

	path, err := url.Parse(operation.Path)
	if err != nil {
		return nil, fmt.Errorf("invalid operation path: %w", err)
	}
	requestURL := *base
	requestURL.Path = strings.TrimRight(requestURL.Path, "/") + "/" + strings.TrimLeft(path.Path, "/")
	query := requestURL.Query()
	for _, name := range operation.QueryNames {
		if value, exists := parameters[name]; exists {
			query.Set(name, fmt.Sprint(value))
		}
	}
	requestURL.RawQuery = query.Encode()

	var body io.Reader
	if operation.Method == http.MethodPost {
		payload, err := json.Marshal(parameters)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, operation.Method, requestURL.String(), body)
	if err != nil {
		return nil, err
	}
	for name, value := range operation.Headers {
		req.Header.Set(name, value)
	}
	if operation.Method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("REST source returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, c.MaxBody+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > c.MaxBody {
		return nil, fmt.Errorf("REST source response exceeds maximum size")
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("REST source returned invalid JSON")
	}
	return map[string]any{"data": decoded, "status_code": resp.StatusCode}, nil
}

func (c *Connector) hostAllowed(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	for _, allowed := range c.AllowedHosts {
		if strings.EqualFold(strings.TrimSpace(allowed), host) {
			return true
		}
	}
	return false
}
