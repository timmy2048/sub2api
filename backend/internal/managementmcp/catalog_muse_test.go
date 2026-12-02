package managementmcp

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdminListAccountsTypeEnumIncludesMuse(t *testing.T) {
	var spec ToolSpec
	for _, tool := range ToolCatalog() {
		if tool.Name == "admin_list_accounts" {
			spec = tool
			break
		}
	}
	require.Equal(t, "admin_list_accounts", spec.Name)

	properties := spec.InputSchema["properties"].(map[string]any)
	query := properties["query"].(map[string]any)
	queryProps := query["properties"].(map[string]any)
	typeField := queryProps["type"].(map[string]any)
	require.Contains(t, typeField["enum"], "muse")
	require.Contains(t, typeField["enum"], "service_account")
}
