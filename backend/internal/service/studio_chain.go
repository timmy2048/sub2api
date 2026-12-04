package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// StudioChainMaxSegments is the engine's chain cap: a chain holds at
	// most 6 segments (segment 1 plus at most 5 extends).
	StudioChainMaxSegments = 6
	// StudioChainMaxDirectiveChars caps one segment's text. The engine
	// enforces the same 1000-char cap on the extend directive.
	StudioChainMaxDirectiveChars = 1000
	// StudioChainMaxPromptChars caps the assembled segment-1 prompt
	// (character identity block + segment text).
	StudioChainMaxPromptChars = 2000

	StudioChainStatusActive               = "active"
	StudioChainStatusAwaitingConfirmation = "awaiting_confirmation"
	StudioChainStatusCompleted            = "completed"
	StudioChainStatusFailed               = "failed"
	StudioChainStatusStopped              = "stopped"

	StudioChainSegmentPending               = "pending"
	StudioChainSegmentGenerating            = "generating"
	StudioChainSegmentAwaitingConfirmation  = "awaiting_confirmation"
	StudioChainSegmentDone                  = "done"
	StudioChainSegmentFailed                = "failed"
)

// StudioChainSegment is one step of a long-form chain. Cost / Charged /
// Refunded / RequestID / Verdict are internal bookkeeping persisted in the
// segments JSONB; the public shape (StudioChainSegmentPublic) exposes only
// index, text, status, video_id, and error — plus SourceVideo, so the
// frontend knows segment 0 is the anchor footage, not a generation.
type StudioChainSegment struct {
	Index    int     `json:"index"`
	Text     string  `json:"text"`
	Status   string  `json:"status"`
	VideoID  string  `json:"video_id"`
	Error    string  `json:"error"`
	// SourceVideo marks segment 0 of a chain created from an existing
	// video (from-video merge): the footage already exists, costs $0,
	// and must never be regenerated. Rides the segments JSONB, so no
	// migration; rows written before the merge simply lack the flag.
	SourceVideo bool   `json:"source_video,omitempty"`
	Verdict     string `json:"verdict,omitempty"`
	Cost        float64 `json:"cost,omitempty"`
	Charged     bool   `json:"charged,omitempty"`
	Refunded    bool   `json:"refunded,omitempty"`
	RequestID   string `json:"request_id,omitempty"`
}

// StudioChainSegmentPublic is the segment shape the frontend codes against.
type StudioChainSegmentPublic struct {
	Index       int     `json:"index"`
	Text        string  `json:"text"`
	Status      string  `json:"status"`
	VideoID     *string `json:"video_id"`
	Error       *string `json:"error"`
	SourceVideo bool    `json:"source_video,omitempty"`
}

// StudioChain is one long-form video chain: an ordered list of segments
// generated one at a time, each confirmed by the user before the next
// starts (step-by-step confirmation mode).
type StudioChain struct {
	ID           string
	UserID       int64
	CharacterID  *string
	Segments     []*StudioChainSegment
	CurrentIndex int
	TargetSteps  int
	Status       string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// StudioChainPublic is the chain shape the frontend codes against.
type StudioChainPublic struct {
	ID           string                      `json:"id"`
	UserID       int64                       `json:"user_id"`
	CharacterID  *string                     `json:"character_id"`
	Status       string                      `json:"status"`
	Segments     []StudioChainSegmentPublic  `json:"segments"`
	CurrentIndex int                         `json:"current_index"`
	TargetSteps  int                         `json:"target_steps"`
	CreatedAt    time.Time                   `json:"created_at"`
	UpdatedAt    time.Time                   `json:"updated_at"`
}

// Public renders the chain in the API shape. Empty video ids and errors
// become JSON null, matching the contract.
func (c *StudioChain) Public() StudioChainPublic {
	if c == nil {
		return StudioChainPublic{}
	}
	segments := make([]StudioChainSegmentPublic, 0, len(c.Segments))
	for _, segment := range c.Segments {
		if segment == nil {
			continue
		}
		var videoID, errText *string
		if segment.VideoID != "" {
			value := segment.VideoID
			videoID = &value
		}
		if segment.Error != "" {
			value := segment.Error
			errText = &value
		}
		segments = append(segments, StudioChainSegmentPublic{
			Index: segment.Index, Text: segment.Text, Status: segment.Status,
			VideoID: videoID, Error: errText, SourceVideo: segment.SourceVideo,
		})
	}
	return StudioChainPublic{
		ID: c.ID, UserID: c.UserID, CharacterID: c.CharacterID, Status: c.Status,
		Segments: segments, CurrentIndex: c.CurrentIndex, TargetSteps: c.TargetSteps,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// cleanChainSegmentTexts trims and validates a segment-text list: between
// 1 and max entries, each non-empty and at most 1000 runes. `label` names
// the list in the error ("a chain" for a fresh chain, "a continuation"
// for from-video segments).
func cleanChainSegmentTexts(texts []string, max int, label string) ([]string, error) {
	if len(texts) < 1 || len(texts) > max {
		return nil, studioInvalid(fmt.Sprintf("%s needs 1 to %d segments", label, max))
	}
	cleaned := make([]string, 0, len(texts))
	for _, text := range texts {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return nil, studioInvalid("segment text is required")
		}
		if utf8.RuneCountInString(trimmed) > StudioChainMaxDirectiveChars {
			return nil, studioInvalid("segment text must be at most 1000 characters")
		}
		cleaned = append(cleaned, trimmed)
	}
	return cleaned, nil
}

// CreateChain validates the segment list, charges for segment 1, and
// starts it immediately. The chain is created even when segment 1 fails
// to start: the failure is recorded on the segment and the chain (status
// failed, charge refunded), mirroring how CreateVideo returns a failed
// creation instead of an error.
func (s *StudioService) CreateChain(ctx context.Context, userID int64, characterID *string, texts []string) (*StudioChain, error) {
	if s == nil || s.store == nil {
		return nil, &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	cleaned, err := cleanChainSegmentTexts(texts, StudioChainMaxSegments, "a chain")
	if err != nil {
		return nil, err
	}
	var character *StudioCharacter
	if characterID != nil && strings.TrimSpace(*characterID) != "" {
		id := strings.TrimSpace(*characterID)
		characterID = &id
		found, err := s.store.GetCharacter(ctx, userID, id)
		if err != nil {
			return nil, err
		}
		if found == nil {
			return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "character not found"}
		}
		character = found
	} else {
		characterID = nil
	}
	price := s.price(ctx, MuseModelVideo)
	if err := s.charge(ctx, userID, price); err != nil {
		return nil, err
	}
	now := s.now()
	chain := &StudioChain{
		ID: newMuseID("chn_"), UserID: userID, CharacterID: characterID,
		TargetSteps: len(cleaned), Status: StudioChainStatusActive, CurrentIndex: 0,
		CreatedAt: now, UpdatedAt: now,
	}
	chain.Segments = make([]*StudioChainSegment, 0, len(cleaned))
	for i, text := range cleaned {
		status := StudioChainSegmentPending
		if i == 0 {
			status = StudioChainSegmentGenerating
		}
		chain.Segments = append(chain.Segments, &StudioChainSegment{Index: i, Text: text, Status: status})
	}
	if err := s.store.CreateChain(ctx, chain); err != nil {
		s.refund(ctx, userID, price)
		return nil, err
	}
	// Segment 1 is charged already; startChainSegment only submits it.
	// On failure it marks the segment and the chain failed and refunds.
	_ = s.startChainSegment(ctx, chain, character, 0, price)
	return chain, nil
}

// CreateChainFromVideo starts a chain from one of the caller's finished
// videos (the from-video merge): segment 0 IS that video — done, $0,
// never regenerated — and the caller supplies 1–5 continuation segments.
// The chain lands in awaiting_confirmation; confirming starts the first
// continuation as an extend of the source video, on the existing
// ConfirmChain path. CharacterID stays empty: the character, if any,
// already shaped segment 0 when that video was made.
//
// The source must be the caller's completed video whose media task still
// carries the engine triple (conversation/turn/output): without it the
// engine cannot extend, so the chain is refused up front with a plain
// 409 instead of a chain that can never continue. No migration: the
// source marker rides the segments JSONB.
func (s *StudioService) CreateChainFromVideo(ctx context.Context, userID int64, videoID string, texts []string) (*StudioChain, error) {
	if s == nil || s.store == nil {
		return nil, &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	videoID = strings.TrimSpace(videoID)
	if videoID == "" {
		return nil, studioInvalid("video id is required")
	}
	cleaned, err := cleanChainSegmentTexts(texts, StudioChainMaxSegments-1, "a continuation")
	if err != nil {
		return nil, err
	}
	creation, err := s.store.GetByUser(ctx, userID, videoID)
	if err != nil {
		return nil, err
	}
	if creation == nil {
		return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "video not found"}
	}
	if creation.Kind != StudioKindVideo {
		return nil, studioInvalid("only a video can be continued")
	}
	if creation.Status != MuseTaskCompleted {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "the video is not complete yet"}
	}
	task, err := s.media.GetStudioVideo(ctx, userID, videoID)
	if err != nil || task == nil {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "this video cannot be continued"}
	}
	if task.Status == MuseTaskExpired {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "this video has expired"}
	}
	if task.Status != MuseTaskCompleted {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "the video is not complete yet"}
	}
	if strings.TrimSpace(task.MuseConversation) == "" || strings.TrimSpace(task.MuseTurn) == "" || strings.TrimSpace(task.MuseOutput) == "" {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "this video cannot be continued: no continuation data was recorded"}
	}
	now := s.now()
	chain := &StudioChain{
		ID: newMuseID("chn_"), UserID: userID, CharacterID: nil,
		TargetSteps: 1 + len(cleaned), Status: StudioChainStatusAwaitingConfirmation, CurrentIndex: 0,
		CreatedAt: now, UpdatedAt: now,
	}
	chain.Segments = make([]*StudioChainSegment, 0, 1+len(cleaned))
	chain.Segments = append(chain.Segments, &StudioChainSegment{
		Index: 0, Text: creation.Prompt, Status: StudioChainSegmentDone,
		VideoID: videoID, SourceVideo: true,
	})
	for i, text := range cleaned {
		chain.Segments = append(chain.Segments, &StudioChainSegment{Index: i + 1, Text: text, Status: StudioChainSegmentPending})
	}
	if err := s.store.CreateChain(ctx, chain); err != nil {
		return nil, err
	}
	return chain, nil
}

// AppendChainSegment adds one pending segment to a chain that is waiting
// for the user to decide on its current segment — the one-segment-at-a-time
// writing the merged panel does ("满意，继续拍下一段"). The 6-segment cap
// counts the source/first segment too, so a chain can grow to at most 6
// segments in total. Appending charges nothing; the confirm that starts
// the segment charges $0.15 as usual.
func (s *StudioService) AppendChainSegment(ctx context.Context, userID int64, id string, text string) (*StudioChain, error) {
	chain, err := s.getChainOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if chain.Status != StudioChainStatusAwaitingConfirmation {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "segments can only be added while the chain is waiting for confirmation"}
	}
	if len(chain.Segments) >= StudioChainMaxSegments {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "a chain holds at most 6 segments"}
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, studioInvalid("segment text is required")
	}
	if utf8.RuneCountInString(trimmed) > StudioChainMaxDirectiveChars {
		return nil, studioInvalid("segment text must be at most 1000 characters")
	}
	chain.Segments = append(chain.Segments, &StudioChainSegment{
		Index: len(chain.Segments), Text: trimmed, Status: StudioChainSegmentPending,
	})
	chain.TargetSteps = len(chain.Segments)
	chain.UpdatedAt = s.now()
	if err := s.store.UpdateChain(ctx, chain); err != nil {
		return nil, err
	}
	return chain, nil
}

// ListChains returns the caller's chains, newest first. A chain whose
// current segment is still generating gets one best-effort refresh, the
// same refresh-on-read the creations list does.
func (s *StudioService) ListChains(ctx context.Context, userID int64) ([]*StudioChain, error) {
	if s == nil || s.store == nil {
		return nil, &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	chains, err := s.store.ListChainsByUser(ctx, userID, 100, 0)
	if err != nil {
		return nil, err
	}
	for _, chain := range chains {
		if chain != nil && chain.Status == StudioChainStatusActive {
			s.refreshChainSegment(ctx, chain)
		}
	}
	return chains, nil
}

// GetChain returns one chain owned by the caller, refreshing its current
// segment best-effort. Another user's id is a 404, never a leak.
func (s *StudioService) GetChain(ctx context.Context, userID int64, id string) (*StudioChain, error) {
	chain, err := s.getChainOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	s.refreshChainSegment(ctx, chain)
	return chain, nil
}

// ConfirmChain marks the current segment confirmed and starts the next
// one. It 409s unless the chain is awaiting confirmation. Confirming the
// last segment completes the chain; the final segment's video is the
// cumulative film.
func (s *StudioService) ConfirmChain(ctx context.Context, userID int64, id string) (*StudioChain, error) {
	chain, err := s.getChainOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	// A segment that just finished upstream may not have been observed
	// yet; refresh once so a confirm right after completion works.
	s.refreshChainSegment(ctx, chain)
	if chain.Status != StudioChainStatusAwaitingConfirmation {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "the current segment is not awaiting confirmation"}
	}
	if chain.CurrentIndex >= len(chain.Segments)-1 {
		chain.Status = StudioChainStatusCompleted
		chain.UpdatedAt = s.now()
		_ = s.store.UpdateChain(ctx, chain)
		return chain, nil
	}
	chain.CurrentIndex++
	chain.Status = StudioChainStatusActive
	chain.UpdatedAt = s.now()
	character, _ := s.chainCharacter(ctx, chain)
	price := s.price(ctx, MuseModelVideo)
	if err := s.charge(ctx, userID, price); err != nil {
		return nil, err
	}
	_ = s.startChainSegment(ctx, chain, character, chain.CurrentIndex, price)
	return chain, nil
}

// RegenerateChainSegment re-runs one finished segment as a new attempt and
// charges again. Only a done, failed, or awaiting-confirmation segment can
// be re-run. Segments after the re-run one were extended from the old
// footage, so they reset to pending: the chain continues from the new
// attempt.
func (s *StudioService) RegenerateChainSegment(ctx context.Context, userID int64, id string, index int) (*StudioChain, error) {
	chain, err := s.getChainOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(chain.Segments) {
		return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "segment not found"}
	}
	segment := chain.Segments[index]
	// A from-video chain's segment 0 is the source footage, not a
	// generation: it costs $0, and re-running it would replace the anchor
	// the whole chain extends from. (Old chains have no source segment,
	// so their segment 0 still regenerates as before.)
	if index == 0 && segment.SourceVideo {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "the source video cannot be regenerated"}
	}
	switch segment.Status {
	case StudioChainSegmentDone, StudioChainSegmentFailed, StudioChainSegmentAwaitingConfirmation:
	default:
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "only a finished segment can be regenerated"}
	}
	if index > 0 {
		previous := chain.Segments[index-1]
		if previous.Status != StudioChainSegmentDone || previous.VideoID == "" {
			return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "the previous segment must be complete before regenerating this one"}
		}
	}
	for j := index + 1; j < len(chain.Segments); j++ {
		chain.Segments[j].Status = StudioChainSegmentPending
		chain.Segments[j].VideoID = ""
		chain.Segments[j].Error = ""
		chain.Segments[j].Verdict = ""
	}
	chain.CurrentIndex = index
	chain.Status = StudioChainStatusActive
	chain.UpdatedAt = s.now()
	character, _ := s.chainCharacter(ctx, chain)
	price := s.price(ctx, MuseModelVideo)
	if err := s.charge(ctx, userID, price); err != nil {
		return nil, err
	}
	_ = s.startChainSegment(ctx, chain, character, index, price)
	return chain, nil
}

// StopChain stops a chain. A completed or already-stopped chain 409s;
// anything still running stops where it is. Segments already done keep
// their videos.
func (s *StudioService) StopChain(ctx context.Context, userID int64, id string) (*StudioChain, error) {
	chain, err := s.getChainOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	switch chain.Status {
	case StudioChainStatusCompleted, StudioChainStatusStopped:
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "the chain is already " + chain.Status}
	}
	chain.Status = StudioChainStatusStopped
	chain.UpdatedAt = s.now()
	_ = s.store.UpdateChain(ctx, chain)
	return chain, nil
}

// syncPendingChains refreshes every active chain's generating segment once.
// It runs on the same 30s tick as syncPendingVideos, so a chain keeps
// moving even when the user has left the page.
func (s *StudioService) syncPendingChains(ctx context.Context) {
	if s == nil || s.store == nil {
		return
	}
	chains, err := s.store.ListActiveChains(ctx, studioSyncBatch)
	if err != nil || len(chains) == 0 {
		return
	}
	for _, chain := range chains {
		if chain == nil {
			continue
		}
		refreshCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		s.refreshChainSegment(refreshCtx, chain)
		cancel()
	}
}

// refreshChainSegment observes one generating segment's upstream task and
// applies the outcome. It only ever moves a segment out of "generating",
// so usage is recorded and refunds fire exactly once per attempt.
func (s *StudioService) refreshChainSegment(ctx context.Context, chain *StudioChain) {
	if chain == nil || chain.Status != StudioChainStatusActive {
		return
	}
	if chain.CurrentIndex < 0 || chain.CurrentIndex >= len(chain.Segments) {
		return
	}
	segment := chain.Segments[chain.CurrentIndex]
	if segment == nil || segment.Status != StudioChainSegmentGenerating || segment.VideoID == "" {
		return
	}
	task, err := s.media.RefreshStudioVideo(ctx, chain.UserID, segment.VideoID)
	if err != nil || task == nil {
		return
	}
	switch task.Status {
	case MuseTaskCompleted:
		verdict := task.AttributionVerdict
		segment.Verdict = verdict
		// Segment 1 is a plain video and carries no verdict; a chained
		// segment must come back "extended" to count.
		if chain.CurrentIndex == 0 || verdict == "" || verdict == "extended" {
			segment.Status = StudioChainSegmentDone
			chain.Status = StudioChainStatusAwaitingConfirmation
			chain.UpdatedAt = s.now()
			if err := s.store.UpdateChain(ctx, chain); err != nil {
				return
			}
			// First completion: record the charged segment in the main
			// usage pipeline, exactly like a completed studio video.
			s.recordUsage(ctx, chain.UserID, task.AccountID, MuseModelVideo, StudioKindVideo, segment.Cost, segment.RequestID, 0, 1, "")
			// And file the segment in 我的作品, so the chain panel's
			// video lookup (by video id) finds it and the user can open
			// the segment like any other studio video.
			s.recordChainSegmentCreation(ctx, chain, segment, task)
		} else {
			s.failChainSegment(ctx, chain, segment, chainAttributionError(verdict))
		}
	case MuseTaskFailed:
		message := strings.TrimSpace(task.Error)
		if message == "" {
			message = "video generation failed"
		}
		s.failChainSegment(ctx, chain, segment, message)
	default:
		// Still queued or in progress: leave the state alone.
	}
}

// recordChainSegmentCreation files a completed chain segment in 我的作品,
// mirroring the row the normal CreateVideo path writes at generation start
// (and refreshVideo completes). Chain segments bypass that path — they call
// the media engine directly — so without this the panel's video lookup (by
// video id) never finds the segment: no preview cover renders and the video
// never appears in 我的作品, even though the footage exists.
//
// The write is best-effort and idempotent, and must never break completion:
// a second refresh of the same completion (background ticker racing the
// read-path refresh) finds the row by video id and updates it in place
// instead of creating a second one. The frontend RefreshVideo sync only
// ever updates the row it finds, so it cannot duplicate this row either.
// Usage is recorded separately by the caller; this row never triggers a
// second usage record (refreshVideo returns early for terminal rows).
func (s *StudioService) recordChainSegmentCreation(ctx context.Context, chain *StudioChain, segment *StudioChainSegment, task *MuseMediaTask) {
	if s == nil || s.store == nil || chain == nil || segment == nil || task == nil || task.ID == "" {
		return
	}
	now := s.now()
	expires := task.ExpiresAt
	if expires == nil {
		e := now.Add(time.Duration(s.retention(ctx)) * time.Hour)
		expires = &e
	}
	// The delivered clip's own length when the engine reported it (an
	// extend returns the cumulative film); otherwise the requested length.
	duration := museVideoDurationDefault
	if task.DurationMS > 0 {
		duration = int(task.DurationMS / 1000)
	}
	existing, err := s.store.GetByUser(ctx, chain.UserID, task.ID)
	if err != nil {
		return
	}
	if existing != nil {
		existing.Status = MuseTaskCompleted
		existing.MediaURL = task.PublicURL
		existing.R2Key = task.R2Key
		existing.ErrorMessage = ""
		existing.Charged = segment.Charged
		existing.Refunded = segment.Refunded
		existing.ExpiresAt = expires
		existing.UpdatedAt = now
		_ = s.store.Update(ctx, existing)
		return
	}
	item := &StudioCreation{
		ID: task.ID, UserID: chain.UserID, Kind: StudioKindVideo, Mode: StudioModeGenerate,
		Prompt: segment.Text, Model: MuseModelVideo, AspectRatio: "16:9",
		Duration: duration, Status: MuseTaskCompleted,
		MediaURL: task.PublicURL, R2Key: task.R2Key, Cost: segment.Cost,
		MuseTaskID: task.ID, RequestID: segment.RequestID,
		Charged: segment.Charged, Refunded: segment.Refunded,
		ExpiresAt: expires, CreatedAt: now, UpdatedAt: now,
	}
	_ = s.store.Create(ctx, item)
}

// failChainSegment fails one segment, refunds its charge, and stops the
// chain: no later segment can extend failed footage.
func (s *StudioService) failChainSegment(ctx context.Context, chain *StudioChain, segment *StudioChainSegment, message string) {
	segment.Status = StudioChainSegmentFailed
	segment.Error = message
	chain.Status = StudioChainStatusFailed
	chain.UpdatedAt = s.now()
	s.refundChainSegment(ctx, chain.UserID, segment)
	_ = s.store.UpdateChain(ctx, chain)
}

// refundChainSegment refunds one charged segment attempt, once. The media
// task itself was never charged at the media layer (chain segments go
// through CreateStudioVideo / ExtendStudioVideo with charge disabled), so
// the media-level refund is a no-op and this is the only refund.
func (s *StudioService) refundChainSegment(ctx context.Context, userID int64, segment *StudioChainSegment) {
	if segment == nil || !segment.Charged || segment.Refunded {
		return
	}
	s.refund(ctx, userID, segment.Cost)
	segment.Refunded = true
}

// startChainSegment submits one segment attempt. Segment 1 is a normal
// video generation (fresh thread — this is what creates the triple).
// Segments 2+ extend the previous segment's upstream task with the
// segment text as the directive; the engine's template supplies the rest.
// The caller has already charged for this attempt. On failure the segment
// and the chain fail and the charge is refunded.
func (s *StudioService) startChainSegment(ctx context.Context, chain *StudioChain, character *StudioCharacter, index int, price float64) error {
	segment := chain.Segments[index]
	segment.Status = StudioChainSegmentGenerating
	segment.Error = ""
	segment.VideoID = ""
	segment.Verdict = ""
	segment.RequestID = newMuseID("req_")
	segment.Cost = price
	segment.Charged = price > 0
	segment.Refunded = false
	var task *MuseMediaTask
	var err error
	if index == 0 {
		prompt := buildChainSegmentPrompt(character, segment.Text)
		body := map[string]any{
			"prompt": prompt, "model": MuseModelVideo,
			"duration": museVideoDurationDefault, "aspect_ratio": "16:9",
			"studio_request_id": segment.RequestID,
		}
		task, err = s.media.CreateStudioVideo(ctx, chain.UserID, body, price)
	} else {
		previous := chain.Segments[index-1]
		if previous.Status != StudioChainSegmentDone || previous.VideoID == "" {
			err = errors.New("previous segment is not complete")
		} else {
			task, err = s.media.ExtendStudioVideo(ctx, chain.UserID, previous.VideoID, segment.Text, price)
		}
	}
	if err != nil {
		segment.Status = StudioChainSegmentFailed
		segment.Error = chainSegmentError(err)
		chain.Status = StudioChainStatusFailed
		chain.UpdatedAt = s.now()
		s.refundChainSegment(ctx, chain.UserID, segment)
		_ = s.store.UpdateChain(ctx, chain)
		return err
	}
	segment.VideoID = task.ID
	chain.UpdatedAt = s.now()
	_ = s.store.UpdateChain(ctx, chain)
	return nil
}

// chainSegmentError turns a start failure into a user-facing segment error.
// A 409 from the engine means the source cannot be extended at all (not
// completed, no triple recorded, chain at 6 steps, serving account gone);
// the engine's message already says which, so it is kept verbatim.
func chainSegmentError(err error) string {
	var apiErr *museAPIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict {
		return "cannot extend the previous segment: " + publicMediaMessage(apiErr.Message)
	}
	return publicMediaMessage(err.Error())
}

// chainAttributionError turns a non-extended verdict into a segment error.
// The attempt is refunded: the user paid for continued footage and got
// none they can trust as the cumulative film.
func chainAttributionError(verdict string) string {
	switch verdict {
	case "not_extended":
		return "the extension did not continue the film (no new footage was produced)"
	case "ambiguous":
		return "the extension produced more than one new clip, so it cannot be trusted as the cumulative film"
	default:
		return "the extension did not continue the film (verdict: " + verdict + ")"
	}
}

func (s *StudioService) getChainOwned(ctx context.Context, userID int64, id string) (*StudioChain, error) {
	if s == nil || s.store == nil {
		return nil, &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	chain, err := s.store.GetChainByUser(ctx, userID, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if chain == nil || chain.UserID != userID {
		return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "chain not found"}
	}
	return chain, nil
}

// chainCharacter loads the chain's character profile for prompt assembly.
// A profile deleted after the chain was created is not fatal: the segment
// just generates without the identity block.
func (s *StudioService) chainCharacter(ctx context.Context, chain *StudioChain) (*StudioCharacter, error) {
	if chain == nil || chain.CharacterID == nil || strings.TrimSpace(*chain.CharacterID) == "" {
		return nil, nil
	}
	character, err := s.store.GetCharacter(ctx, chain.UserID, strings.TrimSpace(*chain.CharacterID))
	if err != nil {
		return nil, err
	}
	return character, nil
}

// buildChainSegmentPrompt assembles the segment-1 prompt: the character
// identity block (when a character is set) plus the segment text. The
// segment text is never truncated; if the identity block would push the
// prompt past 2000 chars, the block is trimmed to fit.
func buildChainSegmentPrompt(character *StudioCharacter, text string) string {
	text = strings.TrimSpace(text)
	if character == nil {
		return truncateRunes(text, StudioChainMaxPromptChars)
	}
	var parts []string
	add := func(label, value string) {
		// Empty values are skipped entirely: appending "." to an empty
		// value would leave stray "Age ." / "Face: ." fragments in the
		// prompt, so the "." is added here, only for real values.
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			parts = append(parts, label+trimmed+".")
		}
	}
	if name := strings.TrimSpace(character.Name); name != "" {
		parts = append(parts, "Character: "+name+".")
	}
	add("Age ", character.AgeRange)
	add("Build: ", character.Build)
	add("Face: ", character.Face)
	add("Hair: ", character.Hair)
	add("Marks: ", character.Marks)
	add("Skin: ", character.Skin)
	add("Wearing: ", character.Wardrobe)
	add("Always: ", character.Locked)
	add("Never: ", character.Free)
	block := strings.Join(parts, " ")
	if block == "" {
		return truncateRunes(text, StudioChainMaxPromptChars)
	}
	combined := block + "\n\n" + text
	if utf8.RuneCountInString(combined) <= StudioChainMaxPromptChars {
		return combined
	}
	room := StudioChainMaxPromptChars - utf8.RuneCountInString(text) - 2
	if room <= 0 {
		return truncateRunes(text, StudioChainMaxPromptChars)
	}
	return truncateRunes(block, room) + "\n\n" + text
}

func truncateRunes(value string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
