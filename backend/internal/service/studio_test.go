package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// studioBalanceFake is mutex-guarded: image generation now finishes on a
// background goroutine, so charges and refunds race with test assertions.
type studioBalanceFake struct {
	mu      sync.Mutex
	balance float64
	deducts int
	refunds int
}

func (f *studioBalanceFake) GetByID(context.Context, int64) (*User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &User{Balance: f.balance}, nil
}

func (f *studioBalanceFake) DeductBalance(_ context.Context, _ int64, amount float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.balance < amount {
		return errors.New("insufficient balance")
	}
	f.balance -= amount
	f.deducts++
	return nil
}

func (f *studioBalanceFake) AdjustBalance(ctx context.Context, _ int64, delta float64) (BalanceChange, error) {
	// Like the real repository, a cancelled context fails the write; the
	// refund path must therefore never pass a cancelled context through.
	if err := ctx.Err(); err != nil {
		return BalanceChange{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	old := f.balance
	f.balance += delta
	f.refunds++
	return BalanceChange{Old: old, New: f.balance}, nil
}

func (f *studioBalanceFake) snapshot() (balance float64, deducts, refunds int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.balance, f.deducts, f.refunds
}

type studioPriceFake struct {
	image float64
	video float64
}

func (f studioPriceFake) PublicPerRequestPrice(_ context.Context, model string) float64 {
	if model == MuseModelVideo {
		return f.video
	}
	return f.image
}

type studioUsageCall struct {
	userID    int64
	accountID int64
	model     string
	kind      string
	price     float64
	requestID string
	images    int
	videos    int
	imageSize string
}

type studioMediaFake struct {
	mu       sync.Mutex
	imageErr error
	// imageGate, when set, blocks GenerateStudioImage until closed, so a
	// test can observe the in_progress row before the engine answers.
	// imageCtxErr records the worker context state after the gate opens.
	imageGate    chan struct{}
	imageCtxErr  error
	videoErr     error
	image        *MuseImageResult
	task         *MuseMediaTask
	refresh      *MuseMediaTask
	refreshErr   error
	refreshEnter func()
	bodies       []map[string]any
	edits        []bool
	usage        []studioUsageCall
	enabled      bool
	hours        int
	// Chain extends (Layer 3).
	extendErr   error
	extend      *MuseMediaTask
	extendCalls []studioExtendCall
	// Source video for from-video chains (Layer 3 merge): returned by
	// GetStudioVideo when set, so tests can give the source a triple.
	sourceVideo    *MuseMediaTask
	sourceVideoErr error
	// Reference uploads (canon close-up).
	publishKey   string
	publishURL   string
	publishErr   error
	publishCalls []studioPublishCall
}

type studioExtendCall struct {
	taskID    string
	directive string
}

func (f *studioMediaFake) RetentionHours(context.Context) int {
	if f.hours <= 0 {
		return 12
	}
	return f.hours
}

func (f *studioMediaFake) EngineEnabled(context.Context) bool { return f.enabled }

func (f *studioMediaFake) GenerateStudioImage(ctx context.Context, _ int64, body map[string]any, edit bool) (*MuseImageResult, error) {
	f.mu.Lock()
	f.bodies = append(f.bodies, body)
	f.edits = append(f.edits, edit)
	gate := f.imageGate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	f.imageCtxErr = ctx.Err()
	imageErr, image := f.imageErr, f.image
	f.mu.Unlock()
	if imageErr != nil {
		return nil, imageErr
	}
	if image == nil {
		return &MuseImageResult{URL: "https://cdn.example/image.png", R2Key: "muse/image/key.png"}, nil
	}
	return image, nil
}

func (f *studioMediaFake) usageSnapshot() []studioUsageCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]studioUsageCall(nil), f.usage...)
}

func (f *studioMediaFake) bodiesSnapshot() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.bodies...)
}

func (f *studioMediaFake) CreateStudioVideo(_ context.Context, _ int64, body map[string]any, price float64) (*MuseMediaTask, error) {
	f.bodies = append(f.bodies, body)
	if f.videoErr != nil {
		return nil, f.videoErr
	}
	if f.task != nil {
		return f.task, nil
	}
	requestID, _ := body["studio_request_id"].(string)
	return &MuseMediaTask{ID: "vid_test", Status: MuseTaskQueued, RequestID: requestID, PriceUSD: price}, nil
}

func (f *studioMediaFake) RefreshStudioVideo(context.Context, int64, string) (*MuseMediaTask, error) {
	if f.refreshEnter != nil {
		f.refreshEnter()
	}
	return f.refresh, f.refreshErr
}

func (f *studioMediaFake) ExtendStudioVideo(_ context.Context, _ int64, taskID string, directive string, price float64) (*MuseMediaTask, error) {
	f.extendCalls = append(f.extendCalls, studioExtendCall{taskID: taskID, directive: directive})
	if f.extendErr != nil {
		return nil, f.extendErr
	}
	if f.extend != nil {
		return f.extend, nil
	}
	return &MuseMediaTask{ID: newMuseID("vid_"), Status: MuseTaskQueued, RequestID: newMuseID("req_"), PriceUSD: price}, nil
}

func (f *studioMediaFake) GetStudioVideo(_ context.Context, _ int64, id string) (*MuseMediaTask, error) {
	if f.sourceVideoErr != nil {
		return nil, f.sourceVideoErr
	}
	if f.sourceVideo != nil {
		return f.sourceVideo, nil
	}
	return &MuseMediaTask{ID: id, Status: MuseTaskQueued}, nil
}

func (f *studioMediaFake) RecordStudioUsage(_ context.Context, userID int64, accountID int64, model, kind string, price float64, requestID string, images, videos int, imageSize string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.usage = append(f.usage, studioUsageCall{
		userID: userID, accountID: accountID, model: model, kind: kind,
		price: price, requestID: requestID, images: images, videos: videos, imageSize: imageSize,
	})
}

type studioPublishCall struct {
	contentType string
	ext         string
	bytes       int
}

// PublishStudioImage (reference uploads): records the call and returns the
// fake's key/URL so UploadReferenceImage can be tested without R2.
func (f *studioMediaFake) PublishStudioImage(_ context.Context, contentType string, data []byte, ext string) (string, string, error) {
	f.publishCalls = append(f.publishCalls, studioPublishCall{contentType: contentType, ext: ext, bytes: len(data)})
	if f.publishErr != nil {
		return "", "", f.publishErr
	}
	key := f.publishKey
	if key == "" {
		key = "muse/image/upload.png"
	}
	url := f.publishURL
	if url == "" {
		url = "https://cdn.example/upload.png"
	}
	return key, url, nil
}

// studioStoreFake mimics the real repository: rows are stored and
// returned as copies, so a background worker mutating its own item never
// races with a reader holding an earlier snapshot.
type studioStoreFake struct {
	mu         sync.Mutex
	items      []*StudioCreation
	characters []studioCharacterEntry
	chains     []*StudioChain
}

func copyStudioCreation(item *StudioCreation) *StudioCreation {
	if item == nil {
		return nil
	}
	copied := *item
	return &copied
}

// studioCharacterEntry pairs a profile with its owning user: the real
// store scopes every query by user_id, so the fake must too.
type studioCharacterEntry struct {
	item   *StudioCharacter
	userID int64
}

func (s *studioStoreFake) ListCharacters(_ context.Context, userID int64) ([]*StudioCharacter, error) {
	owned := []*StudioCharacter{}
	for _, entry := range s.characters {
		if entry.userID == userID && entry.item != nil {
			owned = append(owned, entry.item)
		}
	}
	return owned, nil
}

func (s *studioStoreFake) GetCharacter(_ context.Context, userID int64, id string) (*StudioCharacter, error) {
	for _, entry := range s.characters {
		if entry.userID == userID && entry.item != nil && entry.item.ID == id {
			return entry.item, nil
		}
	}
	return nil, nil
}

func (s *studioStoreFake) UpsertCharacter(_ context.Context, userID int64, item *StudioCharacter) error {
	for i, entry := range s.characters {
		if entry.userID == userID && entry.item != nil && entry.item.ID == item.ID {
			s.characters[i].item = item
			return nil
		}
	}
	s.characters = append(s.characters, studioCharacterEntry{item: item, userID: userID})
	return nil
}

func (s *studioStoreFake) DeleteCharacter(_ context.Context, userID int64, id string) (bool, error) {
	for i, entry := range s.characters {
		if entry.userID == userID && entry.item != nil && entry.item.ID == id {
			s.characters = append(s.characters[:i], s.characters[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (s *studioStoreFake) Create(_ context.Context, item *StudioCreation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, copyStudioCreation(item))
	return nil
}

func (s *studioStoreFake) Update(_ context.Context, item *StudioCreation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, existing := range s.items {
		if existing.ID == item.ID {
			s.items[i] = copyStudioCreation(item)
			return nil
		}
	}
	s.items = append(s.items, copyStudioCreation(item))
	return nil
}

func (s *studioStoreFake) GetByUser(_ context.Context, userID int64, id string) (*StudioCreation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.items {
		if item.UserID == userID && item.ID == id {
			return copyStudioCreation(item), nil
		}
	}
	return nil, nil
}

func (s *studioStoreFake) stored(id string) *StudioCreation {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.items {
		if item.ID == id {
			return copyStudioCreation(item)
		}
	}
	return nil
}

func (s *studioStoreFake) ListByUser(_ context.Context, userID int64, limit, offset int) ([]*StudioCreation, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var owned []*StudioCreation
	for _, item := range s.items {
		if item.UserID == userID {
			owned = append(owned, copyStudioCreation(item))
		}
	}
	for i := 0; i < len(owned); i++ {
		for j := i + 1; j < len(owned); j++ {
			if owned[j].CreatedAt.After(owned[i].CreatedAt) {
				owned[i], owned[j] = owned[j], owned[i]
			}
		}
	}
	if offset > len(owned) {
		offset = len(owned)
	}
	end := offset + limit
	if end > len(owned) {
		end = len(owned)
	}
	return owned[offset:end], int64(len(owned)), nil
}

func (s *studioStoreFake) ListPendingVideos(_ context.Context, limit int) ([]*StudioCreation, error) {
	return s.listPending(StudioKindVideo, limit), nil
}

func (s *studioStoreFake) ListPendingImages(_ context.Context, limit int) ([]*StudioCreation, error) {
	return s.listPending(StudioKindImage, limit), nil
}

func (s *studioStoreFake) listPending(kind string, limit int) []*StudioCreation {
	s.mu.Lock()
	defer s.mu.Unlock()
	var pending []*StudioCreation
	for _, item := range s.items {
		if item.Kind == kind && !studioTerminal(item.Status) {
			pending = append(pending, copyStudioCreation(item))
		}
	}
	if limit > 0 && len(pending) > limit {
		pending = pending[:limit]
	}
	return pending
}

// Long-form chains (Layer 3): in-memory rows scoped by user_id, like the
// real store. UpdateChain replaces the row in place by id.

func (s *studioStoreFake) CreateChain(_ context.Context, chain *StudioChain) error {
	s.chains = append(s.chains, chain)
	return nil
}

func (s *studioStoreFake) UpdateChain(_ context.Context, chain *StudioChain) error {
	for i, item := range s.chains {
		if item != nil && item.ID == chain.ID {
			s.chains[i] = chain
			return nil
		}
	}
	s.chains = append(s.chains, chain)
	return nil
}

func (s *studioStoreFake) GetChainByUser(_ context.Context, userID int64, id string) (*StudioChain, error) {
	for _, item := range s.chains {
		if item != nil && item.UserID == userID && item.ID == id {
			return item, nil
		}
	}
	return nil, nil
}

func (s *studioStoreFake) ListChainsByUser(_ context.Context, userID int64, limit, offset int) ([]*StudioChain, error) {
	var owned []*StudioChain
	for _, item := range s.chains {
		if item != nil && item.UserID == userID {
			owned = append(owned, item)
		}
	}
	for i := 0; i < len(owned); i++ {
		for j := i + 1; j < len(owned); j++ {
			if owned[j].CreatedAt.After(owned[i].CreatedAt) {
				owned[i], owned[j] = owned[j], owned[i]
			}
		}
	}
	if offset > len(owned) {
		offset = len(owned)
	}
	end := offset + limit
	if end > len(owned) {
		end = len(owned)
	}
	return owned[offset:end], nil
}

func (s *studioStoreFake) ListActiveChains(_ context.Context, limit int) ([]*StudioChain, error) {
	var active []*StudioChain
	for _, item := range s.chains {
		if item != nil && item.Status == StudioChainStatusActive {
			active = append(active, item)
		}
	}
	if limit > 0 && len(active) > limit {
		active = active[:limit]
	}
	return active, nil
}

func TestStudioPublicConfigReadsChannelPrices(t *testing.T) {
	image := 0.008
	video := 0.15
	other := 0.9
	channels := &ChannelService{}
	cache := newEmptyChannelCache()
	cache.loadedAt = time.Now()
	cache.pricingByGroupModel[channelModelKey{groupID: 1, platform: PlatformMeta, model: "muse-image"}] = &ChannelModelPricing{
		Platform: PlatformMeta, BillingMode: BillingModeImage, PerRequestPrice: &image,
	}
	cache.pricingByGroupModel[channelModelKey{groupID: 9, platform: "openai", model: "muse-image"}] = &ChannelModelPricing{
		Platform: "openai", BillingMode: BillingModeImage, PerRequestPrice: &other,
	}
	cache.pricingByGroupModel[channelModelKey{groupID: 1, platform: PlatformMeta, model: "muse-video"}] = &ChannelModelPricing{
		Platform: PlatformMeta, BillingMode: BillingModeVideo, PerRequestPrice: &video,
	}
	channels.cache.Store(cache)

	media := &studioMediaFake{enabled: true, hours: 12}
	svc := newStudioService(media, &studioStoreFake{}, channels, &studioBalanceFake{balance: 5})
	cfg, err := svc.PublicConfig(context.Background())
	require.NoError(t, err)
	require.True(t, cfg.Enabled)
	require.InDelta(t, 0.008, cfg.ImagePrice, 1e-9)
	require.InDelta(t, 0.15, cfg.VideoPrice, 1e-9)
	require.Equal(t, "USD", cfg.Currency)
	require.Equal(t, 12, cfg.RetentionHours)
	require.Equal(t, 10, cfg.MaxVideoDuration)
}

func TestStudioUploadReferenceImageStoresCreationWithoutCharge(t *testing.T) {
	users := &studioBalanceFake{balance: 5}
	media := &studioMediaFake{enabled: true, hours: 12}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{image: 0.008, video: 0.15}, users)
	item, err := svc.UploadReferenceImage(context.Background(), 7, "canon.png", "image/png", []byte{0x89, 0x50, 0x4e, 0x47})
	require.NoError(t, err)
	require.Equal(t, "image", item.Kind)
	require.Equal(t, StudioModeUpload, item.Mode)
	require.Equal(t, "completed", item.Status)
	require.Equal(t, "https://cdn.example/upload.png", item.MediaURL)
	require.Equal(t, "muse/image/upload.png", item.R2Key)
	require.InDelta(t, 0, item.Cost, 1e-9)
	require.False(t, item.Charged)
	require.NotNil(t, item.ExpiresAt)
	require.True(t, item.ExpiresAt.After(time.Now()))
	require.True(t, strings.HasPrefix(item.ID, "img_"))
	require.Zero(t, users.deducts)
	require.Empty(t, users.refunds)
	require.Len(t, store.items, 1)
	require.Len(t, media.publishCalls, 1)
	require.Equal(t, "image/png", media.publishCalls[0].contentType)
	require.Equal(t, ".png", media.publishCalls[0].ext)
	require.Equal(t, 4, media.publishCalls[0].bytes)
}

func TestStudioUploadReferenceImageRejectsInvalidUploads(t *testing.T) {
	media := &studioMediaFake{enabled: true}
	svc := newStudioService(media, &studioStoreFake{}, studioPriceFake{}, &studioBalanceFake{balance: 5})
	cases := []struct {
		name        string
		filename    string
		contentType string
		data        []byte
	}{
		{name: "empty", filename: "canon.png", contentType: "image/png", data: nil},
		{name: "oversize", filename: "canon.png", contentType: "image/png", data: make([]byte, (40<<20)+1)},
		{name: "unsupported type", filename: "canon.txt", contentType: "text/plain", data: []byte("hello")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UploadReferenceImage(context.Background(), 7, tc.filename, tc.contentType, tc.data)
			var req *StudioRequestError
			require.ErrorAs(t, err, &req)
			require.Equal(t, StudioCodeInvalidRequest, req.Code)
		})
	}
	require.Empty(t, media.publishCalls)
}

func TestStudioUploadReferenceImagePublishErrorPropagates(t *testing.T) {
	media := &studioMediaFake{enabled: true, publishErr: errors.New("r2 down")}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{}, &studioBalanceFake{balance: 5})
	_, err := svc.UploadReferenceImage(context.Background(), 7, "canon.png", "image/png", []byte{0x89, 0x50})
	require.ErrorContains(t, err, "r2 down")
	require.Empty(t, store.items)
}

func TestStudioVideoDurationRejectedBeforeCharge(t *testing.T) {
	for _, duration := range []any{0, 11, -1, 10.5} {
		users := &studioBalanceFake{balance: 10}
		media := &studioMediaFake{enabled: true}
		svc := newStudioService(media, &studioStoreFake{}, studioPriceFake{video: 0.15}, users)
		_, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "a bottle turning", "duration": duration})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, StudioCodeInvalidDuration, req.Code)
		require.Zero(t, users.deducts)
		require.Empty(t, media.bodies)
	}
}

func TestStudioImageFailureRefundsBalance(t *testing.T) {
	users := &studioBalanceFake{balance: 1}
	media := &studioMediaFake{enabled: true, imageErr: errors.New("muse2api upstream failed")}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{image: 0.008}, users)
	item, err := svc.GenerateImage(context.Background(), 7, map[string]any{
		"prompt":              "serum drop on glass",
		"aspect_ratio":        "1:1",
		"reference_image_url": "https://cdn.example/ref.png",
	})
	require.NoError(t, err)
	// Async: the request returns the in_progress row; the failure and its
	// refund land from the background worker.
	require.Equal(t, MuseTaskInProgress, item.Status)
	require.Equal(t, StudioModeEdit, item.Mode)
	require.Eventually(t, func() bool {
		stored := store.stored(item.ID)
		return stored != nil && stored.Status == MuseTaskFailed && stored.Refunded
	}, 2*time.Second, 5*time.Millisecond)
	stored := store.stored(item.ID)
	require.NotContains(t, stored.ErrorMessage, "muse2api")
	balance, deducts, refunds := users.snapshot()
	require.Equal(t, 1, deducts)
	require.Equal(t, 1, refunds)
	require.InDelta(t, 1, balance, 1e-9)
}

func TestStudioVideoFailureRefundsBalance(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true, videoErr: errors.New("engine unavailable")}
	svc := newStudioService(media, &studioStoreFake{}, studioPriceFake{video: 0.15}, users)
	item, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)
	require.Equal(t, MuseTaskFailed, item.Status)
	require.Equal(t, 5, item.Duration)
	require.Equal(t, 1, users.deducts)
	require.Equal(t, 1, users.refunds)
	require.InDelta(t, 2, users.balance, 1e-9)
	// A failed generation is refunded and leaves no usage_logs row.
	require.Empty(t, media.usage)
}

func TestStudioVideoWithReferenceImageUsesImageToVideoMode(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	item, err := svc.CreateVideo(context.Background(), 7, map[string]any{
		"prompt":              "mist drifts, slow push-in",
		"duration":            7,
		"aspect_ratio":        "16:9",
		"reference_image_url": "https://media.sujinai.com/muse/image/2026/12/abc.webp",
	})
	require.NoError(t, err)
	require.Equal(t, StudioModeImageToVideo, item.Mode)
	require.Equal(t, "https://media.sujinai.com/muse/image/2026/12/abc.webp", item.ReferenceImageURL)
	require.Equal(t, MuseTaskQueued, item.Status)
	// The reference flows into the media body so createVideo forwards it
	// to upstream as images; the price is the flat video price.
	require.Len(t, media.bodies, 1)
	require.Equal(t, "https://media.sujinai.com/muse/image/2026/12/abc.webp", media.bodies[0]["image"])
	require.Equal(t, 1, users.deducts)
	require.Zero(t, users.refunds)
	require.Len(t, store.items, 1)
	require.Equal(t, StudioModeImageToVideo, store.items[0].Mode)
	require.Equal(t, "https://media.sujinai.com/muse/image/2026/12/abc.webp", store.items[0].ReferenceImageURL)
}

func TestStudioVideoWithUploadedReferenceImage(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	svc := newStudioService(media, &studioStoreFake{}, studioPriceFake{video: 0.15}, users)
	item, err := svc.CreateVideo(context.Background(), 7, map[string]any{
		"prompt":       "mist drifts, slow push-in",
		"duration":     7,
		"aspect_ratio": "16:9",
		"images":       []any{"data:image/png;base64,iVBORw0KGgo="},
	})
	require.NoError(t, err)
	require.Equal(t, StudioModeImageToVideo, item.Mode)
	// An uploaded first frame travels as a data URL and is not persisted
	// as a reference URL — there is nothing reusable to record.
	require.Empty(t, item.ReferenceImageURL)
	require.Len(t, media.bodies, 1)
	require.NotEmpty(t, media.bodies[0]["images"])
	require.Equal(t, 1, users.deducts)
	require.Zero(t, users.refunds)
}

func TestStudioVideoWithoutReferenceStaysGenerate(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	svc := newStudioService(media, &studioStoreFake{}, studioPriceFake{video: 0.15}, users)
	item, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)
	require.Equal(t, StudioModeGenerate, item.Mode)
	require.Empty(t, item.ReferenceImageURL)
	require.Equal(t, MuseTaskQueued, item.Status)
}

func TestStudioVideoReferenceFailureRefundsAndKeepsMode(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true, videoErr: errors.New("engine unavailable")}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	item, err := svc.CreateVideo(context.Background(), 7, map[string]any{
		"prompt":              "mist drifts, slow push-in",
		"duration":            7,
		"aspect_ratio":        "16:9",
		"reference_image_url": "https://media.sujinai.com/muse/image/2026/12/abc.webp",
	})
	require.NoError(t, err)
	require.Equal(t, MuseTaskFailed, item.Status)
	require.Equal(t, StudioModeImageToVideo, item.Mode)
	require.Equal(t, "https://media.sujinai.com/muse/image/2026/12/abc.webp", item.ReferenceImageURL)
	require.Equal(t, 1, users.deducts)
	require.Equal(t, 1, users.refunds)
	require.Len(t, store.items, 1)
	require.True(t, store.items[0].Refunded)
}

func TestStudioImageSuccessRecordsUsage(t *testing.T) {
	users := &studioBalanceFake{balance: 1}
	media := &studioMediaFake{
		enabled: true,
		image:   &MuseImageResult{URL: "https://cdn.example/image.png", R2Key: "muse/image/key.png", AccountID: 42},
	}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{image: 0.008}, users)
	item, err := svc.GenerateImage(context.Background(), 7, map[string]any{"prompt": "serum drop on glass", "aspect_ratio": "1:1"})
	require.NoError(t, err)
	require.Equal(t, MuseTaskInProgress, item.Status)
	require.Eventually(t, func() bool {
		stored := store.stored(item.ID)
		return stored != nil && stored.Status == MuseTaskCompleted && len(media.usageSnapshot()) == 1
	}, 2*time.Second, 5*time.Millisecond)
	stored := store.stored(item.ID)
	require.Equal(t, "https://cdn.example/image.png", stored.MediaURL)
	require.Equal(t, "muse/image/key.png", stored.R2Key)
	require.NotNil(t, stored.ExpiresAt)
	_, deducts, refunds := users.snapshot()
	require.Equal(t, 1, deducts)
	require.Zero(t, refunds)
	call := media.usageSnapshot()[0]
	require.Equal(t, int64(7), call.userID)
	require.Equal(t, int64(42), call.accountID)
	require.Equal(t, MuseModelImage, call.model)
	require.Equal(t, StudioKindImage, call.kind)
	require.InDelta(t, 0.008, call.price, 1e-9)
	require.Equal(t, item.RequestID, call.requestID)
	require.Equal(t, 1, call.images)
	require.Zero(t, call.videos)
	require.Equal(t, "1K", call.imageSize)
}

func TestStudioImageFailureRecordsNoUsage(t *testing.T) {
	users := &studioBalanceFake{balance: 1}
	media := &studioMediaFake{enabled: true, imageErr: errors.New("muse2api upstream failed")}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{image: 0.008}, users)
	item, err := svc.GenerateImage(context.Background(), 7, map[string]any{"prompt": "serum drop on glass", "aspect_ratio": "1:1"})
	require.NoError(t, err)
	require.Equal(t, MuseTaskInProgress, item.Status)
	require.Eventually(t, func() bool {
		stored := store.stored(item.ID)
		return stored != nil && stored.Status == MuseTaskFailed
	}, 2*time.Second, 5*time.Millisecond)
	_, deducts, refunds := users.snapshot()
	require.Equal(t, 1, deducts)
	require.Equal(t, 1, refunds)
	// A failed generation is refunded and leaves no usage_logs row.
	require.Empty(t, media.usageSnapshot())
}

func TestStudioRefreshVideoRecordsUsageOnFirstCompletion(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	created, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)
	require.Equal(t, MuseTaskQueued, created.Status)
	require.Empty(t, media.usage)

	media.refresh = &MuseMediaTask{
		ID: created.ID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: created.RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
	}
	done, err := svc.RefreshVideo(context.Background(), 7, created.ID)
	require.NoError(t, err)
	require.Equal(t, MuseTaskCompleted, done.Status)
	require.Len(t, media.usage, 1)
	call := media.usage[0]
	require.Equal(t, int64(7), call.userID)
	require.Equal(t, int64(5), call.accountID)
	require.Equal(t, MuseModelVideo, call.model)
	require.Equal(t, StudioKindVideo, call.kind)
	require.InDelta(t, 0.15, call.price, 1e-9)
	require.Equal(t, created.RequestID, call.requestID)
	require.Zero(t, call.images)
	require.Equal(t, 1, call.videos)
	require.Empty(t, call.imageSize)

	// A second refresh sees the terminal status and must not record again.
	again, err := svc.RefreshVideo(context.Background(), 7, created.ID)
	require.NoError(t, err)
	require.Equal(t, MuseTaskCompleted, again.Status)
	require.Len(t, media.usage, 1)
}

func TestStudioRefreshVideoNoUsageOnFailure(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	created, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)
	require.Empty(t, media.usage)

	media.refresh = &MuseMediaTask{
		ID: created.ID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskFailed, RequestID: created.RequestID, PriceUSD: 0.15, Error: "upstream failed",
	}
	failed, err := svc.RefreshVideo(context.Background(), 7, created.ID)
	require.NoError(t, err)
	require.Equal(t, MuseTaskFailed, failed.Status)
	require.True(t, failed.Refunded)
	require.InDelta(t, 2, users.balance, 1e-9)
	// A failed generation is refunded and leaves no usage_logs row.
	require.Empty(t, media.usage)
}

func TestStudioInsufficientBalance(t *testing.T) {
	users := &studioBalanceFake{balance: 0.001}
	media := &studioMediaFake{enabled: true}
	svc := newStudioService(media, &studioStoreFake{}, studioPriceFake{image: 0.008}, users)
	_, err := svc.GenerateImage(context.Background(), 4, map[string]any{"prompt": "sneaker"})
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, StudioCodeInsufficientBalance, req.Code)
	require.Equal(t, 402, req.Status)
	require.Zero(t, users.deducts)
	require.Empty(t, media.bodiesSnapshot())
}

func TestStudioListNewestFirstAndExpired(t *testing.T) {
	now := time.Now()
	past := now.Add(-time.Hour)
	future := now.Add(6 * time.Hour)
	store := &studioStoreFake{items: []*StudioCreation{
		{ID: "img_old", UserID: 7, Kind: StudioKindImage, Mode: StudioModeGenerate, Status: MuseTaskCompleted, MediaURL: "https://cdn.example/old.png", CreatedAt: now.Add(-time.Minute), ExpiresAt: &past},
		{ID: "img_new", UserID: 7, Kind: StudioKindImage, Mode: StudioModeGenerate, Status: MuseTaskCompleted, MediaURL: "https://cdn.example/new.png", CreatedAt: now, ExpiresAt: &future},
		{ID: "img_other", UserID: 8, Kind: StudioKindImage, Status: MuseTaskCompleted, CreatedAt: now.Add(time.Minute)},
	}}
	svc := newStudioService(&studioMediaFake{enabled: true}, store, studioPriceFake{}, &studioBalanceFake{})
	items, total, err := svc.List(context.Background(), 7, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Equal(t, "img_new", items[0].ID)
	require.Equal(t, "img_old", items[1].ID)
	fresh := items[0].Public(now)
	expired := items[1].Public(now)
	require.False(t, fresh.Expired)
	require.Equal(t, "https://cdn.example/new.png", fresh.MediaURL)
	require.True(t, expired.Expired)
	require.Empty(t, expired.MediaURL)
	require.Equal(t, MuseTaskExpired, expired.Status)
}

func TestStudioSyncPendingVideosCompletesStuckVideo(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	// A video submitted and then abandoned (user switched menus): the row
	// sits in_progress with the $0.15 already charged.
	created, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)
	require.Equal(t, MuseTaskQueued, created.Status)
	require.Empty(t, media.usage)

	// Upstream already finished it (the media poller completed the media
	// task); only the studio row is stale.
	media.refresh = &MuseMediaTask{
		ID: created.ID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: created.RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
	}
	svc.syncPendingVideos(context.Background())

	stored := store.stored(created.ID)
	require.Equal(t, MuseTaskCompleted, stored.Status)
	require.Equal(t, "https://cdn.example/video.mp4", stored.MediaURL)
	require.Equal(t, "muse/video/key.mp4", stored.R2Key)
	require.Len(t, media.usage, 1)
	require.Equal(t, created.RequestID, media.usage[0].requestID)
	// The charge stands; no refund for a delivered video.
	require.Zero(t, users.refunds)
}

func TestStudioRefreshVideoTransientErrorKeepsPending(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true, refreshErr: errors.New("connection reset by peer")}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	created, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)

	// A transient upstream failure must not fail the video, refund it, or
	// record usage: the next refresh retries.
	again, err := svc.RefreshVideo(context.Background(), 7, created.ID)
	require.NoError(t, err)
	require.Equal(t, MuseTaskQueued, again.Status)
	require.False(t, again.Refunded)
	require.Zero(t, users.refunds)
	require.Empty(t, media.usage)
}

func TestStudioRefreshVideoConcurrentCallsRecordOnce(t *testing.T) {
	newService := func() (*StudioService, *studioBalanceFake, *studioMediaFake, *studioStoreFake, *StudioCreation) {
		users := &studioBalanceFake{balance: 2}
		media := &studioMediaFake{enabled: true}
		store := &studioStoreFake{}
		svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
		created, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
		require.NoError(t, err)
		return svc, users, media, store, created
	}
	// Two refreshes overlapping on the same video (background worker vs
	// frontend poll) must share one execution: exactly one usage record on
	// completion, exactly one refund on failure.
	refreshConcurrently := func(svc *StudioService, media *studioMediaFake, id string) {
		// Count entries with an atomic counter, not the signal channel:
		// receiving from the channel to synchronize would drain the very
		// entry the assertion counts, so a correct single execution
		// (exactly one entry) used to read back as zero.
		var entries atomic.Int32
		entered := make(chan struct{})
		release := make(chan struct{})
		media.refreshEnter = func() {
			if entries.Add(1) == 1 {
				close(entered)
			}
			<-release
		}
		called := make(chan struct{}, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				called <- struct{}{}
				_, _ = svc.RefreshVideo(context.Background(), 7, id)
			}()
		}
		// First call is inside the refresh; second call has started (and is
		// parked on the first one). Only then release both.
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for the first refresh to start")
		}
		select {
		case <-called:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for the second refresh to start")
		}
		select {
		case <-called:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for both refreshes to start")
		}
		close(release)
		wg.Wait()
		require.Equal(t, int32(1), entries.Load(), "the refresh must run exactly once")
	}

	svc, users, media, _, created := newService()
	media.refresh = &MuseMediaTask{
		ID: created.ID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: created.RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
	}
	refreshConcurrently(svc, media, created.ID)
	require.Len(t, media.usage, 1)
	require.Zero(t, users.refunds)

	svc, users, media, _, created = newService()
	media.refresh = &MuseMediaTask{
		ID: created.ID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskFailed, RequestID: created.RequestID, PriceUSD: 0.15, Error: "upstream failed",
	}
	refreshConcurrently(svc, media, created.ID)
	require.Equal(t, 1, users.refunds)
	require.Empty(t, media.usage)
}

func TestStudioListRefreshesPendingVideos(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	created, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)

	// A returning user lists history: the pending video is refreshed inline
	// instead of showing a stale "in_progress".
	media.refresh = &MuseMediaTask{
		ID: created.ID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: created.RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
	}
	items, total, err := svc.List(context.Background(), 7, 1, 24)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, MuseTaskCompleted, items[0].Status)
	require.Equal(t, "https://cdn.example/video.mp4", items[0].MediaURL)
	require.Len(t, media.usage, 1)
}

func TestStudioBackgroundWorkerSyncsPendingVideos(t *testing.T) {
	users := &studioBalanceFake{balance: 2}
	media := &studioMediaFake{enabled: true}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	created, err := svc.CreateVideo(context.Background(), 7, map[string]any{"prompt": "slow push-in", "duration": 5, "aspect_ratio": "16:9"})
	require.NoError(t, err)
	media.refresh = &MuseMediaTask{
		ID: created.ID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: created.RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
	}

	svc.syncInterval = 5 * time.Millisecond
	svc.Start()
	svc.Start() // second Start is a no-op
	require.Eventually(t, func() bool {
		stored := store.stored(created.ID)
		return stored != nil && stored.Status == MuseTaskCompleted && len(media.usageSnapshot()) == 1
	}, 5*time.Second, 10*time.Millisecond)
}

// The core regression: GenerateImage must return the charged in_progress
// row immediately, while the engine is still working, so switching menus
// or closing the page cannot cancel the generation. Cancelling the
// request context afterwards must not stop the worker or lose the result.
func TestStudioImageAsyncReturnsBeforeEngineAndSurvivesCancel(t *testing.T) {
	users := &studioBalanceFake{balance: 1}
	media := &studioMediaFake{enabled: true, imageGate: make(chan struct{})}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{image: 0.008}, users)

	ctx, cancel := context.WithCancel(context.Background())
	item, err := svc.GenerateImage(ctx, 7, map[string]any{"prompt": "serum drop on glass", "aspect_ratio": "1:1"})
	require.NoError(t, err)
	require.Equal(t, MuseTaskInProgress, item.Status)
	require.True(t, item.Charged)
	require.False(t, item.Refunded)
	// Charged and persisted before the engine answered.
	balance, deducts, refunds := users.snapshot()
	require.Equal(t, 1, deducts)
	require.Zero(t, refunds)
	require.InDelta(t, 0.992, balance, 1e-9)
	stored := store.stored(item.ID)
	require.NotNil(t, stored)
	require.Equal(t, MuseTaskInProgress, stored.Status)

	// The user switches menus: the request context dies, the worker's
	// must not.
	cancel()
	close(media.imageGate)
	require.Eventually(t, func() bool {
		stored := store.stored(item.ID)
		return stored != nil && stored.Status == MuseTaskCompleted && stored.MediaURL != ""
	}, 2*time.Second, 5*time.Millisecond)
	media.mu.Lock()
	ctxErr := media.imageCtxErr
	media.mu.Unlock()
	require.NoError(t, ctxErr)
	_, _, refunds = users.snapshot()
	require.Zero(t, refunds)
	require.Len(t, media.usageSnapshot(), 1)

	// Polling after coming back sees the finished work.
	got, err := svc.GetImage(context.Background(), 7, item.ID)
	require.NoError(t, err)
	require.Equal(t, MuseTaskCompleted, got.Status)
}

// A failure after the request context is gone must still refund: the
// refund runs on a detached context, and the balance fake rejects
// cancelled contexts like the real repository.
func TestStudioImageFailureRefundsAfterRequestCancel(t *testing.T) {
	users := &studioBalanceFake{balance: 1}
	media := &studioMediaFake{enabled: true, imageErr: errors.New("engine unavailable"), imageGate: make(chan struct{})}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{image: 0.008}, users)

	ctx, cancel := context.WithCancel(context.Background())
	item, err := svc.GenerateImage(ctx, 7, map[string]any{"prompt": "sneaker", "aspect_ratio": "1:1"})
	require.NoError(t, err)
	cancel()
	close(media.imageGate)

	require.Eventually(t, func() bool {
		stored := store.stored(item.ID)
		return stored != nil && stored.Status == MuseTaskFailed && stored.Refunded
	}, 2*time.Second, 5*time.Millisecond)
	balance, deducts, refunds := users.snapshot()
	require.Equal(t, 1, deducts)
	require.Equal(t, 1, refunds)
	require.InDelta(t, 1, balance, 1e-9)
	require.Empty(t, media.usageSnapshot())
}

// An image orphaned by a process restart (in_progress far past the worker
// timeout, charged, never finished) is failed and refunded by the
// background sweep; a fresh in_progress row is left to its worker. The
// sweep must not refund twice on a second tick.
func TestStudioSyncPendingImagesRefundsOrphanedOnly(t *testing.T) {
	users := &studioBalanceFake{balance: 1}
	media := &studioMediaFake{enabled: true}
	now := time.Now()
	store := &studioStoreFake{items: []*StudioCreation{
		{ID: "img_orphan", UserID: 7, Kind: StudioKindImage, Mode: StudioModeGenerate, Status: MuseTaskInProgress, Cost: 0.008, Charged: true, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)},
		{ID: "img_fresh", UserID: 7, Kind: StudioKindImage, Mode: StudioModeGenerate, Status: MuseTaskInProgress, Cost: 0.008, Charged: true, CreatedAt: now, UpdatedAt: now},
	}}
	svc := newStudioService(media, store, studioPriceFake{image: 0.008}, users)

	svc.syncPendingImages(context.Background())
	orphan := store.stored("img_orphan")
	require.Equal(t, MuseTaskFailed, orphan.Status)
	require.True(t, orphan.Refunded)
	fresh := store.stored("img_fresh")
	require.Equal(t, MuseTaskInProgress, fresh.Status)
	require.False(t, fresh.Refunded)
	balance, _, refunds := users.snapshot()
	require.Equal(t, 1, refunds)
	require.InDelta(t, 1.008, balance, 1e-9)

	svc.syncPendingImages(context.Background())
	_, _, refunds = users.snapshot()
	require.Equal(t, 1, refunds)
}

// Polling a stale image fails and refunds it on the spot; polling another
// user's image (or a video id) is a 404.
func TestStudioGetImageStaleRefundsAndScopesUser(t *testing.T) {
	users := &studioBalanceFake{balance: 1}
	now := time.Now()
	store := &studioStoreFake{items: []*StudioCreation{
		{ID: "img_stale", UserID: 7, Kind: StudioKindImage, Status: MuseTaskInProgress, Cost: 0.008, Charged: true, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)},
		{ID: "vid_1", UserID: 7, Kind: StudioKindVideo, Status: MuseTaskInProgress, CreatedAt: now, UpdatedAt: now},
	}}
	svc := newStudioService(&studioMediaFake{enabled: true}, store, studioPriceFake{image: 0.008}, users)

	got, err := svc.GetImage(context.Background(), 7, "img_stale")
	require.NoError(t, err)
	require.Equal(t, MuseTaskFailed, got.Status)
	require.True(t, got.Refunded)
	_, _, refunds := users.snapshot()
	require.Equal(t, 1, refunds)

	_, err = svc.GetImage(context.Background(), 8, "img_stale")
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, StudioCodeNotFound, req.Code)
	_, err = svc.GetImage(context.Background(), 7, "vid_1")
	require.ErrorAs(t, err, &req)
	require.Equal(t, StudioCodeNotFound, req.Code)
}
