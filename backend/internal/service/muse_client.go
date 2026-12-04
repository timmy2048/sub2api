package service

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

// MuseEngineClient talks to the internal headless engine. Callers must not
// expose this key or these URLs to end users.
type MuseEngineClient struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

func (c *MuseEngineClient) client() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 300 * time.Second}
}

func (c *MuseEngineClient) enabled() bool {
	return c != nil && strings.TrimSpace(c.BaseURL) != "" && strings.TrimSpace(c.APIKey) != ""
}

type museAPIError struct {
	Status  int
	Message string
	Body    []byte
}

func (e *museAPIError) Error() string {
	if e == nil {
		return "media engine request failed"
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("media engine HTTP %d", e.Status)
}

func (c *MuseEngineClient) do(ctx context.Context, method, path string, body any, out any) error {
	if !c.enabled() {
		return fmt.Errorf("media engine is not configured")
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	endpoint := strings.TrimRight(c.BaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return &museAPIError{Status: resp.StatusCode, Message: museErrorMessage(raw), Body: raw}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func museErrorMessage(raw []byte) string {
	var envelope struct {
		Detail any `json:"detail"`
		Error  struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		text := strings.TrimSpace(string(raw))
		if text == "" {
			return "media engine request failed"
		}
		return text
	}
	if envelope.Error.Message != "" {
		return envelope.Error.Message
	}
	switch detail := envelope.Detail.(type) {
	case string:
		if detail != "" {
			return detail
		}
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "media engine request failed"
	}
	return text
}

func (c *MuseEngineClient) Health(ctx context.Context) error {
	if c == nil || strings.TrimSpace(c.BaseURL) == "" {
		return fmt.Errorf("media engine base URL is empty")
	}
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("media engine health check failed: %s", museErrorMessage(raw))
	}
	return nil
}

type museAddedAccount struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	ExpiresAt *int64 `json:"expires_at"`
}

type museCreateAccountsResponse struct {
	Added            []museAddedAccount `json:"added"`
	Count            int                `json:"count"`
	EssentialMissing []string           `json:"essential_missing"`
	Warning          string             `json:"warning"`
}

func (c *MuseEngineClient) CreateAccount(ctx context.Context, body map[string]any) (*museCreateAccountsResponse, error) {
	var out museCreateAccountsResponse
	if err := c.do(ctx, http.MethodPost, "/admin/accounts", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *MuseEngineClient) PatchAccount(ctx context.Context, id string, body map[string]any) error {
	return c.do(ctx, http.MethodPatch, "/admin/accounts/"+url.PathEscape(id), body, nil)
}

func (c *MuseEngineClient) DeleteAccount(ctx context.Context, id string) error {
	err := c.do(ctx, http.MethodDelete, "/admin/accounts/"+url.PathEscape(id), nil, nil)
	if api, ok := err.(*museAPIError); ok && api.Status == http.StatusNotFound {
		return nil
	}
	return err
}

func (c *MuseEngineClient) ReplaceCookies(ctx context.Context, id string, body map[string]any) error {
	return c.do(ctx, http.MethodPost, "/admin/accounts/"+url.PathEscape(id)+"/cookies", body, nil)
}

func (c *MuseEngineClient) ListAccounts(ctx context.Context) ([]map[string]any, error) {
	var out struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := c.do(ctx, http.MethodGet, "/admin/accounts", nil, &out); err != nil {
		return nil, err
	}
	return out.Accounts, nil
}

func (c *MuseEngineClient) TestAccount(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/admin/accounts/"+url.PathEscape(id)+"/test", map[string]any{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) TestProxy(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/admin/accounts/"+url.PathEscape(id)+"/proxy/test", map[string]any{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) Quota(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/admin/accounts/"+url.PathEscape(id)+"/quota", map[string]any{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) Keepalive(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/admin/accounts/"+url.PathEscape(id)+"/keepalive", map[string]any{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) GenerateImage(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/v1/images/generations", body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) EditImage(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/v1/images/edits", body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) CreateVideo(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/v1/videos", body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) GetVideo(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodGet, "/v1/videos/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ExtendVideo asks the engine to continue a completed video by one
// segment. The directive is the segment text (max 1000 chars, enforced by
// the engine). Errors use the OpenAI shape: the message is error.message,
// already extracted by museErrorMessage. A 409 means the source cannot be
// extended (not completed, no triple recorded, chain already at 6 steps,
// or the serving account is gone); a head-guard rejection instead arrives
// later, as a failed task whose error starts "source not extendable: ".
func (c *MuseEngineClient) ExtendVideo(ctx context.Context, taskID string, directive string) (map[string]any, error) {
	var out map[string]any
	if err := c.do(ctx, http.MethodPost, "/v1/videos/"+url.PathEscape(taskID)+"/extend", map[string]any{"directive": directive}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *MuseEngineClient) DownloadMedia(ctx context.Context, mediaURL string) ([]byte, string, error) {
	if !c.enabled() {
		return nil, "", fmt.Errorf("media engine is not configured")
	}
	endpoint := mediaURL
	if strings.HasPrefix(mediaURL, "/") {
		endpoint = strings.TrimRight(c.BaseURL, "/") + mediaURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode >= 400 {
		return nil, "", &museAPIError{Status: resp.StatusCode, Message: museErrorMessage(raw), Body: raw}
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(raw)
	}
	return raw, contentType, nil
}

func (c *MuseEngineClient) DeleteMedia(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	err := c.do(ctx, http.MethodDelete, "/admin/media/"+url.PathEscape(name), nil, nil)
	if api, ok := err.(*museAPIError); ok && api.Status == http.StatusNotFound {
		return nil
	}
	return err
}
