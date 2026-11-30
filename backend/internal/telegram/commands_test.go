package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMenuCommandsCoverChatActions(t *testing.T) {
	for _, languageCode := range commandMenuLanguages() {
		commands := menuCommands(languageCode)
		require.True(t, validMenuCommands(commands), languageCode)
		names := map[string]string{}
		for _, command := range commands {
			names[command.Command] = command.Description
		}
		for _, name := range []string{"balance", "usage", "keys", "newkey", "topup", "language", "start", "menu"} {
			require.NotEmpty(t, names[name], languageCode+" "+name)
		}
		require.NotContains(t, names, "bind")
		require.NotContains(t, text(commandMenuLanguage(languageCode), "help"), "/bind")
	}
	require.Contains(t, menuCommands("ru")[0].Description, "меню")
	require.Contains(t, menuCommands("en")[2].Description, "balance")
	require.Contains(t, menuCommands("zh")[0].Description, "選單")
	for _, languageCode := range commandMenuLanguages() {
		commands := menuCommands(languageCode)
		byName := map[string]string{}
		for _, command := range commands {
			byName[command.Command] = command.Description
		}
		for name, icon := range menuIcons {
			require.True(t, strings.HasPrefix(byName[name], icon+" "), languageCode+" "+name)
		}
		for _, plain := range []string{"start", "menu", "cancel", "help"} {
			require.NotContains(t, byName[plain], "💰")
			require.NotContains(t, byName[plain], "📊")
		}
	}
}

func TestSetMyCommandsRegistersPrivateMenuWithoutReplyKeyboard(t *testing.T) {
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.True(t, strings.HasSuffix(r.URL.Path, "/setMyCommands"))
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "reply_keyboard")
		require.NotContains(t, string(raw), "inline_keyboard")
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := newAPIClient("test-token")
	client.baseURL = server.URL
	require.NoError(t, registerCommandMenu(context.Background(), client))
	require.Len(t, bodies, len(commandMenuLanguages()))

	scope, ok := bodies[0]["scope"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "all_private_chats", scope["type"])
	_, hasLanguage := bodies[0]["language_code"]
	require.False(t, hasLanguage)
	require.Equal(t, "ru", bodies[1]["language_code"])
	require.Equal(t, "en", bodies[2]["language_code"])
	require.Equal(t, "zh", bodies[3]["language_code"])

	commands, ok := bodies[0]["commands"].([]any)
	require.True(t, ok)
	names := map[string]bool{}
	for _, item := range commands {
		command := item.(map[string]any)
		names[command["command"].(string)] = true
		require.GreaterOrEqual(t, len([]rune(command["description"].(string))), 3)
	}
	for _, name := range []string{"start", "menu", "balance", "usage", "keys", "newkey", "topup", "language"} {
		require.True(t, names[name], name)
	}
	require.False(t, names["bind"])
}

func TestMenuReplyStaysOnInlineKeyboard(t *testing.T) {
	h := newHarness(t)
	replies := h.svc.Handle(context.Background(), messageUpdate(42, "ru", "/menu"))
	require.Equal(t, []string{"m:balance", "m:usage", "m:keys", "m:newkey", "m:topup", "m:lang"}, buttonData(replies[0]))
	labels := map[string]string{}
	for _, row := range replies[0].Buttons {
		for _, button := range row {
			require.NotEmpty(t, button.Data)
			require.NotContains(t, button.Data, "http")
			require.Empty(t, button.CopyText)
			labels[button.Data] = button.Text
		}
	}
	require.Equal(t, "💰 Баланс", labels["m:balance"])
	require.Equal(t, "📊 Расход", labels["m:usage"])
	require.Equal(t, "🔑 Ключи", labels["m:keys"])
	require.Equal(t, "✨ Новый ключ", labels["m:newkey"])
	require.Equal(t, "💳 Пополнить", labels["m:topup"])
	require.Equal(t, "🌐 Язык", labels["m:lang"])

	english := newHarness(t)
	englishMenu := english.svc.Handle(context.Background(), messageUpdate(43, "en", "/menu"))
	require.Equal(t, "💰 Balance", englishMenu[0].Buttons[0][0].Text)
	require.Equal(t, "🌐 Language", englishMenu[0].Buttons[2][1].Text)
	traditional := newHarness(t)
	traditionalMenu := traditional.svc.Handle(context.Background(), messageUpdate(44, "zh-Hant", "/menu"))
	require.Equal(t, "💰 餘額", traditionalMenu[0].Buttons[0][0].Text)
	require.Equal(t, "✨ 新金鑰", traditionalMenu[0].Buttons[1][1].Text)
	require.Equal(t, "💳 儲值", traditionalMenu[0].Buttons[2][0].Text)
}

func buttonData(reply Reply) []string {
	var data []string
	for _, row := range reply.Buttons {
		for _, button := range row {
			data = append(data, button.Data)
		}
	}
	return data
}
