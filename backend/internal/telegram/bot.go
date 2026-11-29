package telegram

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const (
	confirmHeader = "X-Sujin-Crypto-Confirm"
	webhookHeader = "X-Telegram-Bot-Api-Secret-Token"
)

// Runner receives Telegram updates and exposes the crypto confirmation endpoint.
type Runner struct {
	cfg     Config
	service *Service
	client  *apiClient

	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

// NewRunner wires the bot when TELEGRAM_BOT_TOKEN is set. An empty token leaves it disabled.
func NewRunner(
	db *sql.DB,
	users service.UserRepository,
	keys *service.APIKeyService,
	usage *service.UsageService,
	payments *service.PaymentService,
	settings *service.SettingService,
	engine *gin.Engine,
	jwtAuth middleware.JWTAuthMiddleware,
) (*Runner, error) {
	cfg, err := LoadFromEnv()
	if err != nil {
		return nil, err
	}
	runner := &Runner{cfg: cfg}
	if !cfg.Enabled {
		return runner, nil
	}
	store := newSQLStore(db)
	svc := newService(users, keys, usage, payments, store, store, cfg, settingDefaults{settings: settings})
	svc.binder = newSQLBinder(db)
	runner.service = svc
	runner.client = newAPIClient(cfg.Token)
	if engine != nil {
		runner.mount(engine)
		if jwtAuth != nil {
			runner.mountBind(engine, gin.HandlerFunc(jwtAuth))
		}
	}
	return runner, nil
}

// Start begins long polling, or registers the webhook when a URL is configured.
func (r *Runner) Start(ctx context.Context) {
	if r == nil || !r.cfg.Enabled || r.client == nil || r.service == nil {
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	r.cancel = cancel
	r.done = make(chan struct{})
	go func() {
		defer close(r.done)
		if err := registerCommandMenu(runCtx, r.client); err != nil {
			slog.Error("telegram command menu registration failed", "error", err)
		}
		if r.cfg.WebhookURL != "" {
			if err := r.client.SetWebhook(runCtx, r.cfg.WebhookURL, r.cfg.WebhookSecret); err != nil {
				slog.Error("telegram webhook registration failed", "error", err)
			} else {
				slog.Info("telegram bot enabled", "mode", "webhook")
			}
			<-runCtx.Done()
			return
		}
		if err := r.client.DeleteWebhook(runCtx); err != nil {
			slog.Error("telegram polling setup failed", "error", err)
		}
		slog.Info("telegram bot enabled", "mode", "polling")
		r.poll(runCtx)
	}()
}

// Stop ends polling or the webhook registration wait.
func (r *Runner) Stop() {
	if r == nil || r.cancel == nil {
		return
	}
	r.once.Do(func() {
		r.cancel()
		if r.done != nil {
			select {
			case <-r.done:
			case <-time.After(5 * time.Second):
			}
		}
	})
}

func (r *Runner) mount(engine *gin.Engine) {
	engine.POST("/api/v1/telegram/webhook", r.webhook)
	engine.POST("/api/v1/telegram/crypto/confirm", r.confirm)
}

func (r *Runner) mountBind(engine *gin.Engine, auth gin.HandlerFunc) {
	if engine == nil || auth == nil || r == nil || r.service == nil {
		return
	}
	group := engine.Group("/api/v1/user/telegram", auth)
	group.POST("/bind-code", r.issueBindCode)
	group.GET("/binding", r.bindingStatus)
}

func (r *Runner) poll(ctx context.Context) {
	var offset int64
	for {
		if ctx.Err() != nil {
			return
		}
		updates, err := r.client.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("telegram poll failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			continue
		}
		for _, raw := range updates {
			if raw.UpdateID >= offset {
				offset = raw.UpdateID + 1
			}
			update, ok := parseRawUpdate(raw)
			if !ok {
				continue
			}
			r.dispatch(ctx, update)
		}
	}
}

func (r *Runner) dispatch(ctx context.Context, update Update) {
	replies := r.service.Handle(ctx, update)
	for _, reply := range replies {
		if reply.CallbackID != "" {
			if err := r.client.AnswerCallback(ctx, reply.CallbackID); err != nil {
				slog.Error("telegram callback ack failed", "error", err)
			}
		}
		if reply.Text == "" || reply.ChatID == 0 {
			continue
		}
		if err := r.client.SendMessage(ctx, reply.ChatID, reply.Text, reply.Buttons); err != nil {
			slog.Error("telegram send failed", "chat_id", reply.ChatID, "error", err)
		}
	}
}

func (r *Runner) webhook(c *gin.Context) {
	if r == nil || !r.cfg.Enabled || !secretMatch(c.GetHeader(webhookHeader), r.cfg.WebhookSecret) {
		c.Status(http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	var raw rawUpdate
	if err := json.Unmarshal(body, &raw); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	update, ok := parseRawUpdate(raw)
	if ok {
		r.dispatch(c.Request.Context(), update)
	}
	c.Status(http.StatusOK)
}

func (r *Runner) confirm(c *gin.Context) {
	if r == nil || !r.cfg.Enabled || r.cfg.ConfirmSecret == "" || !secretMatch(c.GetHeader(confirmHeader), r.cfg.ConfirmSecret) {
		c.Status(http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	var req struct {
		OrderID        int64  `json:"order_id"`
		TransactionRef string `json:"transaction_ref"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	if err := r.service.ConfirmOrder(c.Request.Context(), req.OrderID, req.TransactionRef); err != nil {
		slog.Error("telegram crypto confirmation failed", "order_id", req.OrderID, "error", err)
		c.Status(http.StatusConflict)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (r *Runner) issueBindCode(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || r == nil || r.service == nil {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	ticket, err := r.service.IssueBindCode(c.Request.Context(), subject.UserID)
	if err != nil {
		writeBindError(c, err)
		return
	}
	response.Success(c, gin.H{
		"code":         ticket.Code,
		"expires_at":   ticket.ExpiresAt.UTC().Format(time.RFC3339),
		"deep_link":    ticket.DeepLink,
		"bot_username": ticket.BotUsername,
	})
}

func (r *Runner) bindingStatus(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || r == nil || r.service == nil {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	status, err := r.service.BindStatus(c.Request.Context(), subject.UserID)
	if err != nil {
		writeBindError(c, err)
		return
	}
	response.Success(c, gin.H{
		"bound":             status.Bound,
		"telegram_user_id":  status.TelegramUserID,
		"telegram_username": status.TelegramUsername,
	})
}

func writeBindError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errBindUserNotFound):
		response.NotFound(c, "User not found")
	case errors.Is(err, errBindInactive), errors.Is(err, errBindNotWebsite):
		response.Forbidden(c, "This account cannot link Telegram")
	case errors.Is(err, errBindTaken):
		response.Error(c, http.StatusConflict, "This account is already linked to Telegram")
	case errors.Is(err, errBindUnavailable):
		response.Error(c, http.StatusServiceUnavailable, "Telegram linking is unavailable")
	default:
		response.InternalError(c, "Could not create a Telegram link code")
	}
}

func secretMatch(got, want string) bool {
	got = strings.TrimSpace(got)
	want = strings.TrimSpace(want)
	if got == "" || want == "" || len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// Enabled reports whether the bot process should run.
func (r *Runner) Enabled() bool {
	return r != nil && r.cfg.Enabled
}
