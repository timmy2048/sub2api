package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type apiClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func newAPIClient(token string) *apiClient {
	return &apiClient{
		baseURL: "https://api.telegram.org",
		token:   token,
		httpClient: &http.Client{
			Timeout: 35 * time.Second,
		},
	}
}

func (c *apiClient) SendMessage(ctx context.Context, chatID int64, text string, buttons [][]Button) error {
	body := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	if markup := inlineKeyboard(buttons); markup != nil {
		body["reply_markup"] = markup
	}
	return c.call(ctx, "sendMessage", body, nil)
}

func (c *apiClient) AnswerCallback(ctx context.Context, callbackID string) error {
	if strings.TrimSpace(callbackID) == "" {
		return nil
	}
	return c.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": callbackID}, nil)
}

func (c *apiClient) GetUpdates(ctx context.Context, offset int64) ([]rawUpdate, error) {
	var response struct {
		OK     bool        `json:"ok"`
		Result []rawUpdate `json:"result"`
	}
	err := c.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         25,
		"allowed_updates": []string{"message", "callback_query"},
	}, &response)
	if err != nil {
		return nil, err
	}
	if !response.OK {
		return nil, fmt.Errorf("telegram getUpdates was rejected")
	}
	return response.Result, nil
}

func (c *apiClient) SetWebhook(ctx context.Context, webhookURL, secret string) error {
	return c.call(ctx, "setWebhook", map[string]any{
		"url":             webhookURL,
		"secret_token":    secret,
		"allowed_updates": []string{"message", "callback_query"},
	}, nil)
}

func (c *apiClient) DeleteWebhook(ctx context.Context) error {
	return c.call(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": false}, nil)
}

func (c *apiClient) call(ctx context.Context, method string, payload any, dest any) error {
	if c == nil || c.token == "" {
		return fmt.Errorf("telegram client is not configured")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/bot" + c.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return c.redact(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return c.redact(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return c.redact(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.redact(fmt.Errorf("telegram %s returned %d", method, resp.StatusCode))
	}
	if dest == nil {
		return nil
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return c.redact(err)
	}
	return nil
}

func (c *apiClient) redact(err error) error {
	if err == nil || c == nil || c.token == "" {
		return err
	}
	return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), c.token, "[redacted]"))
}

func inlineKeyboard(buttons [][]Button) map[string]any {
	if len(buttons) == 0 {
		return nil
	}
	rows := make([][]map[string]string, 0, len(buttons))
	for _, row := range buttons {
		items := make([]map[string]string, 0, len(row))
		for _, button := range row {
			if button.Text == "" || button.Data == "" {
				continue
			}
			items = append(items, map[string]string{"text": button.Text, "callback_data": button.Data})
		}
		if len(items) > 0 {
			rows = append(rows, items)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return map[string]any{"inline_keyboard": rows}
}
