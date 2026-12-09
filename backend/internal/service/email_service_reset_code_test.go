//go:build unit

package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type keyedEmailCache struct {
	emailCacheStub
	codes map[string]*VerificationCodeData
}

func newKeyedEmailCache() *keyedEmailCache {
	return &keyedEmailCache{codes: map[string]*VerificationCodeData{}}
}

func (c *keyedEmailCache) GetVerificationCode(_ context.Context, email string) (*VerificationCodeData, error) {
	data := c.codes[email]
	if data == nil {
		return nil, errors.New("missing")
	}
	copied := *data
	return &copied, nil
}

func (c *keyedEmailCache) SetVerificationCode(_ context.Context, email string, data *VerificationCodeData, _ time.Duration) error {
	copied := *data
	c.codes[email] = &copied
	return nil
}

func (c *keyedEmailCache) DeleteVerificationCode(_ context.Context, email string) error {
	delete(c.codes, email)
	return nil
}

func (c *keyedEmailCache) IncrVerificationCodeAttempts(_ context.Context, email string) (int, error) {
	data := c.codes[email]
	if data == nil {
		return 0, errors.New("missing")
	}
	data.Attempts++
	return data.Attempts, nil
}

func TestPasswordResetEmailSendsACodeInTheRequestedLanguage(t *testing.T) {
	cache := newKeyedEmailCache()
	settings := newNotificationEmailMemorySettingRepo()
	emailService := NewEmailService(settings, cache)
	var sentSubject, sentHTML, sentTo string
	emailService.authSender = func(_ context.Context, to, subject, htmlBody string) error {
		sentTo = to
		sentSubject = subject
		sentHTML = htmlBody
		return nil
	}
	_ = NewNotificationEmailService(settings, emailService)

	require.NoError(t, emailService.SendPasswordResetEmail(context.Background(), "User@Example.com", "SuJin", "https://unused.example/reset", "zh-HK"))

	require.Equal(t, "User@Example.com", sentTo)
	require.Contains(t, sentSubject, "密碼")
	require.NotContains(t, sentHTML, "http")
	require.NotContains(t, sentHTML, "unused.example")
	require.Contains(t, sentHTML, "驗證碼")

	stored := cache.codes[passwordResetCodeCacheID("User@Example.com")]
	require.NotNil(t, stored)
	require.Len(t, stored.Code, 6)
	require.Contains(t, sentHTML, stored.Code)
	require.NotContains(t, sentSubject, stored.Code)

	// A second send inside the cooldown does not replace the code or send again.
	sentHTML = ""
	err := emailService.SendPasswordResetEmail(context.Background(), "user@example.com", "SuJin", "", "zh-HK")
	require.ErrorIs(t, err, ErrVerifyCodeTooFrequent)
	require.Empty(t, sentHTML)
	require.Equal(t, stored.Code, cache.codes[passwordResetCodeCacheID("user@example.com")].Code)
}

func TestPasswordResetCodeAttemptLimitAndSingleUse(t *testing.T) {
	cache := newKeyedEmailCache()
	settings := newNotificationEmailMemorySettingRepo()
	emailService := NewEmailService(settings, cache)
	emailService.authSender = func(context.Context, string, string, string) error { return nil }
	_ = NewNotificationEmailService(settings, emailService)

	require.NoError(t, emailService.SendPasswordResetEmail(context.Background(), "a@b.c", "SuJin", "", "en"))
	code := cache.codes[passwordResetCodeCacheID("a@b.c")].Code

	for i := 0; i < maxVerifyCodeAttempts-1; i++ {
		err := emailService.VerifyPasswordResetCode(context.Background(), "a@b.c", "000000")
		require.ErrorIs(t, err, ErrInvalidVerifyCode)
	}
	err := emailService.VerifyPasswordResetCode(context.Background(), "a@b.c", "000000")
	require.ErrorIs(t, err, ErrVerifyCodeMaxAttempts)

	// The real code is no longer accepted after the attempt cap.
	require.ErrorIs(t, emailService.VerifyPasswordResetCode(context.Background(), "a@b.c", code), ErrVerifyCodeMaxAttempts)

	// A fresh code can be used once.
	cache.codes = map[string]*VerificationCodeData{}
	require.NoError(t, emailService.SendPasswordResetEmail(context.Background(), "a@b.c", "SuJin", "", "en"))
	code = cache.codes[passwordResetCodeCacheID("a@b.c")].Code
	require.NoError(t, emailService.VerifyPasswordResetCode(context.Background(), "A@B.C", code))
	require.ErrorIs(t, emailService.VerifyPasswordResetCode(context.Background(), "a@b.c", code), ErrInvalidVerifyCode)
}

func TestRegistrationCodeIsRequiredWhenSubmittedEvenIfToggleIsOff(t *testing.T) {
	repo := &userRepoStub{nextID: 1}
	cache := newKeyedEmailCache()
	cache.codes["user@test.com"] = &VerificationCodeData{Code: "135790", CreatedAt: time.Now()}
	svc := newAuthService(repo, map[string]string{
		SettingKeyRegistrationEnabled: "true",
		SettingKeyEmailVerifyEnabled:  "false",
	}, cache, nil)

	_, _, err := svc.RegisterWithVerification(context.Background(), "user@test.com", "password", "000000", "", "", "", "")
	require.ErrorIs(t, err, ErrInvalidVerifyCode)
	require.Nil(t, repo.created)

	_, user, err := svc.RegisterWithVerification(context.Background(), "user@test.com", "password", "135790", "", "", "", "")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.NotContains(t, strings.Join([]string{user.Email}, ""), "135790")
}
