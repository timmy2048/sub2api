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
