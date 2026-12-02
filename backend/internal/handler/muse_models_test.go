package handler

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestDefaultModelIDsForMetaAreMediaModels(t *testing.T) {
	require.Equal(t, []string{service.MuseModelImage, service.MuseModelVideo}, defaultModelIDsForPlatform(service.PlatformMeta))
	for _, id := range defaultModelIDsForPlatform(service.PlatformComposite) {
		require.NotEqual(t, "claude-3-5-sonnet-20241022", id)
	}
	ids := defaultModelIDsForPlatform(service.PlatformComposite)
	require.Contains(t, ids, service.MuseModelImage)
	require.Contains(t, ids, service.MuseModelVideo)
}
