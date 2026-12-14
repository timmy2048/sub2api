package service

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	StudioKindImage    = "image"
	StudioKindVideo    = "video"
	StudioModeGenerate = "generate"
	StudioModeEdit     = "edit"
	// StudioModeImageToVideo marks a video generated from a first-frame
	// reference image (picked from the user's own generations, or uploaded).
	StudioModeImageToVideo = "image_to_video"
	// StudioModeUpload marks a user-uploaded photo stored as a studio
	// image (a canon close-up). No generation runs for it, so it is never
	// charged; the mode keeps it distinguishable from generated images in
	// history and billing.
	StudioModeUpload = "upload"

	StudioCodeInsufficientBalance = "INSUFFICIENT_BALANCE"
	StudioCodeInvalidDuration     = "INVALID_DURATION"
	StudioCodeInvalidRequest      = "INVALID_REQUEST"
	StudioCodeNotFound            = "NOT_FOUND"

	studioCurrency         = "USD"
	studioMaxVideoDuration = museVideoDurationMax
	studioDefaultPageSize  = 24
	studioMaxPageSize      = 60
	// studioSyncBatch caps how many unfinished videos one background tick
	// refreshes (same cap as the media task poller).
	studioSyncBatch = 20
	// studioImageTimeout bounds one background image generation, including
	// publishing the result. The engine normally answers in 60-115s, but
	// generations queue per pool account upstream, so a burst can take far
	// longer; the engine HTTP client allows image calls 450s
	// (museImageTimeout) and this context leaves room after it to store
	// the finished image instead of refunding an orphan.
	studioImageTimeout = 9 * time.Minute
	// studioImageStaleAfter is how long an image may sit queued/in_progress
	// before it is treated as orphaned (process restarted mid-generation,
	// so no worker will ever finish it) and failed with a refund. It must
	// stay well above studioImageTimeout so a live worker is never swept.
	studioImageStaleAfter = 15 * time.Minute
)

// StudioRequestError is a structured client error for the Creation Center.
type StudioRequestError struct {
	Status  int
	Code    string
	Message string
}

func (e *StudioRequestError) Error() string {
	if e == nil || strings.TrimSpace(e.Message) == "" {
		return "invalid request"
	}
	return e.Message
}

// StudioPublicConfig is the unauthenticated pricing snapshot. It never includes
// engine URLs, credentials, or account identifiers.
type StudioPublicConfig struct {
	Enabled          bool    `json:"enabled"`
	ImagePrice       float64 `json:"image_price"`
	VideoPrice       float64 `json:"video_price"`
	Currency         string  `json:"currency"`
	RetentionHours   int     `json:"retention_hours"`
	MaxVideoDuration int     `json:"max_video_duration"`
}

// StudioCreation is one user-owned image or video from the Creation Center.
type StudioCreation struct {
	ID           string
	UserID       int64
	Kind         string
	Mode         string
	Prompt       string
	Model        string
	AspectRatio  string
	Duration     int
	Status       string
	MediaURL     string
	R2Key        string
	Cost         float64
	ErrorMessage string
	MuseTaskID   string
	RequestID    string
	Charged      bool
	Refunded     bool
	// ReferenceImageURL is the first-frame image for an image_to_video
	// generation (a picked generation's media URL). Uploaded first frames
	// are sent to upstream as data URLs and leave this empty.
	ReferenceImageURL string
	// ReferenceR2Key is reserved for a future stored-upload path; empty
	// until uploaded first frames are persisted.
	ReferenceR2Key string
	ExpiresAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// StudioCreationPublic is the JSON shape returned to the signed-in user.
type StudioCreationPublic struct {
	ID                string     `json:"id"`
	Kind              string     `json:"kind"`
	Mode              string     `json:"mode"`
	Prompt            string     `json:"prompt"`
	Model             string     `json:"model"`
	AspectRatio       string     `json:"aspect_ratio"`
	Duration          int        `json:"duration,omitempty"`
	Status            string     `json:"status"`
	MediaURL          string     `json:"media_url"`
	Cost              float64    `json:"cost"`
	ErrorMessage      string     `json:"error_message"`
	ReferenceImageURL string     `json:"reference_image_url,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	ExpiresAt         *time.Time `json:"expires_at"`
	Expired           bool       `json:"expired"`
}

func (c *StudioCreation) Public(now time.Time) StudioCreationPublic {
	if c == nil {
		return StudioCreationPublic{}
	}
	expired := c.ExpiresAt != nil && !c.ExpiresAt.After(now)
	status := c.Status
	media := c.MediaURL
	if expired && (status == MuseTaskCompleted || status == MuseTaskExpired || status == "") {
		status = MuseTaskExpired
		media = ""
	}
	return StudioCreationPublic{
		ID: c.ID, Kind: c.Kind, Mode: c.Mode, Prompt: c.Prompt, Model: c.Model,
		AspectRatio: c.AspectRatio, Duration: c.Duration, Status: status, MediaURL: media,
		Cost: c.Cost, ErrorMessage: c.ErrorMessage, ReferenceImageURL: c.ReferenceImageURL,
		CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt,
		Expired: expired,
	}
}

// StudioCreationStore persists Creation Center history and character
// profiles. Every method is scoped by user_id: a caller only ever reads
// or writes their own rows.
type StudioCreationStore interface {
	Create(ctx context.Context, item *StudioCreation) error
	Update(ctx context.Context, item *StudioCreation) error
	GetByUser(ctx context.Context, userID int64, id string) (*StudioCreation, error)
	ListByUser(ctx context.Context, userID int64, limit, offset int) ([]*StudioCreation, int64, error)
	// ListPendingVideos returns unfinished studio videos across all users,
	// oldest first, for the background delivery worker.
	ListPendingVideos(ctx context.Context, limit int) ([]*StudioCreation, error)
	// ListPendingImages returns unfinished studio images across all users,
	// oldest first, so orphaned generations can be failed and refunded.
	ListPendingImages(ctx context.Context, limit int) ([]*StudioCreation, error)

	// Character profiles, one row per profile per user.
	ListCharacters(ctx context.Context, userID int64) ([]*StudioCharacter, error)
	// GetCharacter returns nil, nil when the profile does not exist for
	// this user.
	GetCharacter(ctx context.Context, userID int64, id string) (*StudioCharacter, error)
	// UpsertCharacter inserts or replaces the caller's profile.
	UpsertCharacter(ctx context.Context, userID int64, item *StudioCharacter) error
	// DeleteCharacter removes the caller's profile; the bool reports
	// whether a row was actually deleted.
	DeleteCharacter(ctx context.Context, userID int64, id string) (bool, error)

	// Long-form chains (Layer 3). Every method is scoped by user_id.
	CreateChain(ctx context.Context, chain *StudioChain) error
	UpdateChain(ctx context.Context, chain *StudioChain) error
	// GetChainByUser returns nil, nil when the chain does not exist for
	// this user.
	GetChainByUser(ctx context.Context, userID int64, id string) (*StudioChain, error)
	ListChainsByUser(ctx context.Context, userID int64, limit, offset int) ([]*StudioChain, error)
	// ListActiveChains returns chains with a segment still generating,
	// oldest first, for the background chain worker.
	ListActiveChains(ctx context.Context, limit int) ([]*StudioChain, error)
}

type studioEngine interface {
	RetentionHours(ctx context.Context) int
	EngineEnabled(ctx context.Context) bool
	GenerateStudioImage(ctx context.Context, userID int64, body map[string]any, edit bool) (*MuseImageResult, error)
	// PublishStudioImage stores user-uploaded bytes (a canon close-up) as
	// a studio image and returns its R2 key and public URL. No generation
	// runs, so nothing is charged.
	PublishStudioImage(ctx context.Context, contentType string, data []byte, ext string) (key, publicURL string, err error)
	CreateStudioVideo(ctx context.Context, userID int64, body map[string]any, price float64) (*MuseMediaTask, error)
	RefreshStudioVideo(ctx context.Context, userID int64, id string) (*MuseMediaTask, error)
	// ExtendStudioVideo continues a completed studio video by one chain
	// segment; GetStudioVideo reads one studio video by its vid_ id.
	ExtendStudioVideo(ctx context.Context, userID int64, taskID string, directive string, price float64) (*MuseMediaTask, error)
	GetStudioVideo(ctx context.Context, userID int64, id string) (*MuseMediaTask, error)
	RecordStudioUsage(ctx context.Context, userID int64, accountID int64, model, kind string, price float64, requestID string, images, videos int, imageSize string)
}

type studioPricer interface {
	PublicPerRequestPrice(ctx context.Context, model string) float64
}

type studioBalance interface {
	GetByID(ctx context.Context, id int64) (*User, error)
	DeductBalance(ctx context.Context, id int64, amount float64) error
	AdjustBalance(ctx context.Context, id int64, delta float64) (BalanceChange, error)
}

// StudioService is the Creation Center. Users authenticate with their session
// and are billed the live channel price. No API key is required.
type StudioService struct {
	media  studioEngine
	store  StudioCreationStore
	prices studioPricer
	users  studioBalance
	now    func() time.Time

	// refreshGroup dedupes concurrent RefreshVideo calls for the same video.
	// The background worker and the frontend poll now refresh the same rows,
	// and without this both could observe the same completion and record
	// usage twice (or refund the same failure twice).
	refreshGroup singleflight.Group
	startOnce    sync.Once
	syncInterval time.Duration
}

func NewStudioService(media *MuseMediaService, store StudioCreationStore, channels *ChannelService, users UserRepository) *StudioService {
	svc := newStudioService(media, store, channels, users)
	svc.Start()
	return svc
}

func newStudioService(media studioEngine, store StudioCreationStore, prices studioPricer, users studioBalance) *StudioService {
	return &StudioService{media: media, store: store, prices: prices, users: users, now: time.Now, syncInterval: 30 * time.Second}
}

// Start launches the background worker that keeps unfinished studio videos
// moving even when the user has left the page. The frontend poll stops the
// moment the user navigates away, so without this worker a video that
// finished upstream would stay "in_progress" forever — and its failure
// refund would never fire either.
func (s *StudioService) Start() {
	if s == nil || s.store == nil {
		return
	}
	s.startOnce.Do(func() {
		go s.syncLoop()
	})
}

func (s *StudioService) syncLoop() {
	interval := s.syncInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		s.syncPendingVideos(context.Background())
		s.syncPendingImages(context.Background())
		s.syncPendingChains(context.Background())
	}
}

// syncPendingVideos refreshes every unfinished studio video once, reusing
// RefreshVideo (refund on failure, usage on first completion).
func (s *StudioService) syncPendingVideos(ctx context.Context) {
	if s == nil || s.store == nil {
		return
	}
	items, err := s.store.ListPendingVideos(ctx, studioSyncBatch)
	if err != nil || len(items) == 0 {
		return
	}
	for _, item := range items {
		if item == nil || item.Kind != StudioKindVideo {
			continue
		}
		refreshCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		_, _ = s.RefreshVideo(refreshCtx, item.UserID, item.ID)
		cancel()
	}
}

func (s *StudioService) PublicConfig(ctx context.Context) (StudioPublicConfig, error) {
	cfg := StudioPublicConfig{
		Currency:         studioCurrency,
		RetentionHours:   12,
		MaxVideoDuration: studioMaxVideoDuration,
	}
	if s != nil && s.media != nil {
		cfg.Enabled = s.media.EngineEnabled(ctx)
		if hours := s.media.RetentionHours(ctx); hours > 0 {
			cfg.RetentionHours = hours
		}
	}
	if s != nil && s.prices != nil {
		cfg.ImagePrice = s.prices.PublicPerRequestPrice(ctx, MuseModelImage)
		cfg.VideoPrice = s.prices.PublicPerRequestPrice(ctx, MuseModelVideo)
	}
	return cfg, nil
}

// GenerateImage charges and records the creation as in_progress, then
// returns immediately; the engine call runs in a background worker on its
// own context, exactly like video generation. The engine takes 60-115s,
// and when this ran synchronously on the request context, switching menus
// or closing the page cancelled the request mid-generation: the charge
// stayed, no creation row landed, and the refund was lost with the
// cancelled context. Now the row exists before the engine is called, the
// frontend polls it (and resumes polling on return), and a failure always
// lands as a failed row with the charge refunded.
func (s *StudioService) GenerateImage(ctx context.Context, userID int64, body map[string]any) (*StudioCreation, error) {
	prompt := studioPrompt(body)
	if prompt == "" {
		return nil, studioInvalid("prompt is required")
	}
	ratio, size, err := studioAspect(body, false)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	edit := studioApplyReference(body)
	body["model"] = MuseModelImage
	body["prompt"] = prompt
	body["aspect_ratio"] = ratio
	if size != "" {
		body["size"] = size
	}
	price := s.price(ctx, MuseModelImage)
	requestID := newMuseID("req_")
	// Charge and persist on a detached context: a client disconnect between
	// the two must not leave a charge with no creation row (or vice versa).
	chargeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := s.charge(chargeCtx, userID, price); err != nil {
		return nil, err
	}
	item := s.newCreation(userID, StudioKindImage, studioMode(edit), prompt, MuseModelImage, ratio, 0, price, requestID)
	item.Status = MuseTaskInProgress
	if err := s.persist(chargeCtx, item); err != nil {
		s.refund(chargeCtx, userID, price)
		return nil, err
	}
	// The worker owns item from here; the caller gets a snapshot so the
	// handler never reads fields the worker is mutating. The body is
	// copied for the same reason.
	workerBody := make(map[string]any, len(body))
	for k, v := range body {
		workerBody[k] = v
	}
	snapshot := *item
	go s.runImageGeneration(item, workerBody, edit, size)
	return &snapshot, nil
}

// runImageGeneration is the background half of GenerateImage. It runs on a
// fresh background context, never the HTTP request context, so the user
// navigating away cannot cancel the generation or its bookkeeping.
func (s *StudioService) runImageGeneration(item *StudioCreation, body map[string]any, edit bool, size string) {
	ctx, cancel := context.WithTimeout(context.Background(), studioImageTimeout)
	defer cancel()
	result, err := s.media.GenerateStudioImage(ctx, item.UserID, body, edit)
	if err != nil {
		s.failImage(ctx, item, publicMediaMessage(err.Error()))
		return
	}
	// If the row already reached a terminal state (the stale sweeper
	// refunded it while the engine was still working), do not resurrect
	// it or record usage for a refunded generation.
	if current, err := s.store.GetByUser(ctx, item.UserID, item.ID); err == nil && current != nil && studioTerminal(current.Status) {
		return
	}
	item.Status = MuseTaskCompleted
	item.MediaURL = result.URL
	item.R2Key = result.R2Key
	expires := s.now().Add(time.Duration(s.retention(ctx)) * time.Hour)
	item.ExpiresAt = &expires
	item.UpdatedAt = s.now()
	if err := s.store.Update(ctx, item); err != nil {
		// One retry on a fresh context: the image exists and the charge
		// stands, so landing the row matters more than the first error.
		retryCtx, retryCancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = s.store.Update(retryCtx, item)
		retryCancel()
		if err != nil {
			return
		}
	}
	s.recordUsage(ctx, item.UserID, result.AccountID, MuseModelImage, StudioKindImage, item.Cost, item.RequestID, 1, 0, studioImageBillingSize(size))
}

// failImage lands a failed image generation: refund first (on a detached
// context, so a cancelled caller cannot lose it), then persist the failed
// row with Refunded set. A row that already reached a terminal state is
// left alone, so the worker and the stale sweeper can never refund twice.
func (s *StudioService) failImage(ctx context.Context, item *StudioCreation, message string) {
	if current, err := s.store.GetByUser(ctx, item.UserID, item.ID); err == nil && current != nil && studioTerminal(current.Status) {
		return
	}
	if item.Charged && !item.Refunded {
		s.refund(ctx, item.UserID, item.Cost)
		item.Refunded = true
	}
	item.Status = MuseTaskFailed
	item.ErrorMessage = message
	item.UpdatedAt = s.now()
	if err := s.store.Update(ctx, item); err != nil {
		retryCtx, retryCancel := context.WithTimeout(context.Background(), 30*time.Second)
		_ = s.store.Update(retryCtx, item)
		retryCancel()
	}
}

// GetImage returns one of the caller's studio images for frontend polling,
// the image counterpart of RefreshVideo. There is no engine task to
// refresh — the background worker writes the result to the row — so this
// is a plain read, except that an image stuck in_progress past the stale
// window (its worker died with a process restart) is failed and refunded
// on the spot instead of polling forever.
func (s *StudioService) GetImage(ctx context.Context, userID int64, id string) (*StudioCreation, error) {
	item, err := s.store.GetByUser(ctx, userID, id)
	if err != nil || item == nil || item.UserID != userID || item.Kind != StudioKindImage {
		return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "image not found"}
	}
	if !studioTerminal(item.Status) && s.now().Sub(item.CreatedAt) > studioImageStaleAfter {
		s.failImage(ctx, item, publicMediaMessage(""))
	}
	return item, nil
}

// syncPendingImages fails and refunds orphaned image generations: rows
// still in_progress long past the worker timeout mean the process
// restarted mid-generation and no worker will ever finish them. Fresh
// rows are left to their worker.
func (s *StudioService) syncPendingImages(ctx context.Context) {
	if s == nil || s.store == nil {
		return
	}
	items, err := s.store.ListPendingImages(ctx, studioSyncBatch)
	if err != nil || len(items) == 0 {
		return
	}
	for _, item := range items {
		if item == nil || item.Kind != StudioKindImage || studioTerminal(item.Status) {
			continue
		}
		if s.now().Sub(item.CreatedAt) <= studioImageStaleAfter {
			continue
		}
		failCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		s.failImage(failCtx, item, publicMediaMessage(""))
		cancel()
	}
}

// studioMaxReferenceImageBytes caps a canon upload at the same 40 MiB the
// engine allows per reference file.
const studioMaxReferenceImageBytes = 40 << 20

// UploadReferenceImage stores a user-uploaded photo as a studio image so
// it can be a canon close-up without generating one first. The bytes go
// to R2 exactly like a generated image and are recorded as a creation, so
// the canon picker and the engine reference path see it as any other
// image. No generation runs, so nothing is charged and no usage is
// recorded.
func (s *StudioService) UploadReferenceImage(ctx context.Context, userID int64, filename, contentType string, data []byte) (*StudioCreation, error) {
	if len(data) == 0 {
		return nil, studioInvalid("image is required")
	}
	if len(data) > studioMaxReferenceImageBytes {
		return nil, studioInvalid("image is too large")
	}
	ext, resolvedType, ok := studioReferenceImageType(filename, contentType, data)
	if !ok {
		return nil, studioInvalid("unsupported image type")
	}
	key, publicURL, err := s.media.PublishStudioImage(ctx, resolvedType, data, ext)
	if err != nil {
		return nil, err
	}
	item := s.newCreation(userID, StudioKindImage, StudioModeUpload, "", MuseModelImage, "", 0, 0, "")
	item.Status = MuseTaskCompleted
	item.MediaURL = publicURL
	item.R2Key = key
	expires := s.now().Add(time.Duration(s.retention(ctx)) * time.Hour)
	item.ExpiresAt = &expires
	if err := s.persist(ctx, item); err != nil {
		return nil, err
	}
	return item, nil
}

// studioReferenceImageType resolves an upload to a stored extension and
// content type. The filename extension wins; otherwise the declared
// content type, then sniffing the bytes. Only the still-image types the
// engine accepts are allowed.
func studioReferenceImageType(filename, contentType string, data []byte) (ext, resolved string, ok bool) {
	byExt := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif"}
	if ext := strings.ToLower(filepath.Ext(filename)); ext != "" {
		if resolved, ok := byExt[ext]; ok {
			return ext, resolved, true
		}
	}
	byType := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif"}
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if ext, ok := byType[ct]; ok {
		return ext, ct, true
	}
	sniffed := http.DetectContentType(data)
	if ext, ok := byType[sniffed]; ok {
		return ext, sniffed, true
	}
	return "", "", false
}

func (s *StudioService) CreateVideo(ctx context.Context, userID int64, body map[string]any) (*StudioCreation, error) {
	prompt := studioPrompt(body)
	if prompt == "" {
		return nil, studioInvalid("prompt is required")
	}
	seconds, err := museVideoDuration(body)
	if err != nil {
		return nil, &StudioRequestError{Status: http.StatusBadRequest, Code: StudioCodeInvalidDuration, Message: err.Error()}
	}
	ratio, size, err := studioAspect(body, true)
	if err != nil {
		return nil, err
	}
	body["model"] = MuseModelVideo
	body["prompt"] = prompt
	body["aspect_ratio"] = ratio
	body["duration"] = seconds
	if size != "" {
		body["size"] = size
	}
	// A reference image turns this into an image-to-video generation: the
	// same helper GenerateImage uses maps reference_image_url to body["image"],
	// and createVideo forwards it to upstream as images. Plain video requests
	// carry no reference and are untouched.
	hasReference := studioApplyReference(body)
	mode := StudioModeGenerate
	referenceURL := ""
	if hasReference {
		mode = StudioModeImageToVideo
		if ref, _ := body["image"].(string); strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
			referenceURL = ref
		}
	}
	price := s.price(ctx, MuseModelVideo)
	requestID := newMuseID("req_")
	body["studio_request_id"] = requestID
	if err := s.charge(ctx, userID, price); err != nil {
		return nil, err
	}
	task, err := s.media.CreateStudioVideo(ctx, userID, body, price)
	if err != nil {
		s.refund(ctx, userID, price)
		var invalid *MuseInvalidRequestError
		if errors.As(err, &invalid) {
			return nil, &StudioRequestError{Status: http.StatusBadRequest, Code: StudioCodeInvalidDuration, Message: invalid.Error()}
		}
		failed := s.newCreation(userID, StudioKindVideo, mode, prompt, MuseModelVideo, ratio, seconds, price, requestID)
		failed.ReferenceImageURL = referenceURL
		failed.Status = MuseTaskFailed
		failed.ErrorMessage = publicMediaMessage(err.Error())
		failed.Refunded = price > 0
		_ = s.persist(ctx, failed)
		return failed, nil
	}
	if task.RequestID != "" {
		requestID = task.RequestID
	}
	item := s.newCreation(userID, StudioKindVideo, mode, prompt, MuseModelVideo, ratio, seconds, price, requestID)
	item.ReferenceImageURL = referenceURL
	item.ID = task.ID
	item.MuseTaskID = task.ID
	item.Status = task.Status
	if task.Status == "" {
		item.Status = MuseTaskQueued
	}
	if err := s.persist(ctx, item); err != nil {
		s.refund(ctx, userID, price)
		return nil, err
	}
	return item, nil
}

func (s *StudioService) RefreshVideo(ctx context.Context, userID int64, id string) (*StudioCreation, error) {
	// Concurrent refreshes of the same video (background worker vs frontend
	// poll) share one execution: only the first records usage or refunds.
	v, err, _ := s.refreshGroup.Do(id, func() (any, error) {
		return s.refreshVideo(ctx, userID, id)
	})
	if err != nil {
		return nil, err
	}
	item, _ := v.(*StudioCreation)
	if item == nil {
		return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "video not found"}
	}
	return item, nil
}

func (s *StudioService) refreshVideo(ctx context.Context, userID int64, id string) (*StudioCreation, error) {
	item, err := s.store.GetByUser(ctx, userID, id)
	if err != nil || item == nil || item.UserID != userID || item.Kind != StudioKindVideo {
		return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "video not found"}
	}
	if studioTerminal(item.Status) {
		return item, nil
	}
	task, err := s.media.RefreshStudioVideo(ctx, userID, id)
	if err != nil || task == nil {
		return item, nil
	}
	item.Status = task.Status
	item.MediaURL = task.PublicURL
	item.R2Key = task.R2Key
	if task.Error != "" {
		item.ErrorMessage = task.Error
	}
	if task.ExpiresAt != nil {
		item.ExpiresAt = task.ExpiresAt
	}
	if task.Status == MuseTaskFailed && item.Charged && !item.Refunded {
		s.refund(ctx, userID, item.Cost)
		item.Refunded = true
	}
	if task.Status == MuseTaskCompleted && item.ExpiresAt == nil {
		expires := s.now().Add(time.Duration(s.retention(ctx)) * time.Hour)
		item.ExpiresAt = &expires
	}
	item.UpdatedAt = s.now()
	if err := s.store.Update(ctx, item); err != nil {
		// The completed status did not persist, so do not record usage yet;
		// the next refresh will observe completion again and record it then.
		return item, nil
	}
	// First completion (earlier refreshes return early once the item is
	// terminal): record the charged generation in the main usage pipeline.
	if task.Status == MuseTaskCompleted && item.Charged && !item.Refunded && item.Cost > 0 {
		s.recordUsage(ctx, userID, task.AccountID, item.Model, StudioKindVideo, item.Cost, item.RequestID, 0, 1, "")
	}
	return item, nil
}

func (s *StudioService) List(ctx context.Context, userID int64, page, pageSize int) ([]*StudioCreation, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = studioDefaultPageSize
	}
	if pageSize > studioMaxPageSize {
		pageSize = studioMaxPageSize
	}
	offset := (page - 1) * pageSize
	items, total, err := s.store.ListByUser(ctx, userID, pageSize, offset)
	if err != nil || len(items) == 0 {
		return items, total, err
	}
	// Refresh-on-read: a user coming back after switching menus sees the
	// true state immediately instead of a stale "in_progress" row. Best
	// effort — a refresh failure keeps the stored row for the next read
	// (and the background worker retries it anyway).
	for i, item := range items {
		if item == nil || item.Kind != StudioKindVideo || studioTerminal(item.Status) {
			continue
		}
		if fresh, err := s.RefreshVideo(ctx, userID, item.ID); err == nil && fresh != nil {
			items[i] = fresh
		}
	}
	return items, total, nil
}

func (s *StudioService) price(ctx context.Context, model string) float64 {
	if s == nil || s.prices == nil {
		return 0
	}
	amount := s.prices.PublicPerRequestPrice(ctx, model)
	if amount < 0 {
		return 0
	}
	return amount
}

func (s *StudioService) charge(ctx context.Context, userID int64, price float64) error {
	if price <= 0 || s == nil || s.users == nil {
		return nil
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil || user.Balance < price {
		return &StudioRequestError{Status: http.StatusPaymentRequired, Code: StudioCodeInsufficientBalance, Message: "Insufficient balance"}
	}
	if err := s.users.DeductBalance(ctx, userID, price); err != nil {
		return &StudioRequestError{Status: http.StatusPaymentRequired, Code: StudioCodeInsufficientBalance, Message: "Insufficient balance"}
	}
	return nil
}

// refund returns a charge on a detached context: refunds fire from
// failure paths that may already carry a cancelled request context (the
// user closed the page), and a refund lost to cancellation is money taken
// for a generation that never landed.
func (s *StudioService) refund(ctx context.Context, userID int64, price float64) {
	if price <= 0 || s == nil || s.users == nil {
		return
	}
	refundCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	_, _ = s.users.AdjustBalance(refundCtx, userID, price)
}

// recordUsage records one successfully completed, charged studio generation
// in the main usage pipeline. It is only called at completion; failed and
// refunded generations never reach it, so they leave no usage_logs row.
func (s *StudioService) recordUsage(ctx context.Context, userID, accountID int64, model, kind string, price float64, requestID string, images, videos int, imageSize string) {
	if s == nil || s.media == nil || price <= 0 {
		return
	}
	s.media.RecordStudioUsage(ctx, userID, accountID, model, kind, price, requestID, images, videos, imageSize)
}

// studioImageBillingSize maps a studio pixel size (e.g. "1024x1024") to the
// usage_logs image_size bucket. usage_logs requires a bucket whenever an
// image is billed; the studio price is flat per request, so the bucket only
// identifies the output resolution.
func studioImageBillingSize(size string) string {
	if tier, ok := ClassifyImageBillingTier(size); ok {
		return tier
	}
	return ImageBillingSize1K
}

func (s *StudioService) retention(ctx context.Context) int {
	if s != nil && s.media != nil {
		if hours := s.media.RetentionHours(ctx); hours > 0 {
			return hours
		}
	}
	return 12
}

func (s *StudioService) newCreation(userID int64, kind, mode, prompt, model, ratio string, duration int, price float64, requestID string) *StudioCreation {
	now := s.now()
	prefix := "img_"
	if kind == StudioKindVideo {
		prefix = "vid_"
	}
	if requestID == "" {
		requestID = newMuseID("req_")
	}
	return &StudioCreation{
		ID: newMuseID(prefix), UserID: userID, Kind: kind, Mode: mode, Prompt: prompt, Model: model,
		AspectRatio: ratio, Duration: duration, Status: MuseTaskQueued, Cost: price, RequestID: requestID,
		Charged: price > 0, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *StudioService) persist(ctx context.Context, item *StudioCreation) error {
	if s == nil || s.store == nil || item == nil {
		return nil
	}
	return s.store.Create(ctx, item)
}

func studioPrompt(body map[string]any) string {
	if body == nil {
		return ""
	}
	prompt, _ := body["prompt"].(string)
	return strings.TrimSpace(prompt)
}

func studioMode(edit bool) string {
	if edit {
		return StudioModeEdit
	}
	return StudioModeGenerate
}

func studioApplyReference(body map[string]any) bool {
	if body == nil {
		return false
	}
	if ref, _ := body["reference_image_url"].(string); strings.TrimSpace(ref) != "" {
		body["image"] = strings.TrimSpace(ref)
	}
	return len(museReferencePayload(body)) > 0
}

func studioAspect(body map[string]any, video bool) (string, string, error) {
	ratio, _ := body["aspect_ratio"].(string)
	ratio = strings.TrimSpace(ratio)
	size, _ := body["size"].(string)
	size = strings.TrimSpace(size)
	if ratio == "" && size != "" {
		return "", size, nil
	}
	allowed := map[string]string{
		"1:1":  "1024x1024",
		"16:9": "1792x1024",
		"9:16": "1024x1792",
		"4:3":  "1024x768",
		"3:4":  "768x1024",
	}
	if video {
		allowed = map[string]string{"16:9": "1792x1024", "9:16": "1024x1792", "1:1": "1024x1024"}
	}
	if ratio == "" {
		if video {
			ratio = "16:9"
		} else {
			ratio = "1:1"
		}
	}
	mapped, ok := allowed[ratio]
	if !ok {
		return "", "", studioInvalid("aspect ratio is not supported")
	}
	if size == "" {
		size = mapped
	}
	return ratio, size, nil
}

// PublicStudioMessage strips engine and deployment names from a failure.
func PublicStudioMessage(err error) string {
	if err == nil {
		return publicMediaMessage("")
	}
	return publicMediaMessage(err.Error())
}

func studioInvalid(message string) *StudioRequestError {
	return &StudioRequestError{Status: http.StatusBadRequest, Code: StudioCodeInvalidRequest, Message: message}
}

func studioTerminal(status string) bool {
	switch status {
	case MuseTaskCompleted, MuseTaskFailed, MuseTaskExpired:
		return true
	default:
		return false
	}
}
