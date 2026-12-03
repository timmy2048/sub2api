package service

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	// studioCharacterMaxExpressions mirrors the frontend cap
	// (STUDIO_CHARACTER_MAX_EXPRESSIONS): six expressions per profile.
	studioCharacterMaxExpressions = 6
	// studioCharacterMaxClothing mirrors the frontend cap
	// (STUDIO_CHARACTER_MAX_CLOTHING): eight outfits per profile.
	studioCharacterMaxClothing = 8
	// studioCharacterMaxCorrections bounds the correction log so one
	// profile cannot grow without limit; the frontend has no cap, so
	// this is generous on purpose.
	studioCharacterMaxCorrections = 100
	// studioCharacterMaxJSONSize bounds the serialized profile; a real
	// profile is a few kilobytes of text.
	studioCharacterMaxJSONSize = 64 * 1024
)

// StudioCharacterViewRef is one attached reference image for a three-view
// angle. The URL is a 12-hour media link; expiresAt is the source
// creation's expires_at, empty when unknown (legacy record).
type StudioCharacterViewRef struct {
	ImageURL  string `json:"imageUrl"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

// StudioCharacterViews holds the three separately generated angles. Never
// a combined three-panel sheet.
type StudioCharacterViews struct {
	Front        StudioCharacterViewRef `json:"front"`
	ThreeQuarter StudioCharacterViewRef `json:"threeQuarter"`
	Rear         StudioCharacterViewRef `json:"rear"`
}

// StudioCharacterCorrection is one entry of the feedback log: what drifted
// and what to change next time.
type StudioCharacterCorrection struct {
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

// StudioCharacter is one Creation Center character profile. The JSON shape
// is the frontend's StudioCharacterProfile, field for field, so the API
// speaks the same object the editor already builds. Only the text profile
// is stored; reference images are 12-hour media links that expire and are
// re-linked, never re-signed here.
type StudioCharacter struct {
	ID              string                      `json:"id"`
	Name            string                      `json:"name"`
	AgeRange        string                      `json:"ageRange"`
	Build           string                      `json:"build"`
	Face            string                      `json:"face"`
	Hair            string                      `json:"hair"`
	Marks           string                      `json:"marks"`
	Skin            string                      `json:"skin"`
	Wardrobe        string                      `json:"wardrobe"`
	Locked          string                      `json:"locked"`
	Free            string                      `json:"free"`
	Expressions     []string                    `json:"expressions"`
	Clothing        []string                    `json:"clothing"`
	CanonImageURL   string                      `json:"canonImageUrl"`
	CanonCreationID string                      `json:"canonCreationId"`
	CanonExpiresAt  string                      `json:"canonExpiresAt"`
	Views           StudioCharacterViews        `json:"views"`
	Corrections     []StudioCharacterCorrection `json:"corrections"`
	CreatedAt       string                      `json:"createdAt"`
	UpdatedAt       string                      `json:"updatedAt"`
}

func cleanStudioCharacterLines(values []string, max int) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// NormalizeStudioCharacter validates a profile the way the frontend's
// parseStudioCharacter does: id and a non-empty name are required,
// expressions cap at 6, clothing at 8, only the three known view slots
// survive, and unknown fields never reach storage (encoding/json drops
// them on decode). It returns a StudioRequestError with status 400 when
// the profile is unusable.
func NormalizeStudioCharacter(item *StudioCharacter) (*StudioCharacter, error) {
	invalid := func(message string) (*StudioCharacter, error) {
		return nil, &StudioRequestError{Status: http.StatusBadRequest, Code: StudioCodeInvalidRequest, Message: message}
	}
	if item == nil {
		return invalid("character profile is required")
	}
	item.ID = strings.TrimSpace(item.ID)
	if item.ID == "" || len(item.ID) > 128 {
		return invalid("character id is required")
	}
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" || len(item.Name) > 200 {
		return invalid("character name is required")
	}
	item.AgeRange = strings.TrimSpace(item.AgeRange)
	item.Build = strings.TrimSpace(item.Build)
	item.Face = strings.TrimSpace(item.Face)
	item.Hair = strings.TrimSpace(item.Hair)
	item.Marks = strings.TrimSpace(item.Marks)
	item.Skin = strings.TrimSpace(item.Skin)
	item.Wardrobe = strings.TrimSpace(item.Wardrobe)
	item.Locked = strings.TrimSpace(item.Locked)
	item.Free = strings.TrimSpace(item.Free)
	item.Expressions = cleanStudioCharacterLines(item.Expressions, studioCharacterMaxExpressions)
	item.Clothing = cleanStudioCharacterLines(item.Clothing, studioCharacterMaxClothing)
	item.CanonImageURL = strings.TrimSpace(item.CanonImageURL)
	item.CanonCreationID = strings.TrimSpace(item.CanonCreationID)
	item.CanonExpiresAt = strings.TrimSpace(item.CanonExpiresAt)
	item.Views.Front.ImageURL = strings.TrimSpace(item.Views.Front.ImageURL)
	item.Views.Front.ExpiresAt = strings.TrimSpace(item.Views.Front.ExpiresAt)
	item.Views.ThreeQuarter.ImageURL = strings.TrimSpace(item.Views.ThreeQuarter.ImageURL)
	item.Views.ThreeQuarter.ExpiresAt = strings.TrimSpace(item.Views.ThreeQuarter.ExpiresAt)
	item.Views.Rear.ImageURL = strings.TrimSpace(item.Views.Rear.ImageURL)
	item.Views.Rear.ExpiresAt = strings.TrimSpace(item.Views.Rear.ExpiresAt)
	corrections := make([]StudioCharacterCorrection, 0, len(item.Corrections))
	for _, correction := range item.Corrections {
		if text := strings.TrimSpace(correction.Text); text != "" {
			corrections = append(corrections, StudioCharacterCorrection{
				Text:      text,
				CreatedAt: strings.TrimSpace(correction.CreatedAt),
			})
		}
	}
	if len(corrections) > studioCharacterMaxCorrections {
		corrections = corrections[:studioCharacterMaxCorrections]
	}
	item.Corrections = corrections
	if item.Expressions == nil {
		item.Expressions = []string{}
	}
	if item.Clothing == nil {
		item.Clothing = []string{}
	}
	if item.Corrections == nil {
		item.Corrections = []StudioCharacterCorrection{}
	}
	return item, nil
}

func studioCharacterTimestamp(now time.Time) string {
	return now.UTC().Format(time.RFC3339Nano)
}

// ListCharacters returns the caller's own profiles, most recently updated
// first. Rows are always scoped by user_id; a user never sees another
// user's profiles.
func (s *StudioService) ListCharacters(ctx context.Context, userID int64) ([]*StudioCharacter, error) {
	if s == nil || s.store == nil {
		return nil, &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	return s.store.ListCharacters(ctx, userID)
}

// CreateCharacter stores a new profile for the caller. The id must not
// already exist for this user; re-saving an existing profile is an update,
// not a create.
func (s *StudioService) CreateCharacter(ctx context.Context, userID int64, item *StudioCharacter) (*StudioCharacter, error) {
	if s == nil || s.store == nil {
		return nil, &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	normalized, err := NormalizeStudioCharacter(item)
	if err != nil {
		return nil, err
	}
	if err := studioCharacterJSONSize(normalized); err != nil {
		return nil, err
	}
	existing, err := s.store.GetCharacter(ctx, userID, normalized.ID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, &StudioRequestError{Status: http.StatusConflict, Code: StudioCodeInvalidRequest, Message: "character already exists"}
	}
	now := studioCharacterTimestamp(s.now())
	normalized.CreatedAt = now
	normalized.UpdatedAt = now
	if err := s.store.UpsertCharacter(ctx, userID, normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

// UpdateCharacter replaces the caller's profile with this id. The id in
// the path is authoritative: a mismatched id in the body is ignored. The
// original created_at is kept; updated_at is stamped now.
func (s *StudioService) UpdateCharacter(ctx context.Context, userID int64, id string, item *StudioCharacter) (*StudioCharacter, error) {
	if s == nil || s.store == nil {
		return nil, &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	if strings.TrimSpace(id) == "" {
		return nil, &StudioRequestError{Status: http.StatusBadRequest, Code: StudioCodeInvalidRequest, Message: "character id is required"}
	}
	normalized, err := NormalizeStudioCharacter(item)
	if err != nil {
		return nil, err
	}
	if err := studioCharacterJSONSize(normalized); err != nil {
		return nil, err
	}
	normalized.ID = strings.TrimSpace(id)
	existing, err := s.store.GetCharacter(ctx, userID, normalized.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "character not found"}
	}
	normalized.CreatedAt = existing.CreatedAt
	normalized.UpdatedAt = studioCharacterTimestamp(s.now())
	if err := s.store.UpsertCharacter(ctx, userID, normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

// DeleteCharacter removes the caller's profile. Deleting a profile that
// does not exist (or belongs to someone else) is a 404, never a success.
func (s *StudioService) DeleteCharacter(ctx context.Context, userID int64, id string) error {
	if s == nil || s.store == nil {
		return &StudioRequestError{Status: http.StatusServiceUnavailable, Code: StudioCodeInvalidRequest, Message: "Creation Center is unavailable"}
	}
	if strings.TrimSpace(id) == "" {
		return &StudioRequestError{Status: http.StatusBadRequest, Code: StudioCodeInvalidRequest, Message: "character id is required"}
	}
	deleted, err := s.store.DeleteCharacter(ctx, userID, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if !deleted {
		return &StudioRequestError{Status: http.StatusNotFound, Code: StudioCodeNotFound, Message: "character not found"}
	}
	return nil
}

// studioCharacterJSONSize guards the serialized profile before it is
// written; a real profile is a few kilobytes of text.
func studioCharacterJSONSize(item *StudioCharacter) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	if len(raw) > studioCharacterMaxJSONSize {
		return &StudioRequestError{Status: http.StatusBadRequest, Code: StudioCodeInvalidRequest, Message: "character profile is too large"}
	}
	return nil
}
