package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type studioBalanceFake struct {
	balance float64
	deducts int
	refunds int
}

func (f *studioBalanceFake) GetByID(context.Context, int64) (*User, error) {
	return &User{Balance: f.balance}, nil
}

func (f *studioBalanceFake) DeductBalance(_ context.Context, _ int64, amount float64) error {
	if f.balance < amount {
		return errors.New("insufficient balance")
	}
	f.balance -= amount
	f.deducts++
	return nil
}

func (f *studioBalanceFake) AdjustBalance(_ context.Context, _ int64, delta float64) (BalanceChange, error) {
	old := f.balance
	f.balance += delta
	f.refunds++
	return BalanceChange{Old: old, New: f.balance}, nil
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
	imageErr error
	videoErr error
	image    *MuseImageResult
	task     *MuseMediaTask
	refresh  *MuseMediaTask
	bodies   []map[string]any
	edits    []bool
	usage    []studioUsageCall
	enabled  bool
	hours    int
}

func (f *studioMediaFake) RetentionHours(context.Context) int {
	if f.hours <= 0 {
		return 12
	}
	return f.hours
}

func (f *studioMediaFake) EngineEnabled(context.Context) bool { return f.enabled }

func (f *studioMediaFake) GenerateStudioImage(_ context.Context, _ int64, body map[string]any, edit bool) (*MuseImageResult, error) {
	f.bodies = append(f.bodies, body)
	f.edits = append(f.edits, edit)
	if f.imageErr != nil {
		return nil, f.imageErr
	}
	if f.image == nil {
		return &MuseImageResult{URL: "https://cdn.example/image.png", R2Key: "muse/image/key.png"}, nil
	}
	return f.image, nil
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
	return f.refresh, nil
}

func (f *studioMediaFake) RecordStudioUsage(_ context.Context, userID int64, accountID int64, model, kind string, price float64, requestID string, images, videos int, imageSize string) {
	f.usage = append(f.usage, studioUsageCall{
		userID: userID, accountID: accountID, model: model, kind: kind,
		price: price, requestID: requestID, images: images, videos: videos, imageSize: imageSize,
	})
}

type studioStoreFake struct {
	items []*StudioCreation
}

func (s *studioStoreFake) Create(_ context.Context, item *StudioCreation) error {
	s.items = append(s.items, item)
	return nil
}

func (s *studioStoreFake) Update(context.Context, *StudioCreation) error { return nil }

func (s *studioStoreFake) GetByUser(_ context.Context, userID int64, id string) (*StudioCreation, error) {
	for _, item := range s.items {
		if item.UserID == userID && item.ID == id {
			return item, nil
		}
	}
	return nil, nil
}

func (s *studioStoreFake) ListByUser(_ context.Context, userID int64, limit, offset int) ([]*StudioCreation, int64, error) {
	var owned []*StudioCreation
	for _, item := range s.items {
		if item.UserID == userID {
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
	return owned[offset:end], int64(len(owned)), nil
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
	require.Equal(t, MuseTaskFailed, item.Status)
	require.Equal(t, StudioModeEdit, item.Mode)
	require.NotContains(t, item.ErrorMessage, "muse2api")
	require.Equal(t, 1, users.deducts)
	require.Equal(t, 1, users.refunds)
	require.InDelta(t, 1, users.balance, 1e-9)
	require.Len(t, store.items, 1)
	require.True(t, store.items[0].Refunded)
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
	require.Equal(t, MuseTaskCompleted, item.Status)
	require.Equal(t, 1, users.deducts)
	require.Zero(t, users.refunds)
	require.Len(t, media.usage, 1)
	call := media.usage[0]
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
	svc := newStudioService(media, &studioStoreFake{}, studioPriceFake{image: 0.008}, users)
	item, err := svc.GenerateImage(context.Background(), 7, map[string]any{"prompt": "serum drop on glass", "aspect_ratio": "1:1"})
	require.NoError(t, err)
	require.Equal(t, MuseTaskFailed, item.Status)
	require.Equal(t, 1, users.deducts)
	require.Equal(t, 1, users.refunds)
	// A failed generation is refunded and leaves no usage_logs row.
	require.Empty(t, media.usage)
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
	require.Empty(t, media.bodies)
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
