//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestIsReservedEmail_TelegramDomain(t *testing.T) {
	require.True(t, isReservedEmail("tg-42"+TelegramSyntheticEmailDomain))
	require.True(t, IsTelegramSyntheticEmail("TG-42"+TelegramSyntheticEmailDomain))
	require.False(t, isReservedEmail("person@example.com"))
}

func TestDeniesWebsitePasswordForTelegramAccount(t *testing.T) {
	require.True(t, DeniesWebsitePassword(&User{SignupSource: SignupSourceTelegram, Email: "person@example.com"}))
	require.True(t, DeniesWebsitePassword(&User{Email: "tg-1" + TelegramSyntheticEmailDomain}))
	require.False(t, DeniesWebsitePassword(&User{Email: "person@example.com", SignupSource: "email"}))
}

func TestLoginRejectsTelegramAccountEvenWithMatchingPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	require.NoError(t, err)
	user := &User{
		ID:           9,
		Email:        "tg-9" + TelegramSyntheticEmailDomain,
		PasswordHash: string(hash),
		SignupSource: SignupSourceTelegram,
		Status:       StatusActive,
		Role:         RoleUser,
	}
	repo := &userRepoStub{user: user}
	svc := newAuthService(repo, map[string]string{}, nil, nil)

	_, _, err = svc.Login(context.Background(), user.Email, "correct-horse")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Empty(t, repo.updated)

	_, err = svc.GenerateToken(context.Background(), user)
	require.ErrorIs(t, err, ErrWebsiteLoginDisabled)
}

func TestLoginWebAccountStillAcceptsPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	require.NoError(t, err)
	user := &User{
		ID:           3,
		Email:        "person@example.com",
		PasswordHash: string(hash),
		SignupSource: "email",
		Status:       StatusActive,
		Role:         RoleUser,
	}
	repo := &userRepoStub{user: user}
	svc := newAuthService(repo, map[string]string{}, nil, nil)

	token, got, err := svc.Login(context.Background(), user.Email, "correct-horse")
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Equal(t, int64(3), got.ID)
}

func TestAuthService_Register_TelegramSyntheticEmailReserved(t *testing.T) {
	repo := &userRepoStub{}
	svc := newAuthService(repo, map[string]string{
		SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, _, err := svc.Register(context.Background(), "tg-42"+TelegramSyntheticEmailDomain, "password")
	require.ErrorIs(t, err, ErrEmailReserved)
	require.Empty(t, repo.created)
}

func TestAuthService_Register_DoesNotAssignTelegramGroup(t *testing.T) {
	repo := &userRepoStub{nextID: 3}
	svc := newAuthService(repo, map[string]string{
		SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, user, err := svc.Register(context.Background(), "person@example.com", "password")
	require.NoError(t, err)
	require.Empty(t, user.AllowedGroups)
	require.NotEqual(t, SignupSourceTelegram, user.SignupSource)
	require.NotEqual(t, WebsitePasswordDisabledHash, user.PasswordHash)
	require.Len(t, repo.created, 1)
	require.Empty(t, repo.created[0].AllowedGroups)
}

func TestUpdateUserRejectsTelegramPasswordAndKeepsNotes(t *testing.T) {
	user := &User{
		ID:           4,
		Email:        "tg-4" + TelegramSyntheticEmailDomain,
		SignupSource: SignupSourceTelegram,
		Status:       StatusActive,
		Role:         RoleUser,
	}
	repo := &userRepoStub{user: user}
	admin := &adminServiceImpl{userRepo: repo}

	_, err := admin.UpdateUser(context.Background(), 4, &UpdateUserInput{Password: "a-new-password"})
	require.ErrorIs(t, err, ErrWebsiteLoginDisabled)
	require.Empty(t, repo.updated)

	notes := "ops note"
	updated, err := admin.UpdateUser(context.Background(), 4, &UpdateUserInput{Notes: &notes})
	require.NoError(t, err)
	require.Equal(t, notes, updated.Notes)
	require.Len(t, repo.updated, 1)
}
