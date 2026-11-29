package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/locale"
)

const (
	resendAPIURL = "https://api.resend.com/emails"
	// resendFromAddress is the verified SuJin sender. The display name is
	// cosmetic; the address itself is noreply@sujinai.com.
	resendFromAddress = "SuJin AI <noreply@sujinai.com>"
	resendAPIEnv      = "RESEND_API_KEY"
)

var (
	resendHTTPClient = &http.Client{Timeout: 15 * time.Second}
	resendClientMu   sync.RWMutex
)

func resendAPIKey() string {
	return strings.TrimSpace(os.Getenv(resendAPIEnv))
}

func currentResendClient() *http.Client {
	resendClientMu.RLock()
	defer resendClientMu.RUnlock()
	if resendHTTPClient == nil {
		return &http.Client{Timeout: 15 * time.Second}
	}
	return resendHTTPClient
}

// passwordResetSettingEnabled reports whether forgot-password is available.
// An explicit stored value wins. When the setting has never been saved and
// Resend is configured, the code flow is on.
func passwordResetSettingEnabled(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return resendAPIKey() != ""
	}
	return raw == "true"
}

// EmailLocale prefers Accept-Language, then the shared sujin_lang cookie,
// then a leftover sub2api_locale cookie. Empty means the mailer should use
// the language remembered for that address.
func EmailLocale(header, sujinCookie, legacyCookie string) string {
	if strings.TrimSpace(header) != "" {
		return header
	}
	if code, ok := locale.Canonical(sujinCookie); ok {
		return code
	}
	if code, ok := locale.Canonical(legacyCookie); ok {
		return code
	}
	return ""
}

type resendEmailPayload struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
}

type resendErrorBody struct {
	Message string `json:"message"`
	Name    string `json:"name"`
}

// sendResendEmail posts one transactional message. The idempotency key is a
// hash of the payload so a retry does not double-send, and neither the key
// nor the error text includes the message body.
func sendResendEmail(ctx context.Context, to, subject, htmlBody string) error {
	apiKey := resendAPIKey()
	if apiKey == "" {
		return ErrEmailNotConfigured
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("resend: missing recipient")
	}

	payload, err := json.Marshal(resendEmailPayload{
		From:    resendFromAddress,
		To:      []string{to},
		Subject: subject,
		HTML:    htmlBody,
	})
	if err != nil {
		return fmt.Errorf("resend: encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resendAPIURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("resend: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", resendIdempotencyKey(to, subject, htmlBody))

	resp, err := currentResendClient().Do(req)
	if err != nil {
		return fmt.Errorf("resend: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}

	limited := io.LimitReader(resp.Body, 4096)
	raw, _ := io.ReadAll(limited)
	message := strings.TrimSpace(string(raw))
	var parsed resendErrorBody
	if err := json.Unmarshal(raw, &parsed); err == nil && strings.TrimSpace(parsed.Message) != "" {
		message = strings.TrimSpace(parsed.Message)
	}
	if message == "" {
		message = resp.Status
	}
	return fmt.Errorf("resend: status %d: %s", resp.StatusCode, message)
}

func resendIdempotencyKey(to, subject, htmlBody string) string {
	sum := sha256.Sum256([]byte(to + "\n" + subject + "\n" + htmlBody))
	return "auth-email/" + hex.EncodeToString(sum[:16])
}
