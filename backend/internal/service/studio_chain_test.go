package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Layer 3 long-form chains (step-by-step confirmation mode). The service
// tests run against the in-memory fakes in studio_test.go: the store fake
// holds chains by id, the media fake answers creates / extends / refreshes,
// the balance fake counts charges and refunds.

func chainTestService(balance float64) (*StudioService, *studioBalanceFake, *studioMediaFake, *studioStoreFake) {
	users := &studioBalanceFake{balance: balance}
	media := &studioMediaFake{enabled: true}
	store := &studioStoreFake{}
	svc := newStudioService(media, store, studioPriceFake{video: 0.15}, users)
	return svc, users, media, store
}

func chainTestStr(value string) *string { return &value }

// completeChainSegment drives the current segment to completion through the
// read path (GetChain refreshes the generating segment), like the frontend
// poll does. The verdict is what the engine reported for the attempt.
func completeChainSegment(t *testing.T, svc *StudioService, media *studioMediaFake, chain *StudioChain, verdict string) {
	t.Helper()
	segment := chain.Segments[chain.CurrentIndex]
	media.refresh = &MuseMediaTask{
		ID: segment.VideoID, UserID: chain.UserID, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: segment.RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
		AttributionVerdict: verdict,
	}
	_, err := svc.GetChain(context.Background(), chain.UserID, chain.ID)
	require.NoError(t, err)
}

func failChainSegment(t *testing.T, svc *StudioService, media *studioMediaFake, chain *StudioChain) {
	t.Helper()
	segment := chain.Segments[chain.CurrentIndex]
	media.refresh = &MuseMediaTask{
		ID: segment.VideoID, UserID: chain.UserID, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskFailed, RequestID: segment.RequestID, PriceUSD: 0.15, Error: "upstream failed",
	}
	_, err := svc.GetChain(context.Background(), chain.UserID, chain.ID)
	require.NoError(t, err)
}

func TestStudioChainCreateValidation(t *testing.T) {
	svc, users, media, store := chainTestService(2)
	ctx := context.Background()
	cases := []struct {
		name  string
		texts []string
	}{
		{name: "no segments", texts: []string{}},
		{name: "too many segments", texts: []string{"a", "b", "c", "d", "e", "f", "g"}},
		{name: "empty segment", texts: []string{"  "}},
		{name: "segment over 1000 chars", texts: []string{strings.Repeat("x", 1001)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateChain(ctx, 7, nil, tc.texts)
			var req *StudioRequestError
			require.ErrorAs(t, err, &req)
			require.Equal(t, StudioCodeInvalidRequest, req.Code)
			require.Equal(t, 400, req.Status)
		})
	}
	require.Zero(t, users.deducts)
	require.Empty(t, media.bodies)
	require.Empty(t, store.chains)

	// Exactly 1000 characters is allowed, and 6 segments is the cap.
	chain, err := svc.CreateChain(ctx, 7, nil, []string{
		strings.Repeat("x", 1000), "b", "c", "d", "e", "f",
	})
	require.NoError(t, err)
	require.Len(t, chain.Segments, 6)
	require.Equal(t, 1, users.deducts)
}

func TestStudioChainCreateInsufficientBalance(t *testing.T) {
	svc, users, media, store := chainTestService(0.1)
	_, err := svc.CreateChain(context.Background(), 7, nil, []string{"first"})
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, StudioCodeInsufficientBalance, req.Code)
	require.Equal(t, 402, req.Status)
	require.Zero(t, users.deducts)
	require.Empty(t, media.bodies)
	require.Empty(t, store.chains)
}

func TestStudioChainCreateUnknownCharacter(t *testing.T) {
	svc, users, media, _ := chainTestService(2)
	_, err := svc.CreateChain(context.Background(), 7, chainTestStr("char_missing"), []string{"first"})
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, StudioCodeNotFound, req.Code)
	require.Equal(t, 404, req.Status)
	require.Zero(t, users.deducts)
	require.Empty(t, media.bodies)
}

func TestStudioChainCreateStartsSegmentOne(t *testing.T) {
	svc, users, media, store := chainTestService(2)
	chain, err := svc.CreateChain(context.Background(), 7, nil, []string{"a quiet room", "rain on the window"})
	require.NoError(t, err)
	require.NotEmpty(t, chain.ID)
	require.Equal(t, int64(7), chain.UserID)
	require.Equal(t, StudioChainStatusActive, chain.Status)
	require.Equal(t, 2, chain.TargetSteps)
	require.Equal(t, 0, chain.CurrentIndex)
	require.Len(t, chain.Segments, 2)
	require.Equal(t, StudioChainSegmentGenerating, chain.Segments[0].Status)
	require.Equal(t, "vid_test", chain.Segments[0].VideoID)
	require.Equal(t, StudioChainSegmentPending, chain.Segments[1].Status)
	require.Empty(t, chain.Segments[1].VideoID)
	require.InDelta(t, 0.15, chain.Segments[0].Cost, 1e-9)
	require.True(t, chain.Segments[0].Charged)
	require.NotEmpty(t, chain.Segments[0].RequestID)

	// One $0.15 charge; the segment-1 prompt is the raw text, sent as a
	// plain 10s 16:9 video with the segment's request id.
	require.Equal(t, 1, users.deducts)
	require.Zero(t, users.refunds)
	require.InDelta(t, 1.85, users.balance, 1e-9)
	require.Len(t, media.bodies, 1)
	require.Equal(t, "a quiet room", media.bodies[0]["prompt"])
	require.Equal(t, MuseModelVideo, media.bodies[0]["model"])
	require.Equal(t, "16:9", media.bodies[0]["aspect_ratio"])
	require.Equal(t, 10, media.bodies[0]["duration"])
	require.Equal(t, chain.Segments[0].RequestID, media.bodies[0]["studio_request_id"])
	require.Len(t, store.chains, 1)
}

func TestStudioChainCreateWithCharacterBuildsIdentityPrompt(t *testing.T) {
	svc, _, media, store := chainTestService(2)
	store.characters = append(store.characters, studioCharacterEntry{
		userID: 7,
		item: &StudioCharacter{
			ID: "char_1", Name: "阿棠", AgeRange: "28-32", Build: "slim", Face: "round face",
			Hair: "black bob", Marks: "mole on left cheek", Skin: "fair", Wardrobe: "linen shirt",
			Locked: "same face", Free: "smile",
		},
	})
	chain, err := svc.CreateChain(context.Background(), 7, chainTestStr("char_1"), []string{"she turns to the window"})
	require.NoError(t, err)
	require.Equal(t, "char_1", *chain.CharacterID)
	require.Len(t, media.bodies, 1)
	prompt, _ := media.bodies[0]["prompt"].(string)
	require.Contains(t, prompt, "Character: 阿棠.")
	require.Contains(t, prompt, "Age 28-32.")
	require.Contains(t, prompt, "Face: round face.")
	require.Contains(t, prompt, "Marks: mole on left cheek.")
	require.True(t, strings.HasSuffix(prompt, "she turns to the window"))
}

func TestStudioChainCreateStartFailureRefunds(t *testing.T) {
	svc, users, _, _ := chainTestService(2)
	// The engine rejects the first segment: the chain still exists, marked
	// failed, and the charge is refunded — mirroring CreateVideo.
	media := &studioMediaFake{enabled: true, videoErr: errors.New("engine unavailable")}
	svc.media = media
	chain, err := svc.CreateChain(context.Background(), 7, nil, []string{"first"})
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusFailed, chain.Status)
	require.Equal(t, StudioChainSegmentFailed, chain.Segments[0].Status)
	require.NotEmpty(t, chain.Segments[0].Error)
	require.True(t, chain.Segments[0].Refunded)
	require.Equal(t, 1, users.deducts)
	require.Equal(t, 1, users.refunds)
	require.InDelta(t, 2, users.balance, 1e-9)
	require.Empty(t, media.usage)
}

func TestStudioChainConfirmRequiresAwaiting(t *testing.T) {
	svc, _, _, _ := chainTestService(2)
	chain, err := svc.CreateChain(context.Background(), 7, nil, []string{"first", "second"})
	require.NoError(t, err)
	_, err = svc.ConfirmChain(context.Background(), 7, chain.ID)
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)
}

func TestStudioChainConfirmFlowCompletesChain(t *testing.T) {
	svc, users, media, _ := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"first", "second"})
	require.NoError(t, err)

	// Segment 1 completes (a plain video carries no verdict).
	completeChainSegment(t, svc, media, chain, "")
	require.Equal(t, StudioChainSegmentDone, chain.Segments[0].Status)
	require.Equal(t, StudioChainStatusAwaitingConfirmation, chain.Status)
	require.Len(t, media.usage, 1)
	require.Equal(t, chain.Segments[0].RequestID, media.usage[0].requestID)

	// Confirming starts segment 2 as an extend of segment 1, charged again.
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusActive, chain.Status)
	require.Equal(t, 1, chain.CurrentIndex)
	require.Equal(t, StudioChainSegmentGenerating, chain.Segments[1].Status)
	require.Equal(t, 2, users.deducts)
	require.Zero(t, users.refunds)
	require.Len(t, media.extendCalls, 1)
	require.Equal(t, "vid_test", media.extendCalls[0].taskID)
	require.Equal(t, "second", media.extendCalls[0].directive)

	// Segment 2 completes with an "extended" verdict: the film continued.
	completeChainSegment(t, svc, media, chain, "extended")
	require.Equal(t, StudioChainSegmentDone, chain.Segments[1].Status)
	require.Equal(t, StudioChainStatusAwaitingConfirmation, chain.Status)
	require.Len(t, media.usage, 2)
	require.Equal(t, chain.Segments[1].RequestID, media.usage[1].requestID)

	// Confirming the last segment completes the chain; no further charge.
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusCompleted, chain.Status)
	require.Equal(t, 2, users.deducts)
	require.Zero(t, users.refunds)
}

func TestStudioChainCompletionRecordsCreation(t *testing.T) {
	svc, _, media, store := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"first", "second"})
	require.NoError(t, err)

	// Segment 1 completes: the segment video is filed in 我的作品, so the
	// chain panel's video lookup (by video id) finds it and renders the
	// preview cover.
	completeChainSegment(t, svc, media, chain, "")
	require.Len(t, store.items, 1)
	item := store.items[0]
	require.Equal(t, "vid_test", item.ID)
	require.Equal(t, int64(7), item.UserID)
	require.Equal(t, StudioKindVideo, item.Kind)
	require.Equal(t, StudioModeGenerate, item.Mode)
	require.Equal(t, "first", item.Prompt)
	require.Equal(t, MuseModelVideo, item.Model)
	require.Equal(t, "16:9", item.AspectRatio)
	require.Equal(t, MuseTaskCompleted, item.Status)
	require.Equal(t, "https://cdn.example/video.mp4", item.MediaURL)
	require.Equal(t, "muse/video/key.mp4", item.R2Key)
	require.Equal(t, 0.15, item.Cost)
	require.True(t, item.Charged)
	require.False(t, item.Refunded)
	require.Equal(t, "vid_test", item.MuseTaskID)
	require.Equal(t, chain.Segments[0].RequestID, item.RequestID)
	require.Equal(t, 10, item.Duration)
	require.NotNil(t, item.ExpiresAt)

	// A second read of the completed chain must not file a second row.
	_, err = svc.GetChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Len(t, store.items, 1)

	// The writer itself is idempotent when called twice for one task.
	segment := chain.Segments[0]
	task := &MuseMediaTask{
		ID: segment.VideoID, UserID: chain.UserID, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: segment.RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
	}
	svc.recordChainSegmentCreation(ctx, chain, segment, task)
	require.Len(t, store.items, 1)
	require.Equal(t, "https://cdn.example/video.mp4", store.items[0].MediaURL)
}

func TestStudioChainNotExtendedVerdictFailsAndRefunds(t *testing.T) {
	svc, users, media, _ := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"first", "second"})
	require.NoError(t, err)
	completeChainSegment(t, svc, media, chain, "")
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)

	// The extend produced no continued footage: segment 2 fails, the chain
	// fails, and only segment 2's charge is refunded.
	completeChainSegment(t, svc, media, chain, "not_extended")
	require.Equal(t, StudioChainSegmentFailed, chain.Segments[1].Status)
	require.Contains(t, chain.Segments[1].Error, "did not continue the film")
	require.Equal(t, StudioChainStatusFailed, chain.Status)
	require.True(t, chain.Segments[1].Refunded)
	require.Equal(t, 2, users.deducts)
	require.Equal(t, 1, users.refunds)
	require.InDelta(t, 1.85, users.balance, 1e-9)
	require.Len(t, media.usage, 1)
}

func TestStudioChainAmbiguousVerdictFails(t *testing.T) {
	svc, users, media, _ := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"first", "second"})
	require.NoError(t, err)
	completeChainSegment(t, svc, media, chain, "")
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)

	completeChainSegment(t, svc, media, chain, "ambiguous")
	require.Equal(t, StudioChainSegmentFailed, chain.Segments[1].Status)
	require.Contains(t, chain.Segments[1].Error, "more than one new clip")
	require.Equal(t, StudioChainStatusFailed, chain.Status)
	require.Equal(t, 1, users.refunds)
}

func TestStudioChainRefreshFailureRefundsOnce(t *testing.T) {
	svc, users, media, _ := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"first", "second"})
	require.NoError(t, err)
	failChainSegment(t, svc, media, chain)
	require.Equal(t, StudioChainSegmentFailed, chain.Segments[0].Status)
	require.Equal(t, StudioChainStatusFailed, chain.Status)
	require.True(t, chain.Segments[0].Refunded)
	require.Equal(t, 1, users.refunds)
	require.Empty(t, media.usage)

	// A failed chain no longer refreshes: no second refund, no usage.
	_, err = svc.GetChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Equal(t, 1, users.refunds)
	require.Empty(t, media.usage)
}

func TestStudioChainRegenerateResetsLaterSegments(t *testing.T) {
	svc, users, media, _ := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"first", "second"})
	require.NoError(t, err)
	completeChainSegment(t, svc, media, chain, "")
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	completeChainSegment(t, svc, media, chain, "extended")
	require.Equal(t, StudioChainStatusAwaitingConfirmation, chain.Status)

	// Regenerating segment 1 resets segment 2 to pending (it was extended
	// from the old footage) and charges the attempt again.
	media.task = &MuseMediaTask{ID: "vid_regen", Status: MuseTaskQueued}
	chain, err = svc.RegenerateChainSegment(ctx, 7, chain.ID, 0)
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusActive, chain.Status)
	require.Equal(t, 0, chain.CurrentIndex)
	require.Equal(t, StudioChainSegmentGenerating, chain.Segments[0].Status)
	require.Equal(t, "vid_regen", chain.Segments[0].VideoID)
	require.Equal(t, StudioChainSegmentPending, chain.Segments[1].Status)
	require.Empty(t, chain.Segments[1].VideoID)
	require.Empty(t, chain.Segments[1].Error)
	require.Equal(t, 3, users.deducts)
	require.Zero(t, users.refunds)
}

func TestStudioChainRegeneratePendingSegmentConflicts(t *testing.T) {
	svc, _, _, _ := chainTestService(2)
	chain, err := svc.CreateChain(context.Background(), 7, nil, []string{"first", "second"})
	require.NoError(t, err)
	_, err = svc.RegenerateChainSegment(context.Background(), 7, chain.ID, 1)
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)
}

func TestStudioChainRegenerateUnknownSegment(t *testing.T) {
	svc, _, _, _ := chainTestService(2)
	chain, err := svc.CreateChain(context.Background(), 7, nil, []string{"first", "second"})
	require.NoError(t, err)
	_, err = svc.RegenerateChainSegment(context.Background(), 7, chain.ID, 5)
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, StudioCodeNotFound, req.Code)
	require.Equal(t, 404, req.Status)
}

func TestStudioChainRegenerateRequiresPreviousComplete(t *testing.T) {
	svc, _, _, store := chainTestService(2)
	// Hand-built state the public flow cannot reach: segment 2 is done
	// while segment 1 is still generating.
	store.chains = append(store.chains, &StudioChain{
		ID: "chn_manual", UserID: 7, Status: StudioChainStatusActive, CurrentIndex: 1, TargetSteps: 2,
		Segments: []*StudioChainSegment{
			{Index: 0, Text: "first", Status: StudioChainSegmentGenerating, VideoID: "vid_0"},
			{Index: 1, Text: "second", Status: StudioChainSegmentDone, VideoID: "vid_1"},
		},
	})
	_, err := svc.RegenerateChainSegment(context.Background(), 7, "chn_manual", 1)
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)
	require.Contains(t, req.Message, "previous segment must be complete")
}

func TestStudioChainStop(t *testing.T) {
	svc, _, media, _ := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"only"})
	require.NoError(t, err)

	chain, err = svc.StopChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusStopped, chain.Status)

	// Stopping again conflicts.
	_, err = svc.StopChain(ctx, 7, chain.ID)
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)

	// A completed chain cannot be stopped either.
	chain2, err := svc.CreateChain(ctx, 7, nil, []string{"one"})
	require.NoError(t, err)
	completeChainSegment(t, svc, media, chain2, "")
	chain2, err = svc.ConfirmChain(ctx, 7, chain2.ID)
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusCompleted, chain2.Status)
	_, err = svc.StopChain(ctx, 7, chain2.ID)
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)
}

func TestStudioChainOwnership(t *testing.T) {
	svc, _, _, store := chainTestService(2)
	ctx := context.Background()
	chain, err := svc.CreateChain(ctx, 7, nil, []string{"first"})
	require.NoError(t, err)
	_, err = svc.CreateChain(ctx, 8, nil, []string{"other"})
	require.NoError(t, err)

	// Another user's chain id is a 404, never a leak.
	_, err = svc.GetChain(ctx, 8, chain.ID)
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, StudioCodeNotFound, req.Code)

	// Listing is scoped to the caller.
	chains, err := svc.ListChains(ctx, 7)
	require.NoError(t, err)
	require.Len(t, chains, 1)
	require.Equal(t, chain.ID, chains[0].ID)
	require.Len(t, store.chains, 2)
}

func TestStudioChainSyncPendingChains(t *testing.T) {
	svc, _, media, _ := chainTestService(2)
	chain, err := svc.CreateChain(context.Background(), 7, nil, []string{"first"})
	require.NoError(t, err)
	media.refresh = &MuseMediaTask{
		ID: chain.Segments[0].VideoID, UserID: 7, AccountID: 5, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted, RequestID: chain.Segments[0].RequestID, PriceUSD: 0.15,
		PublicURL: "https://cdn.example/video.mp4", R2Key: "muse/video/key.mp4",
	}
	svc.syncPendingChains(context.Background())
	require.Equal(t, StudioChainSegmentDone, chain.Segments[0].Status)
	require.Equal(t, StudioChainStatusAwaitingConfirmation, chain.Status)
	require.Len(t, media.usage, 1)
}

func TestBuildChainSegmentPrompt(t *testing.T) {
	// No character: the segment text passes through untouched.
	require.Equal(t, "a quiet room", buildChainSegmentPrompt(nil, "  a quiet room  "))

	// A character contributes an identity block ahead of the segment text.
	character := &StudioCharacter{Name: "阿棠", AgeRange: "28-32", Face: "round face"}
	prompt := buildChainSegmentPrompt(character, "she turns")
	require.Contains(t, prompt, "Character: 阿棠.")
	require.Contains(t, prompt, "Age 28-32.")
	require.Contains(t, prompt, "Face: round face.")
	require.True(t, strings.HasSuffix(prompt, "she turns"))

	// A lone over-long text is truncated to the 2000-rune cap.
	long := strings.Repeat("x", 2001)
	require.Len(t, []rune(buildChainSegmentPrompt(nil, long)), 2000)

	// Empty identity fields leave no stray fragments behind.
	sparse := &StudioCharacter{Name: "阿棠"}
	prompt = buildChainSegmentPrompt(sparse, "she turns")
	require.Contains(t, prompt, "Character: 阿棠.")
	require.NotContains(t, prompt, "Age .")
	require.NotContains(t, prompt, "Build: .")
	require.NotContains(t, prompt, "Face: .")
	require.NotContains(t, prompt, "Hair: .")
	require.NotContains(t, prompt, "Marks: .")
	require.NotContains(t, prompt, "Skin: .")
	require.NotContains(t, prompt, "Wearing: .")
	require.NotContains(t, prompt, "Always: .")
	require.NotContains(t, prompt, "Never: .")
	require.True(t, strings.HasSuffix(prompt, "she turns"))

	// An over-long identity block is trimmed to fit, and the segment text
	// itself is never cut.
	big := &StudioCharacter{Name: strings.Repeat("n", 3000)}
	prompt = buildChainSegmentPrompt(big, "short")
	require.Len(t, []rune(prompt), 2000)
	require.True(t, strings.HasSuffix(prompt, "short"))
}

func TestStudioChainPublicNulls(t *testing.T) {
	chain := &StudioChain{
		ID: "chn_1", UserID: 7, Status: StudioChainStatusActive, CurrentIndex: 0, TargetSteps: 2,
		Segments: []*StudioChainSegment{
			{Index: 0, Text: "first", Status: StudioChainSegmentGenerating},
			{Index: 1, Text: "second", Status: StudioChainSegmentPending, VideoID: "vid_9", Error: "boom"},
		},
	}
	raw, err := json.Marshal(chain.Public())
	require.NoError(t, err)
	body := string(raw)
	require.Contains(t, body, `"video_id":null`)
	require.Contains(t, body, `"error":null`)
	require.Contains(t, body, `"video_id":"vid_9"`)
	require.Contains(t, body, `"error":"boom"`)

	// A nil chain renders an empty public shape, never a panic.
	require.Equal(t, StudioChainPublic{}, (*StudioChain)(nil).Public())
}

// --- From-video chains (Layer 3 merge): a chain starts from one of the
// caller's finished videos instead of generating segment 1 from text. ---

// seedSourceVideo files a completed video creation and a media task with
// the engine triple, so CreateChainFromVideo can extend it.
func seedSourceVideo(t *testing.T, store *studioStoreFake, media *studioMediaFake, userID int64, videoID, prompt string) {
	t.Helper()
	store.items = append(store.items, &StudioCreation{
		ID: videoID, UserID: userID, Kind: StudioKindVideo, Mode: StudioModeGenerate,
		Prompt: prompt, Model: MuseModelVideo, AspectRatio: "16:9", Duration: 10,
		Status: MuseTaskCompleted, MediaURL: "https://cdn.example/source.mp4",
	})
	media.sourceVideo = &MuseMediaTask{
		ID: videoID, UserID: userID, Kind: StudioKindVideo, Model: MuseModelVideo,
		Status: MuseTaskCompleted,
		MuseConversation: "conv_1", MuseTurn: "turn_1", MuseOutput: "out_1",
	}
}

func TestStudioChainFromVideoValidation(t *testing.T) {
	svc, users, media, store := chainTestService(2)
	ctx := context.Background()
	seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
	cases := []struct {
		name  string
		texts []string
	}{
		{name: "no continuations", texts: []string{}},
		{name: "too many continuations", texts: []string{"a", "b", "c", "d", "e", "f"}},
		{name: "empty continuation", texts: []string{"  "}},
		{name: "continuation over 1000 chars", texts: []string{strings.Repeat("x", 1001)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", tc.texts)
			var req *StudioRequestError
			require.ErrorAs(t, err, &req)
			require.Equal(t, StudioCodeInvalidRequest, req.Code)
			require.Equal(t, 400, req.Status)
		})
	}
	require.Zero(t, users.deducts)
	require.Empty(t, media.bodies)
	require.Empty(t, store.chains)
}

func TestStudioChainFromVideoSourceChecks(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown video is a 404", func(t *testing.T) {
		svc, _, _, _ := chainTestService(2)
		_, err := svc.CreateChainFromVideo(ctx, 7, "vid_missing", []string{"next"})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, StudioCodeNotFound, req.Code)
		require.Equal(t, 404, req.Status)
	})

	t.Run("another user's video is a 404", func(t *testing.T) {
		svc, _, media, store := chainTestService(2)
		seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
		_, err := svc.CreateChainFromVideo(ctx, 8, "vid_src", []string{"next"})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, StudioCodeNotFound, req.Code)
	})

	t.Run("an image cannot be continued", func(t *testing.T) {
		svc, _, _, store := chainTestService(2)
		store.items = append(store.items, &StudioCreation{
			ID: "img_1", UserID: 7, Kind: "image", Status: MuseTaskCompleted,
		})
		_, err := svc.CreateChainFromVideo(ctx, 7, "img_1", []string{"next"})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, StudioCodeInvalidRequest, req.Code)
		require.Equal(t, 400, req.Status)
	})

	t.Run("an unfinished video conflicts", func(t *testing.T) {
		svc, _, _, store := chainTestService(2)
		store.items = append(store.items, &StudioCreation{
			ID: "vid_busy", UserID: 7, Kind: StudioKindVideo, Status: MuseTaskQueued,
		})
		_, err := svc.CreateChainFromVideo(ctx, 7, "vid_busy", []string{"next"})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, 409, req.Status)
		require.Contains(t, req.Message, "not complete")
	})

	t.Run("a video without a triple cannot be continued", func(t *testing.T) {
		svc, _, media, store := chainTestService(2)
		seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
		media.sourceVideo.MuseConversation = ""
		media.sourceVideo.MuseTurn = ""
		media.sourceVideo.MuseOutput = ""
		_, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"next"})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, 409, req.Status)
		require.Contains(t, req.Message, "cannot be continued")
	})

	t.Run("an expired video cannot be continued", func(t *testing.T) {
		svc, _, media, store := chainTestService(2)
		seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
		media.sourceVideo.Status = MuseTaskExpired
		_, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"next"})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, 409, req.Status)
		require.Contains(t, req.Message, "expired")
	})

	t.Run("a missing media task cannot be continued", func(t *testing.T) {
		svc, _, media, store := chainTestService(2)
		seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
		media.sourceVideoErr = errors.New("video not found")
		media.sourceVideo = nil
		_, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"next"})
		var req *StudioRequestError
		require.ErrorAs(t, err, &req)
		require.Equal(t, 409, req.Status)
		require.Contains(t, req.Message, "cannot be continued")
	})
}

func TestStudioChainFromVideoCreatesAwaitingChain(t *testing.T) {
	svc, users, media, store := chainTestService(2)
	ctx := context.Background()
	seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")

	chain, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"the cat jumps down"})
	require.NoError(t, err)
	require.NotEmpty(t, chain.ID)
	require.Equal(t, int64(7), chain.UserID)
	require.Nil(t, chain.CharacterID)
	require.Equal(t, StudioChainStatusAwaitingConfirmation, chain.Status)
	require.Equal(t, 2, chain.TargetSteps)
	require.Equal(t, 0, chain.CurrentIndex)
	require.Len(t, chain.Segments, 2)

	// Segment 0 IS the source video: done, $0, never regenerated.
	source := chain.Segments[0]
	require.Equal(t, "orange cat naps", source.Text)
	require.Equal(t, StudioChainSegmentDone, source.Status)
	require.Equal(t, "vid_src", source.VideoID)
	require.True(t, source.SourceVideo)
	require.Zero(t, source.Cost)
	require.False(t, source.Charged)

	// The continuation is pending; nothing has been generated or charged.
	next := chain.Segments[1]
	require.Equal(t, "the cat jumps down", next.Text)
	require.Equal(t, StudioChainSegmentPending, next.Status)
	require.Empty(t, next.VideoID)
	require.Zero(t, users.deducts)
	require.Zero(t, users.refunds)
	require.Empty(t, media.bodies)
	require.Empty(t, media.extendCalls)
	require.Len(t, store.chains, 1)

	// The public shape carries the source marker so the panel can hide
	// "重新生成本段" for the anchor footage.
	raw, err := json.Marshal(chain.Public())
	require.NoError(t, err)
	require.Contains(t, string(raw), `"source_video":true`)
}

func TestStudioChainFromVideoConfirmExtendsSource(t *testing.T) {
	svc, users, media, store := chainTestService(2)
	ctx := context.Background()
	seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
	chain, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"the cat jumps down"})
	require.NoError(t, err)

	// Confirming starts the continuation as an extend of the source video.
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusActive, chain.Status)
	require.Equal(t, 1, chain.CurrentIndex)
	require.Equal(t, StudioChainSegmentGenerating, chain.Segments[1].Status)
	require.Equal(t, 1, users.deducts)
	require.Len(t, media.extendCalls, 1)
	require.Equal(t, "vid_src", media.extendCalls[0].taskID)
	require.Equal(t, "the cat jumps down", media.extendCalls[0].directive)

	// The continuation completes with an "extended" verdict, then the
	// final confirm completes the chain without a further charge: the
	// source segment itself was never charged.
	completeChainSegment(t, svc, media, chain, "extended")
	require.Equal(t, StudioChainStatusAwaitingConfirmation, chain.Status)
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Equal(t, StudioChainStatusCompleted, chain.Status)
	require.Equal(t, 1, users.deducts)
	require.Zero(t, users.refunds)
}

func TestStudioChainAppendSegment(t *testing.T) {
	svc, users, media, store := chainTestService(2)
	ctx := context.Background()
	seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
	chain, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"the cat jumps down"})
	require.NoError(t, err)

	// Appending while the chain waits for confirmation adds a pending
	// segment and grows the target; nothing is charged yet.
	chain, err = svc.AppendChainSegment(ctx, 7, chain.ID, "the cat walks to the bowl")
	require.NoError(t, err)
	require.Equal(t, 3, chain.TargetSteps)
	require.Len(t, chain.Segments, 3)
	require.Equal(t, "the cat walks to the bowl", chain.Segments[2].Text)
	require.Equal(t, StudioChainSegmentPending, chain.Segments[2].Status)
	require.Zero(t, users.deducts)

	// The appended segment runs after the first continuation: confirm
	// starts segment 1, it completes, confirm starts segment 2.
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	completeChainSegment(t, svc, media, chain, "extended")
	chain, err = svc.ConfirmChain(ctx, 7, chain.ID)
	require.NoError(t, err)
	require.Equal(t, 2, chain.CurrentIndex)
	require.Equal(t, StudioChainSegmentGenerating, chain.Segments[2].Status)
	require.Equal(t, 2, users.deducts)
	require.Len(t, media.extendCalls, 2)
	require.Equal(t, "the cat walks to the bowl", media.extendCalls[1].directive)

	// Appending to a generating chain conflicts: the user has not seen
	// the current segment yet.
	_, err = svc.AppendChainSegment(ctx, 7, chain.ID, "too soon")
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)

	// Empty and over-long text is a 400. Drive the chain back to
	// awaiting first by completing segment 2.
	completeChainSegment(t, svc, media, chain, "extended")
	_, err = svc.AppendChainSegment(ctx, 7, chain.ID, "  ")
	require.ErrorAs(t, err, &req)
	require.Equal(t, 400, req.Status)
	_, err = svc.AppendChainSegment(ctx, 7, chain.ID, strings.Repeat("x", 1001))
	require.ErrorAs(t, err, &req)
	require.Equal(t, 400, req.Status)
}

func TestStudioChainAppendSegmentAtCapConflicts(t *testing.T) {
	svc, _, media, store := chainTestService(2)
	ctx := context.Background()
	seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
	chain, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"a", "b", "c", "d", "e"})
	require.NoError(t, err)
	require.Len(t, chain.Segments, 6)

	_, err = svc.AppendChainSegment(ctx, 7, chain.ID, "one too many")
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)
	require.Contains(t, req.Message, "at most 6 segments")
}

func TestStudioChainRegenerateSourceVideoConflicts(t *testing.T) {
	svc, _, media, store := chainTestService(2)
	ctx := context.Background()
	seedSourceVideo(t, store, media, 7, "vid_src", "orange cat naps")
	chain, err := svc.CreateChainFromVideo(ctx, 7, "vid_src", []string{"the cat jumps down"})
	require.NoError(t, err)

	// Segment 0 is the anchor footage: regenerating it would replace the
	// video the whole chain extends from.
	_, err = svc.RegenerateChainSegment(ctx, 7, chain.ID, 0)
	var req *StudioRequestError
	require.ErrorAs(t, err, &req)
	require.Equal(t, 409, req.Status)
	require.Contains(t, req.Message, "source video cannot be regenerated")
}
