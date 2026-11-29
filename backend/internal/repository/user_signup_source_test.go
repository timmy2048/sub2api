package repository

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestUserSignupSourceOrDefaultKeepsTelegram(t *testing.T) {
	if got := userSignupSourceOrDefault(service.SignupSourceTelegram); got != service.SignupSourceTelegram {
		t.Fatalf("telegram signup source = %q", got)
	}
	if got := userSignupSourceOrDefault(""); got != "email" {
		t.Fatalf("empty signup source = %q", got)
	}
}
