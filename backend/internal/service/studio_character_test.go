package service

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func testStudioCharacterService() (*StudioService, *studioStoreFake) {
	store := &studioStoreFake{}
	svc := newStudioService(&studioMediaFake{}, store, studioPriceFake{image: 0.008, video: 0.15}, &studioBalanceFake{balance: 5})
	return svc, store
}

func testStudioCharacter(id, name string) *StudioCharacter {
	return &StudioCharacter{
		ID:                  id,
		Name:                name,
		AgeRange:            "28-32",
		Build:               "medium height, slim",
		Face:                "oval face, almond eyes",
		Marks:               "3cm faint scar on the left eyebrow",
		Wardrobe:            "charcoal knit cardigan with light beige trousers",
		Expressions:         []string{"calm", "curious"},
		Clothing:            []string{"cardigan set"},
		ReferenceImageURL:   "https://cdn.example/reference.webp",
		ReferenceCreationID: "img_reference",
		ReferenceExpiresAt:  "2030-01-01T00:00:00Z",
	}
}

func TestNormalizeStudioCharacter(t *testing.T) {
	profile := testStudioCharacter("char_1", "  阿棠  ")
	profile.Expressions = []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	profile.Clothing = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}
	normalized, err := NormalizeStudioCharacter(profile)
	require.NoError(t, err)
	require.Equal(t, "阿棠", normalized.Name)
	require.Len(t, normalized.Expressions, 6)
	require.Len(t, normalized.Clothing, 8)

	_, err = NormalizeStudioCharacter(&StudioCharacter{Name: "x"})
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, err.(*StudioRequestError).Status)

	_, err = NormalizeStudioCharacter(&StudioCharacter{ID: "char_1", Name: "   "})
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, err.(*StudioRequestError).Status)

	_, err = NormalizeStudioCharacter(nil)
	require.Error(t, err)
}

func TestNormalizeStudioCharacterDropsUnknownFields(t *testing.T) {
	raw := `{"id":"char_1","name":"阿棠","admin":true,"secret":"nope","expressions":["calm"]}`
	var profile StudioCharacter
	require.NoError(t, json.Unmarshal([]byte(raw), &profile))
	normalized, err := NormalizeStudioCharacter(&profile)
	require.NoError(t, err)
	roundTripped, err := json.Marshal(normalized)
	require.NoError(t, err)
	require.NotContains(t, string(roundTripped), "admin")
	require.NotContains(t, string(roundTripped), "secret")
}

// Legacy fields from the old model (canon slot, LOCKED / FREE, stored
// views, correction log) never survive a round trip: decoding drops
// them, and the normalized profile has no place for them.
func TestNormalizeStudioCharacterDropsLegacyFields(t *testing.T) {
	raw := `{"id":"char_1","name":"阿棠","locked":"face shape","free":"expression","canonImageUrl":"https://cdn.example/canon.webp","canonCreationId":"img_canon","views":{"front":{"imageUrl":"https://cdn.example/front.webp"}},"corrections":[{"text":"face drifted","createdAt":"2026-12-01T00:00:00Z"}]}`
	var profile StudioCharacter
	require.NoError(t, json.Unmarshal([]byte(raw), &profile))
	normalized, err := NormalizeStudioCharacter(&profile)
	require.NoError(t, err)
	roundTripped, err := json.Marshal(normalized)
	require.NoError(t, err)
	require.NotContains(t, string(roundTripped), "locked")
	require.NotContains(t, string(roundTripped), "canonImageUrl")
	require.NotContains(t, string(roundTripped), "views")
	require.NotContains(t, string(roundTripped), "corrections")
}

func TestStudioCharacterCreateListUpdateDelete(t *testing.T) {
	ctx := context.Background()
	svc, _ := testStudioCharacterService()

	created, err := svc.CreateCharacter(ctx, 7, testStudioCharacter("char_1", "阿棠"))
	require.NoError(t, err)
	require.Equal(t, "char_1", created.ID)
	require.NotEmpty(t, created.CreatedAt)
	require.Equal(t, created.CreatedAt, created.UpdatedAt)

	// Same id for the same user is a conflict.
	_, err = svc.CreateCharacter(ctx, 7, testStudioCharacter("char_1", "阿棠"))
	require.Error(t, err)
	require.Equal(t, http.StatusConflict, err.(*StudioRequestError).Status)

	// Same id for a different user is a different profile.
	other, err := svc.CreateCharacter(ctx, 8, testStudioCharacter("char_1", "阿棠"))
	require.NoError(t, err)
	require.Equal(t, "char_1", other.ID)

	listed, err := svc.ListCharacters(ctx, 7)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, "阿棠", listed[0].Name)

	// Update keeps the original created_at and re-stamps updated_at.
	updated, err := svc.UpdateCharacter(ctx, 7, "char_1", testStudioCharacter("char_1", "阿棠二"))
	require.NoError(t, err)
	require.Equal(t, "阿棠二", updated.Name)
	require.Equal(t, created.CreatedAt, updated.CreatedAt)
	require.NotEmpty(t, updated.UpdatedAt)

	// The path id wins over a mismatched body id.
	renamed, err := svc.UpdateCharacter(ctx, 7, "char_1", testStudioCharacter("char_other", "阿棠三"))
	require.NoError(t, err)
	require.Equal(t, "char_1", renamed.ID)

	// A user cannot update another user's profile.
	_, err = svc.UpdateCharacter(ctx, 9, "char_1", testStudioCharacter("char_1", "nope"))
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, err.(*StudioRequestError).Status)

	// Delete, then deleting again is a 404.
	require.NoError(t, svc.DeleteCharacter(ctx, 7, "char_1"))
	err = svc.DeleteCharacter(ctx, 7, "char_1")
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, err.(*StudioRequestError).Status)

	// User 8's profile is untouched by user 7's delete.
	listed, err = svc.ListCharacters(ctx, 8)
	require.NoError(t, err)
	require.Len(t, listed, 1)

	// Deleting another user's profile is a 404, not a success.
	err = svc.DeleteCharacter(ctx, 7, "char_1")
	require.Error(t, err)
}

func TestStudioCharacterUpdateMissingIsNotFound(t *testing.T) {
	ctx := context.Background()
	svc, _ := testStudioCharacterService()
	_, err := svc.UpdateCharacter(ctx, 7, "char_missing", testStudioCharacter("char_missing", "阿棠"))
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, err.(*StudioRequestError).Status)
}
