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
	// studioCharacterMaxJSONSize bounds the serialized profile; a real
	// profile is a few kilobytes of text.
	studioCharacterMaxJSONSize = 64 * 1024
)

// StudioCharacter is one Creation Center character profile. The JSON shape
// is the frontend's StudioCharacterProfile, field for field, so the API
// speaks the same object the editor already builds. A profile is a name,
// one reference image and the feature items: filled means "change this
// aspect to the written value", empty means "keep it as in the reference
// image". There is no canon slot, no LOCKED / FREE and no correction log
// any more — the reference image is just the reference image, shared by
// image and video generation, and the prompt carries the change / keep
// instructions each time. Only the text profile is stored; reference
// images are 12-hour media links that expire and are re-linked, never
// re-signed here.
type StudioCharacter struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	AgeRange            string   `json:"ageRange"`
	Build               string   `json:"build"`
	Face                string   `json:"face"`
	Hair                string   `json:"hair"`
	Marks               string   `json:"marks"`
	Skin                string   `json:"skin"`
	Wardrobe            string   `json:"wardrobe"`
	Expressions         []string `json:"expressions"`
	Clothing            []string `json:"clothing"`
	ReferenceImageURL   string   `json:"referenceImageUrl"`
	ReferenceCreationID string   `json:"referenceCreationId"`
	ReferenceExpiresAt  string   `json:"referenceExpiresAt"`
	CreatedAt           string   `json:"createdAt"`
	UpdatedAt           string   `json:"updatedAt"`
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
// expressions cap at 6, clothing at 8, and unknown fields never reach
// storage (encoding/json drops them on decode). It returns a
// StudioRequestError with status 400 when the profile is unusable.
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
	item.Expressions = cleanStudioCharacterLines(item.Expressions, studioCharacterMaxExpressions)
	item.Clothing = cleanStudioCharacterLines(item.Clothing, studioCharacterMaxClothing)
	item.ReferenceImageURL = strings.TrimSpace(item.ReferenceImageURL)
	item.ReferenceCreationID = strings.TrimSpace(item.ReferenceCreationID)
	item.ReferenceExpiresAt = strings.TrimSpace(item.ReferenceExpiresAt)
	if item.Expressions == nil {
		item.Expressions = []string{}
	}
	if item.Clothing == nil {
		item.Clothing = []string{}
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
