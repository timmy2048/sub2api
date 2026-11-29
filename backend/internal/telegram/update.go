package telegram

import "strings"

type rawUpdate struct {
	UpdateID      int64        `json:"update_id"`
	Message       *rawMessage  `json:"message"`
	CallbackQuery *rawCallback `json:"callback_query"`
}

type rawMessage struct {
	Text string  `json:"text"`
	Chat rawChat `json:"chat"`
	From rawUser `json:"from"`
}

type rawCallback struct {
	ID      string      `json:"id"`
	Data    string      `json:"data"`
	From    rawUser     `json:"from"`
	Message *rawMessage `json:"message"`
}

type rawChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type rawUser struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	LanguageCode string `json:"language_code"`
}

func parseRawUpdate(raw rawUpdate) (Update, bool) {
	if raw.CallbackQuery != nil {
		chatID := int64(0)
		chatType := ""
		if raw.CallbackQuery.Message != nil {
			chatID = raw.CallbackQuery.Message.Chat.ID
			chatType = raw.CallbackQuery.Message.Chat.Type
		}
		if chatID == 0 {
			chatID = raw.CallbackQuery.From.ID
		}
		return Update{Callback: &IncomingCallback{
			Identity: identityFrom(raw.CallbackQuery.From, chatID, chatType),
			ID:       raw.CallbackQuery.ID,
			Data:     strings.TrimSpace(raw.CallbackQuery.Data),
		}}, true
	}
	if raw.Message != nil {
		return Update{Message: &IncomingMessage{
			Identity: identityFrom(raw.Message.From, raw.Message.Chat.ID, raw.Message.Chat.Type),
			Text:     raw.Message.Text,
		}}, true
	}
	return Update{}, false
}

func identityFrom(user rawUser, chatID int64, chatType string) Identity {
	if chatID == 0 {
		chatID = user.ID
	}
	return Identity{
		UserID:       user.ID,
		ChatID:       chatID,
		ChatType:     chatType,
		Username:     user.Username,
		FirstName:    user.FirstName,
		LastName:     user.LastName,
		LanguageCode: user.LanguageCode,
	}
}
