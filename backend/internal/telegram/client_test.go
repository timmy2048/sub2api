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

func TestInlineKeyboardSerializesCopyTextSeparatelyFromCallbackData(t *testing.T) {
	markup := inlineKeyboard([][]Button{
		{{Text: "Copy", CopyText: "sk-created-visible-once"}},
		{{Text: "Balance", Data: "m:balance"}},
	})
	raw, err := json.Marshal(markup)
	require.NoError(t, err)
	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body))
	rows := body["inline_keyboard"].([]any)
	copyButton := rows[0].([]any)[0].(map[string]any)
	require.Equal(t, "Copy", copyButton["text"])
	require.Equal(t, "sk-created-visible-once", copyButton["copy_text"].(map[string]any)["text"])
	_, hasCallback := copyButton["callback_data"]
	require.False(t, hasCallback)

	callbackButton := rows[1].([]any)[0].(map[string]any)
	require.Equal(t, "m:balance", callbackButton["callback_data"])
	_, hasCopy := callbackButton["copy_text"]
	require.False(t, hasCopy)
}

func TestInlineKeyboardOmitsCopyTextLongerThanLimit(t *testing.T) {
	markup := inlineKeyboard([][]Button{{
		{Text: "Copy", CopyText: strings.Repeat("k", telegramCopyTextLimit+1), Data: "m:keys"},
	}})
	raw, err := json.Marshal(markup)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "copy_text")
	require.Contains(t, string(raw), "callback_data")

	require.Nil(t, inlineKeyboard([][]Button{{
		{Text: "Copy", CopyText: strings.Repeat("k", telegramCopyTextLimit+1)},
	}}))
	kept := inlineKeyboard([][]Button{{
		{Text: "Copy", CopyText: strings.Repeat("k", telegramCopyTextLimit)},
	}})
	require.NotNil(t, kept)
}

func TestDispatchSendsCopyTextForNewKeyAndMonospaceFallback(t *testing.T) {
	shortKey := "sk-created-visible-once"
	bodies := captureSendMessages(t)
	h := newHarness(t)
	h.keys.key = shortKey
	runner := &Runner{service: h.svc, client: bodies.client}
	ctx := context.Background()
	runner.dispatch(ctx, messageUpdate(9, "en", "/start"))
	runner.dispatch(ctx, messageUpdate(9, "en", "/newkey"))
	runner.dispatch(ctx, messageUpdate(9, "en", "laptop"))

	last := bodies.sent[len(bodies.sent)-1]
	button := last.inlineButtons()[0]
	require.Equal(t, "Copy", button["text"])
	require.Equal(t, shortKey, button["copy_text"].(map[string]any)["text"])
	_, hasCallback := button["callback_data"]
	require.False(t, hasCallback)
	require.NotEqual(t, maskKey(shortKey), button["copy_text"].(map[string]any)["text"])

	longKey := "sk-" + strings.Repeat("b", telegramCopyTextLimit)
	longBodies := captureSendMessages(t)
	longHarness := newHarness(t)
	longHarness.keys.key = longKey
	longRunner := &Runner{service: longHarness.svc, client: longBodies.client}
	longRunner.dispatch(ctx, messageUpdate(51, "zh-Hant", "/start"))
	longRunner.dispatch(ctx, messageUpdate(51, "zh-Hant", "/newkey"))
	longRunner.dispatch(ctx, messageUpdate(51, "zh-Hant", "tablet"))
	require.GreaterOrEqual(t, len(longBodies.sent), 2)
	plain := longBodies.sent[len(longBodies.sent)-2]
	mono := longBodies.sent[len(longBodies.sent)-1]
	require.Contains(t, plain.text, longKey)
	require.NotContains(t, plain.raw, "copy_text")
	require.Equal(t, "HTML", mono.parseMode)
	require.Equal(t, "<code>"+longKey+"</code>", mono.text)
	require.NotContains(t, mono.text, "請立即保存")
}

func TestDispatchCopiesPayableAmountAndAddress(t *testing.T) {
	t.Setenv("SUJIN_USDT_RECEIVE_ADDRESS", testUSDTAddress)
	bodies := captureSendMessages(t)
	h := newHarness(t)
	runner := &Runner{service: h.svc, client: bodies.client}
	ctx := context.Background()
	runner.dispatch(ctx, messageUpdate(11, "ru", "/start"))
	runner.dispatch(ctx, callbackUpdate(11, "a:usdt-ethereum"))
	runner.dispatch(ctx, messageUpdate(11, "ru", "10"))

	last := bodies.sent[len(bodies.sent)-1]
	buttons := last.inlineButtons()
	require.Len(t, buttons, 2)
	require.Equal(t, "Копировать сумму", buttons[0]["text"])
	require.Equal(t, "10.00", buttons[0]["copy_text"].(map[string]any)["text"])
	require.Equal(t, "Копировать адрес", buttons[1]["text"])
	require.Equal(t, testUSDTAddress, buttons[1]["copy_text"].(map[string]any)["text"])
	require.NotEqual(t, last.text, buttons[0]["copy_text"].(map[string]any)["text"])
	require.Contains(t, last.text, "10.00")
	require.Contains(t, last.text, "30")
	require.Contains(t, last.text, "ref-1")
	require.NotContains(t, buttons[0]["copy_text"].(map[string]any)["text"].(string), "ref-1")
	require.NotContains(t, buttons[1]["copy_text"].(map[string]any)["text"].(string), "ref-1")
}

type sentMessage struct {
	raw       string
	text      string
	parseMode string
	body      map[string]any
}

func (m sentMessage) inlineButtons() []map[string]any {
	markup := m.body["reply_markup"].(map[string]any)
	rows := markup["inline_keyboard"].([]any)
	var buttons []map[string]any
	for _, row := range rows {
		for _, item := range row.([]any) {
			buttons = append(buttons, item.(map[string]any))
		}
	}
	return buttons
}

type sendCapture struct {
	client *apiClient
	sent   []sentMessage
}

func captureSendMessages(t *testing.T) *sendCapture {
	t.Helper()
	capture := &sendCapture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		if strings.HasSuffix(r.URL.Path, "/answerCallbackQuery") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		require.True(t, strings.HasSuffix(r.URL.Path, "/sendMessage"))
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		parseMode, _ := body["parse_mode"].(string)
		text, _ := body["text"].(string)
		capture.sent = append(capture.sent, sentMessage{
			raw:       string(raw),
			text:      text,
			parseMode: parseMode,
			body:      body,
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(server.Close)
	client := newAPIClient("test-token")
	client.baseURL = server.URL
	capture.client = client
	return capture
}
