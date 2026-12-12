package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	MuseTaskQueued     = "queued"
	MuseTaskInProgress = "in_progress"
	MuseTaskCompleted  = "completed"
	MuseTaskFailed     = "failed"
	MuseTaskExpired    = "expired"

	museVideoDurationDefault = 10
	museVideoDurationMax     = 10
)

// MuseInvalidRequestError is a caller error rejected before an account is
// selected or the user is charged.
type MuseInvalidRequestError struct {
	Message string
}

func (e *MuseInvalidRequestError) Error() string {
	if e == nil || strings.TrimSpace(e.Message) == "" {
		return "invalid request"
	}
	return e.Message
}

// MuseMediaTask is a user-owned image or video job.
type MuseMediaTask struct {
	ID             string
	UserID         int64
	APIKeyID       int64
	AccountID      int64
	GroupID        *int64
	Kind           string
	Model          string
	Prompt         string
	Status         string
	Progress       int
	UpstreamTaskID string
	R2Key          string
	PublicURL      string
	Bytes          int64
	Error          string
	PriceUSD       float64
	Charged        bool
	Refunded       bool
	RequestID      string
	ExpiresAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	CompletedAt    *time.Time
	// MuseConversation / MuseTurn / MuseOutput is the engine's "triple":
	// the Muse conversation, turn, and output that produced this video.
	// A completed video carries it; an extend call replays it, so a video
	// without a triple can never be extended (the engine 409s). Captured
	// defensively from upstream responses — missing keys leave these empty
	// and never break an existing flow.
	MuseConversation string
	MuseTurn         string
	MuseOutput       string
	// DurationMS is the wall-clock duration of the delivered clip, in
	// milliseconds, as reported by the engine.
	DurationMS int64
	// AttributionVerdict is the engine's extend verdict for this task
	// ("extended" / "not_extended" / "ambiguous"), empty for a plain
	// segment-1 video and for tasks that predate the engine change.
	AttributionVerdict string
}

// MuseTaskStore persists media jobs for polling, delivery, and refunds.
type MuseTaskStore interface {
	Create(ctx context.Context, task *MuseMediaTask) error
	Get(ctx context.Context, id string) (*MuseMediaTask, error)
	Update(ctx context.Context, task *MuseMediaTask) error
	MarkRefunded(ctx context.Context, id string) (bool, error)
	ListPollable(ctx context.Context, limit int) ([]*MuseMediaTask, error)
	ListExpired(ctx context.Context, now time.Time, limit int) ([]*MuseMediaTask, error)
}

// MuseMediaService runs image and video generation through the internal engine
// and delivers finished files from SuJin AI's own storage.
type MuseMediaService struct {
	settings    *MuseSettingsService
	accounts    AccountRepository
	users       UserRepository
	usage       UsageLogRepository
	billing     *BillingService
	resolver    *ModelPricingResolver
	rateLimits  *RateLimitService
	tasks       MuseTaskStore
	concurrency *ConcurrencyService
	now         func() time.Time
}

func (s *MuseMediaService) Start() {
	if s == nil || s.tasks == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			tasks, err := s.tasks.ListPollable(ctx, 20)
			if err == nil {
				for _, task := range tasks {
					_, _ = s.RefreshVideo(ctx, task)
				}
			}
			_ = s.CleanupExpired(ctx)
			cancel()
		}
	}()
}

func NewMuseMediaService(
	settings *MuseSettingsService,
	accounts AccountRepository,
	users UserRepository,
	usage UsageLogRepository,
	billing *BillingService,
	resolver *ModelPricingResolver,
	rateLimits *RateLimitService,
	tasks MuseTaskStore,
	concurrency *ConcurrencyService,
) *MuseMediaService {
	return &MuseMediaService{
		settings: settings, accounts: accounts, users: users, usage: usage,
		billing: billing, resolver: resolver, rateLimits: rateLimits, tasks: tasks,
		concurrency: concurrency, now: time.Now,
	}
}

type MuseImageResult struct {
	Created int64
	URL     string
	B64     string
	Bytes   int
	R2Key   string
	// AccountID is the Meta Muse account that served the generation. The
	// studio needs it to record the generation in the main usage pipeline.
	AccountID int64
}

func (s *MuseMediaService) GenerateImage(ctx context.Context, apiKey *APIKey, body map[string]any, edit bool) (*MuseImageResult, error) {
	return s.generateImage(ctx, apiKey, body, edit, true)
}

// GenerateStudioImage runs the Meta Muse pool for a signed-in studio user.
// Billing stays with StudioService so the public channel price is charged once.
func (s *MuseMediaService) GenerateStudioImage(ctx context.Context, userID int64, body map[string]any, edit bool) (*MuseImageResult, error) {
	return s.generateImage(ctx, studioPoolKey(userID), body, edit, false)
}

func (s *MuseMediaService) generateImage(ctx context.Context, apiKey *APIKey, body map[string]any, edit bool, charge bool) (*MuseImageResult, error) {
	model := museRequestModel(body, MuseModelImage)
	prompt, _ := body["prompt"].(string)
	format, _ := body["response_format"].(string)
	if format == "" {
		format = "url"
	}
	if apiKey != nil && apiKey.Group != nil && !apiKey.Group.AllowImageGeneration {
		return nil, fmt.Errorf("image generation is disabled for this group")
	}
	account, release, err := s.pickAccount(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	defer release()

	price := 0.0
	requestID := newMuseID("req_")
	if charge {
		price = s.quote(ctx, apiKey, model, "image")
		if err := s.charge(ctx, apiKey, account, model, "image", price, requestID, 1, 0); err != nil {
			return nil, err
		}
	}
	refund := func() {
		if charge {
			s.refund(ctx, apiKey, model, price, requestID, "image")
		}
	}
	client := s.settings.Client(ctx)
	payload := map[string]any{
		"prompt":          prompt,
		"model":           model,
		"response_format": "url",
		"async":           false,
	}
	if size, _ := body["size"].(string); size != "" {
		payload["size"] = size
	}
	if ratio, _ := body["aspect_ratio"].(string); ratio != "" {
		payload["aspect_ratio"] = ratio
	}
	if images := museReferencePayload(body); len(images) > 0 {
		payload["images"] = images
	}
	var upstream map[string]any
	if edit {
		upstream, err = client.EditImage(ctx, payload)
	} else {
		upstream, err = client.GenerateImage(ctx, payload)
	}
	if err != nil {
		s.failAccount(ctx, account, err)
		refund()
		return nil, err
	}
	mediaURL, mediaName := firstMediaURL(upstream)
	if mediaURL == "" {
		refund()
		return nil, fmt.Errorf("image generation returned no file")
	}
	data, contentType, err := client.DownloadMedia(ctx, mediaURL)
	if err != nil {
		refund()
		return nil, err
	}
	_ = client.DeleteMedia(ctx, mediaName)
	result := &MuseImageResult{Created: s.now().Unix(), Bytes: len(data), AccountID: account.ID}
	if format == "b64_json" {
		result.B64 = base64.StdEncoding.EncodeToString(data)
		return result, nil
	}
	key, publicURL, err := s.publish(ctx, "image", contentType, data, extFromName(mediaName, ".png"))
	if err != nil {
		refund()
		return nil, err
	}
	result.R2Key = key
	result.URL = publicURL
	return result, nil
}

func (s *MuseMediaService) CreateVideo(ctx context.Context, apiKey *APIKey, body map[string]any) (*MuseMediaTask, error) {
	return s.createVideo(ctx, apiKey, body, true, 0)
}

// CreateStudioVideo submits a Meta Muse video without charging. StudioService
// bills the public channel price and refunds if this call fails.
func (s *MuseMediaService) CreateStudioVideo(ctx context.Context, userID int64, body map[string]any, price float64) (*MuseMediaTask, error) {
	return s.createVideo(ctx, studioPoolKey(userID), body, false, price)
}

func (s *MuseMediaService) createVideo(ctx context.Context, apiKey *APIKey, body map[string]any, charge bool, quoted float64) (*MuseMediaTask, error) {
	model := museRequestModel(body, MuseModelVideo)
	prompt, _ := body["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("prompt is required")
	}
	duration, err := museVideoDuration(body)
	if err != nil {
		return nil, err
	}
	account, release, err := s.pickAccount(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	release()
	price := quoted
	if charge {
		price = s.quote(ctx, apiKey, model, "video")
	}
	requestID := newMuseID("req_")
	if !charge {
		if id, _ := body["studio_request_id"].(string); strings.TrimSpace(id) != "" {
			requestID = strings.TrimSpace(id)
		}
	}
	delete(body, "studio_request_id")
	task := &MuseMediaTask{
		ID: newMuseID("vid_"), UserID: apiKey.UserID, APIKeyID: apiKey.ID, AccountID: account.ID,
		Kind: "video", Model: model, Prompt: prompt, Status: MuseTaskQueued, RequestID: requestID,
		PriceUSD: price, CreatedAt: s.now(), UpdatedAt: s.now(),
	}
	if apiKey.GroupID != nil {
		task.GroupID = apiKey.GroupID
	}
	if charge {
		if err := s.charge(ctx, apiKey, account, model, "video", price, task.RequestID, 0, 1); err != nil {
			return nil, err
		}
		task.Charged = price > 0
	}
	if s.tasks != nil {
		if err := s.tasks.Create(ctx, task); err != nil {
			if charge {
				s.refund(ctx, apiKey, model, price, task.RequestID, "video")
			}
			return nil, err
		}
	}
	payload := map[string]any{"prompt": prompt, "model": model, "duration": duration}
	if size, _ := body["size"].(string); size != "" {
		payload["size"] = size
	}
	if ratio, _ := body["aspect_ratio"].(string); ratio != "" {
		payload["aspect_ratio"] = ratio
	}
	if images := museReferencePayload(body); len(images) > 0 {
		payload["images"] = images
	}
	upstream, err := s.settings.Client(ctx).CreateVideo(ctx, payload)
	if err != nil {
		s.failAccount(ctx, account, err)
		task.Status = MuseTaskFailed
		task.Error = publicMediaMessage(err.Error())
		task.UpdatedAt = s.now()
		if s.tasks != nil {
			_ = s.tasks.Update(ctx, task)
		}
		if charge {
			s.refundTask(ctx, apiKey, task)
		}
		return nil, err
	}
	task.UpstreamTaskID, _ = upstream["id"].(string)
	if task.UpstreamTaskID == "" {
		task.UpstreamTaskID, _ = upstream["task_id"].(string)
	}
	// The creation response usually carries muse_source: null; capture
	// whatever is there so a later refresh does not have to be the first
	// sighting of the triple.
	applyMuseSource(task, upstream)
	task.Status = MuseTaskQueued
	task.UpdatedAt = s.now()
	if s.tasks != nil {
		_ = s.tasks.Update(ctx, task)
	}
	return task, nil
}

// ExtendStudioVideo asks the engine to continue an existing video by one
// segment. It creates a new local task for the extend attempt (a new
// vid_ id, a fresh request id) and leaves charging and refunds to the
// caller — the chain service bills per segment attempt. The engine 409s
// when the source never completed, has no recorded triple, is already at
// 6 chain steps, or its serving account is gone; that error is returned
// as-is so the caller can fail the segment with a clear message.
func (s *MuseMediaService) ExtendStudioVideo(ctx context.Context, userID int64, taskID string, directive string, price float64) (*MuseMediaTask, error) {
	source, err := s.GetOwnedVideo(ctx, taskID, userID, 0)
	if err != nil {
		return nil, err
	}
	if source.UpstreamTaskID == "" {
		return nil, fmt.Errorf("video has no upstream task")
	}
	upstream, err := s.settings.Client(ctx).ExtendVideo(ctx, source.UpstreamTaskID, directive)
	if err != nil {
		return nil, err
	}
	newUpstreamID, _ := upstream["id"].(string)
	if newUpstreamID == "" {
		newUpstreamID, _ = upstream["task_id"].(string)
	}
	task := &MuseMediaTask{
		ID: newMuseID("vid_"), UserID: userID, APIKeyID: 0, AccountID: source.AccountID,
		Kind: "video", Model: source.Model, Prompt: directive, Status: MuseTaskQueued,
		UpstreamTaskID: newUpstreamID, PriceUSD: price, RequestID: newMuseID("req_"),
		CreatedAt: s.now(), UpdatedAt: s.now(),
	}
	applyMuseSource(task, upstream)
	if s.tasks != nil {
		if err := s.tasks.Create(ctx, task); err != nil {
			return nil, err
		}
	}
	return task, nil
}

// GetStudioVideo returns one of the caller's studio videos by its vid_ id.
func (s *MuseMediaService) GetStudioVideo(ctx context.Context, userID int64, id string) (*MuseMediaTask, error) {
	return s.GetOwnedVideo(ctx, id, userID, 0)
}

func (s *MuseMediaService) RefreshStudioVideo(ctx context.Context, userID int64, id string) (*MuseMediaTask, error) {
	task, err := s.GetOwnedVideo(ctx, id, userID, 0)
	if err != nil {
		return nil, err
	}
	return s.RefreshVideo(ctx, task)
}

func (s *MuseMediaService) EngineEnabled(ctx context.Context) bool {
	if s == nil || s.settings == nil {
		return false
	}
	cfg := s.settings.Runtime(ctx)
	return strings.TrimSpace(cfg.BaseURL) != "" && strings.TrimSpace(cfg.APIKey) != ""
}

func (s *MuseMediaService) RetentionHours(ctx context.Context) int {
	if s == nil || s.settings == nil {
		return 12
	}
	hours := s.settings.Runtime(ctx).R2RetentionHours
	if hours <= 0 {
		return 12
	}
	return hours
}

// RecordStudioUsage records one successfully completed studio generation in
// the main usage pipeline (usage_logs) and marks the serving Meta Muse
// account as used. It is called exactly once per generation, at completion,
// by the studio service — never at charge time and never for failed or
// refunded generations, so those leave no usage_logs row. The studio has no
// API key, so the row is written with api_key_id NULL (migration 258);
// accountID is always the real serving account.
func (s *MuseMediaService) RecordStudioUsage(ctx context.Context, userID int64, accountID int64, model, kind string, price float64, requestID string, images, videos int, imageSize string) {
	if price <= 0 {
		return
	}
	s.writeUsage(ctx, studioPoolKey(userID), accountID, model, kind, price, requestID, images, videos, imageSize)
	if accountID > 0 && s.accounts != nil {
		_ = s.accounts.UpdateLastUsed(ctx, accountID)
	}
}

func studioPoolKey(userID int64) *APIKey {
	return &APIKey{
		UserID: userID,
		Group: &Group{
			Platform:             PlatformMeta,
			AllowImageGeneration: true,
			RateMultiplier:       1,
		},
	}
}

func (s *MuseMediaService) GetOwnedVideo(ctx context.Context, id string, userID, apiKeyID int64) (*MuseMediaTask, error) {
	if s == nil || s.tasks == nil || !strings.HasPrefix(id, "vid_") {
		return nil, fmt.Errorf("video not found")
	}
	task, err := s.tasks.Get(ctx, id)
	if err != nil || task == nil || task.UserID != userID || task.APIKeyID != apiKeyID {
		return nil, fmt.Errorf("video not found")
	}
	if task.ExpiresAt != nil && !task.ExpiresAt.After(s.now()) && task.Status == MuseTaskCompleted {
		task.Status = MuseTaskExpired
		return task, nil
	}
	return task, nil
}

// isUpstreamNotFound reports whether err is a definitive upstream 404: the
// task expired or was never created, so no retry will ever complete it.
// Transient failures (network, 5xx, rate limits) are not 404s and must keep
// retrying.
func isUpstreamNotFound(err error) bool {
	var apiErr *museAPIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

func (s *MuseMediaService) RefreshVideo(ctx context.Context, task *MuseMediaTask) (*MuseMediaTask, error) {
	if task == nil || task.Status == MuseTaskCompleted || task.Status == MuseTaskFailed || task.Status == MuseTaskExpired {
		return task, nil
	}
	if task.UpstreamTaskID == "" || s.settings == nil {
		return task, nil
	}
	upstream, err := s.settings.Client(ctx).GetVideo(ctx, task.UpstreamTaskID)
	if err != nil {
		if isUpstreamNotFound(err) {
			// The upstream task is gone (expired or never existed): it can
			// never complete, so fail it here instead of polling it
			// forever. The studio layer observes the failure through the
			// normal path and refunds the charged generation; API-key
			// tasks are refunded by refundTask below.
			task.Status = MuseTaskFailed
			task.Error = "the upstream video task is no longer available"
			task.UpdatedAt = s.now()
			s.refundTask(ctx, &APIKey{ID: task.APIKeyID, UserID: task.UserID, GroupID: task.GroupID}, task)
			if s.tasks != nil {
				_ = s.tasks.Update(ctx, task)
			}
			return task, nil
		}
		return task, err
	}
	status, _ := upstream["status"].(string)
	// Capture the triple, duration, and attribution verdict on every
	// refresh, not just at completion: the in-progress responses already
	// carry them, and persisting early means a later failure still leaves
	// the triple on the row for diagnosis.
	applyMuseSource(task, upstream)
	switch strings.ToLower(status) {
	case "completed", "succeeded", "success", "done":
		mediaURL, name := firstMediaURL(upstream)
		data, contentType, err := s.settings.Client(ctx).DownloadMedia(ctx, mediaURL)
		if err != nil {
			return task, err
		}
		key, publicURL, err := s.publish(ctx, "video", contentType, data, extFromName(name, ".mp4"))
		if err != nil {
			return task, err
		}
		_ = s.settings.Client(ctx).DeleteMedia(ctx, name)
		now := s.now()
		retention := time.Duration(s.settings.Runtime(ctx).R2RetentionHours) * time.Hour
		expires := now.Add(retention)
		task.Status = MuseTaskCompleted
		task.Progress = 100
		task.R2Key = key
		task.PublicURL = publicURL
		task.Bytes = int64(len(data))
		task.CompletedAt = &now
		task.ExpiresAt = &expires
		task.UpdatedAt = now
	case "failed":
		message, _ := upstream["error"].(string)
		task.Status = MuseTaskFailed
		task.Error = publicMediaMessage(message)
		task.UpdatedAt = s.now()
		s.refundTask(ctx, &APIKey{ID: task.APIKeyID, UserID: task.UserID, GroupID: task.GroupID}, task)
	default:
		if status == "processing" || status == "in_progress" {
			task.Status = MuseTaskInProgress
		}
		task.UpdatedAt = s.now()
	}
	if s.tasks != nil {
		_ = s.tasks.Update(ctx, task)
	}
	return task, nil
}

func (s *MuseMediaService) CleanupExpired(ctx context.Context) error {
	if s == nil || s.tasks == nil {
		return nil
	}
	tasks, err := s.tasks.ListExpired(ctx, s.now(), 100)
	if err != nil {
		return err
	}
	store, _ := s.settings.OpenStore(ctx)
	for _, task := range tasks {
		if store != nil && task.R2Key != "" {
			_ = store.Delete(ctx, task.R2Key)
		}
		task.Status = MuseTaskExpired
		task.PublicURL = ""
		task.UpdatedAt = s.now()
		_ = s.tasks.Update(ctx, task)
	}
	return nil
}

// PublishStudioImage stores user-uploaded bytes (a canon close-up) as a
// studio image and returns its R2 key and public URL. No generation runs,
// so nothing is charged.
func (s *MuseMediaService) PublishStudioImage(ctx context.Context, contentType string, data []byte, ext string) (string, string, error) {
	return s.publish(ctx, "image", contentType, data, ext)
}

func (s *MuseMediaService) publish(ctx context.Context, kind, contentType string, data []byte, ext string) (string, string, error) {
	store, err := s.settings.OpenStore(ctx)
	if err != nil {
		return "", "", err
	}
	key := fmt.Sprintf("muse/%s/%s/%s%s", kind, s.now().UTC().Format("2006/01"), museRandomHex(16), ext)
	publicURL, err := store.Put(ctx, key, contentType, data)
	if err != nil {
		return "", "", err
	}
	return key, publicURL, nil
}

func (s *MuseMediaService) pickAccount(ctx context.Context, apiKey *APIKey) (*Account, func(), error) {
	if apiKey == nil || apiKey.Group == nil {
		return nil, nil, fmt.Errorf("API key group is required")
	}
	var accounts []Account
	var err error
	if s.accounts == nil {
		return nil, nil, fmt.Errorf("no media account is available")
	}
	if apiKey.GroupID != nil {
		accounts, err = s.accounts.ListSchedulableByGroupIDAndPlatform(ctx, *apiKey.GroupID, PlatformMeta)
	} else {
		accounts, err = s.accounts.ListSchedulableByPlatform(ctx, PlatformMeta)
	}
	if err != nil {
		return nil, nil, err
	}
	now := s.now()
	var chosen *Account
	for i := range accounts {
		account := &accounts[i]
		if !isMuseAccount(account) || !account.IsSchedulable() {
			continue
		}
		if s.rateLimits != nil && s.rateLimits.ApplyAccountSchedulingThreshold(ctx, account) {
			continue
		}
		if chosen == nil || account.Priority < chosen.Priority {
			chosen = account
		}
	}
	if chosen == nil {
		return nil, nil, fmt.Errorf("no media account is available")
	}
	release := func() {}
	if s.concurrency != nil {
		slot, err := s.concurrency.AcquireAccountSlot(ctx, chosen.ID, chosen.Concurrency)
		if err != nil {
			return nil, nil, err
		}
		if slot == nil || !slot.Acquired {
			return nil, nil, fmt.Errorf("media account is busy")
		}
		release = slot.ReleaseFunc
	}
	_ = now
	return chosen, release, nil
}

func (s *MuseMediaService) quote(ctx context.Context, apiKey *APIKey, model, kind string) float64 {
	if s == nil || s.billing == nil || s.resolver == nil || apiKey == nil || apiKey.Group == nil {
		return 0
	}
	resolved := s.resolver.Resolve(ctx, PricingInput{Model: model, GroupID: apiKey.GroupID, Group: apiKey.Group})
	if resolved == nil || (resolved.Mode != BillingModeImage && resolved.Mode != BillingModeVideo && resolved.Mode != BillingModePerRequest) {
		fallback := MuseModelImage
		if kind == "video" {
			fallback = MuseModelVideo
		}
		if fallback != model {
			resolved = s.resolver.Resolve(ctx, PricingInput{Model: fallback, GroupID: apiKey.GroupID, Group: apiKey.Group})
		}
	}
	if resolved == nil {
		return 0
	}
	multiplier := apiKey.Group.RateMultiplier
	if kind == "video" {
		multiplier = resolveVideoRateMultiplier(apiKey, multiplier)
	} else {
		multiplier = resolveImageRateMultiplier(apiKey, multiplier)
	}
	cost, err := s.billing.CalculateCostUnified(CostInput{
		Ctx: ctx, Model: model, GroupID: apiKey.GroupID, Group: apiKey.Group,
		RequestCount: 1, RateMultiplier: multiplier, Resolver: s.resolver, Resolved: resolved,
	})
	if err != nil || cost == nil {
		return 0
	}
	return cost.ActualCost
}

func (s *MuseMediaService) charge(ctx context.Context, apiKey *APIKey, account *Account, model, kind string, price float64, requestID string, images, videos int) error {
	if price > 0 && s.users != nil {
		user, err := s.users.GetByID(ctx, apiKey.UserID)
		if err != nil {
			return err
		}
		if user.Balance < price {
			return fmt.Errorf("insufficient balance")
		}
		if err := s.users.DeductBalance(ctx, apiKey.UserID, price); err != nil {
			return err
		}
	}
	accountID := int64(0)
	if account != nil {
		accountID = account.ID
	}
	s.writeUsage(ctx, apiKey, accountID, model, kind, price, requestID, images, videos, "")
	return nil
}

func (s *MuseMediaService) refund(ctx context.Context, apiKey *APIKey, model string, price float64, requestID, kind string) {
	if price <= 0 || s.users == nil || apiKey == nil {
		return
	}
	_, _ = s.users.AdjustBalance(ctx, apiKey.UserID, price)
	s.writeUsage(ctx, apiKey, 0, model, kind, -price, requestID+":refund", 0, 0, "")
}

func (s *MuseMediaService) refundTask(ctx context.Context, apiKey *APIKey, task *MuseMediaTask) {
	if task == nil || !task.Charged || task.Refunded || s.tasks == nil {
		return
	}
	ok, err := s.tasks.MarkRefunded(ctx, task.ID)
	if err != nil || !ok {
		return
	}
	task.Refunded = true
	s.refund(ctx, apiKey, task.Model, task.PriceUSD, task.RequestID, task.Kind)
}

func (s *MuseMediaService) writeUsage(ctx context.Context, apiKey *APIKey, accountID int64, model, kind string, price float64, requestID string, images, videos int, imageSize string) {
	if s == nil || s.usage == nil || apiKey == nil {
		return
	}
	mode := string(BillingModeImage)
	if kind == "video" {
		mode = string(BillingModeVideo)
	}
	log := &UsageLog{
		UserID: apiKey.UserID, APIKeyID: apiKey.ID, AccountID: accountID, RequestID: requestID, Model: model,
		GroupID: apiKey.GroupID, TotalCost: price, ActualCost: price, BillingType: BillingTypeBalance,
		BillingMode: &mode, ImageCount: images, VideoCount: videos, CreatedAt: s.now(),
	}
	// imageSize is required by the usage_logs check constraint whenever an
	// image is billed (image_count > 0 with billing_mode 'image'). Callers
	// that do not know the size leave it empty, preserving prior behavior.
	if imageSize != "" {
		size := imageSize
		log.ImageSize = &size
	}
	_, _ = s.usage.Create(ctx, log)
}

func (s *MuseMediaService) failAccount(ctx context.Context, account *Account, err error) {
	if s == nil || account == nil || err == nil {
		return
	}
	status := 0
	if api, ok := err.(*museAPIError); ok {
		status = api.Status
	}
	syncer := &MuseAccountService{accounts: s.accounts, rateLimits: s.rateLimits}
	syncer.applyFailure(ctx, account, status, err.Error())
}

func museRequestModel(body map[string]any, fallback string) string {
	model, _ := body["model"].(string)
	model = strings.TrimSpace(model)
	if model == "" {
		return fallback
	}
	return model
}

func museVideoDuration(body map[string]any) (int, error) {
	if body == nil {
		return museVideoDurationDefault, nil
	}
	raw, ok := body["duration"]
	if !ok || raw == nil {
		return museVideoDurationDefault, nil
	}
	if text, isString := raw.(string); isString && strings.TrimSpace(text) == "" {
		return museVideoDurationDefault, nil
	}
	seconds, ok := parseMuseDurationSeconds(raw)
	if !ok || seconds < 1 || seconds > museVideoDurationMax {
		return 0, &MuseInvalidRequestError{Message: "duration must be between 1 and 10 seconds for muse-video"}
	}
	return seconds, nil
}

func parseMuseDurationSeconds(raw any) (int, bool) {
	switch typed := raw.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case float32:
		return wholeMuseSeconds(float64(typed))
	case float64:
		return wholeMuseSeconds(typed)
	case json.Number:
		value, err := typed.Float64()
		if err != nil {
			return 0, false
		}
		return wholeMuseSeconds(value)
	case string:
		value, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, false
		}
		return wholeMuseSeconds(value)
	default:
		return 0, false
	}
}

func wholeMuseSeconds(value float64) (int, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < -100000 || value > 100000 || value != math.Trunc(value) {
		return 0, false
	}
	return int(value), true
}

func museReferencePayload(body map[string]any) []any {
	var refs []any
	if images, ok := body["images"].([]any); ok {
		refs = append(refs, images...)
	}
	if image, ok := body["image"]; ok && image != nil {
		refs = append(refs, image)
	}
	out := make([]any, 0, len(refs))
	for _, ref := range refs {
		switch typed := ref.(type) {
		case string:
			if converted := normalizeMuseReference(typed); converted != "" {
				out = append(out, converted)
			}
		default:
			out = append(out, ref)
		}
	}
	return out
}

func normalizeMuseReference(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "data:") {
		return raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	host := parsed.Hostname()
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return ""
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return ""
	}
	return raw
}

// parseMuseSource reads the engine's muse_source triple
// ({conversation, turn, output}) from an upstream video response. Every
// key is optional: a missing or null muse_source yields empty strings.
func parseMuseSource(payload map[string]any) (conversation, turn, output string) {
	if payload == nil {
		return "", "", ""
	}
	source, _ := payload["muse_source"].(map[string]any)
	if source == nil {
		return "", "", ""
	}
	conversation, _ = source["conversation"].(string)
	turn, _ = source["turn"].(string)
	output, _ = source["output"].(string)
	return conversation, turn, output
}

// parseMuseDurationMS reads duration_ms from an upstream video response.
// The engine encodes it as a JSON number; anything else yields 0.
func parseMuseDurationMS(payload map[string]any) int64 {
	if payload == nil {
		return 0
	}
	switch raw := payload["duration_ms"].(type) {
	case float64:
		if raw > 0 && raw == math.Trunc(raw) {
			return int64(raw)
		}
	case float32:
		if raw > 0 && float64(raw) == math.Trunc(float64(raw)) {
			return int64(raw)
		}
	case int:
		if raw > 0 {
			return int64(raw)
		}
	case int64:
		if raw > 0 {
			return raw
		}
	case json.Number:
		if value, err := raw.Int64(); err == nil && value > 0 {
			return value
		}
	}
	return 0
}

// parseAttributionVerdict reads attribution.verdict from an upstream video
// response ("extended" / "not_extended" / "ambiguous"). Empty when the
// response carries no attribution (plain videos, pre-Layer-3 tasks).
func parseAttributionVerdict(payload map[string]any) string {
	if payload == nil {
		return ""
	}
	attribution, _ := payload["attribution"].(map[string]any)
	if attribution == nil {
		return ""
	}
	verdict, _ := attribution["verdict"].(string)
	return strings.TrimSpace(verdict)
}

// applyMuseSource copies the triple, duration, and attribution verdict
// from an upstream video response onto a task. Only non-empty values
// overwrite: a response without a triple must never wipe one captured
// earlier, and a missing duration_ms must never zero a known duration.
func applyMuseSource(task *MuseMediaTask, payload map[string]any) {
	if task == nil || payload == nil {
		return
	}
	if conversation, turn, output := parseMuseSource(payload); conversation != "" || turn != "" || output != "" {
		if conversation != "" {
			task.MuseConversation = conversation
		}
		if turn != "" {
			task.MuseTurn = turn
		}
		if output != "" {
			task.MuseOutput = output
		}
	}
	if duration := parseMuseDurationMS(payload); duration > 0 {
		task.DurationMS = duration
	}
	if verdict := parseAttributionVerdict(payload); verdict != "" {
		task.AttributionVerdict = verdict
	}
}

func firstMediaURL(payload map[string]any) (string, string) {
	if payload == nil {
		return "", ""
	}
	if url, _ := payload["url"].(string); url != "" {
		return url, mediaName(url)
	}
	if data, ok := payload["data"].([]any); ok && len(data) > 0 {
		if item, ok := data[0].(map[string]any); ok {
			if url, _ := item["url"].(string); url != "" {
				return url, mediaName(url)
			}
		}
	}
	if video, ok := payload["video"].(map[string]any); ok {
		if url, _ := video["url"].(string); url != "" {
			return url, mediaName(url)
		}
	}
	return "", ""
}

func mediaName(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	name := parsed.Path
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func extFromName(name, fallback string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return fallback
}

func newMuseID(prefix string) string {
	return prefix + museRandomHex(16)
}

func museRandomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("150405.000000")))
	}
	return hex.EncodeToString(buf)
}
