//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// 非 CC 客户端走 OAuth 号池时网关注入约 561 tokens 的 Claude Code system
// 前置，上游 usage 含这部分。计费必须扣掉，用户不为模拟成本买单。
func TestGatewayServiceRecordUsage_MimicryInjectionDeducted(t *testing.T) {
	cases := []struct {
		name     string
		injected bool
		input    int
		want     int
	}{
		{"injected deducts 561", true, 1000, 439},
		{"injected floor zero", true, 100, 0},
		{"not injected unchanged", false, 1000, 1000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newGatewayRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{})
			err := svc.RecordUsage(context.Background(), &RecordUsageInput{
				Result: &ForwardResult{
					RequestID:                   "mimicry_deduction",
					Usage:                       ClaudeUsage{InputTokens: tc.input, OutputTokens: 6},
					Model:                       "claude-sonnet-4",
					Duration:                    time.Second,
					MimicrySystemPromptInjected: tc.injected,
				},
				APIKey:  &APIKey{ID: 501},
				User:    &User{ID: 601},
				Account: &Account{ID: 701},
			})
			require.NoError(t, err)
			require.NotNil(t, usageRepo.lastLog)
			require.Equal(t, tc.want, usageRepo.lastLog.InputTokens)
		})
	}
}
