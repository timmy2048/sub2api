package telegram

import (
	"context"
	"strings"
	"unicode/utf8"
)

// botCommand is one entry in Telegram's official command menu.
type botCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

type commandMenuClient interface {
	SetMyCommands(ctx context.Context, commands []botCommand, languageCode string) error
}

// menuCommandNames are the slash commands the bot handles.
// The inline keyboard in chat is separate and stays in place.
var menuCommandNames = []string{
	"start",
	"menu",
	"balance",
	"usage",
	"keys",
	"newkey",
	"topup",
	"language",
	"cancel",
	"help",
}

// commandMenuLanguages are registered with setMyCommands.
// An empty code is the default menu. zh uses Traditional Chinese because
// the bot does not offer Simplified Chinese. Telegram's language_code is
// the two-letter code, so Traditional Chinese is registered as zh.
func commandMenuLanguages() []string {
	return []string{"", "ru", "en", "zh"}
}

func commandMenuLanguage(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "", "ru":
		return langRU
	case "en":
		return langEN
	case "zh":
		return langZHHant
	default:
		return langRU
	}
}

// menuIcons are shared by the in-chat menu and the private-chat command descriptions.
var menuIcons = map[string]string{
	"balance":  "💰",
	"usage":    "📊",
	"keys":     "🔑",
	"newkey":   "✨",
	"topup":    "💳",
	"language": "🌐",
}

func menuLabel(action, label string) string {
	icon := menuIcons[action]
	if icon == "" || label == "" {
		return label
	}
	decorated := icon + " " + label
	if utf8.RuneCountInString(decorated) > 256 {
		return label
	}
	return decorated
}

func menuCommands(languageCode string) []botCommand {
	lang := commandMenuLanguage(languageCode)
	commands := make([]botCommand, 0, len(menuCommandNames))
	for _, name := range menuCommandNames {
		description := menuLabel(name, text(lang, "cmd_"+name))
		commands = append(commands, botCommand{Command: name, Description: description})
	}
	return commands
}

func validMenuCommands(commands []botCommand) bool {
	if len(commands) != len(menuCommandNames) {
		return false
	}
	for i, command := range commands {
		if command.Command != menuCommandNames[i] {
			return false
		}
		count := utf8.RuneCountInString(command.Description)
		if count < 3 || count > 256 || strings.ContainsAny(command.Description, "\r\n") {
			return false
		}
	}
	return true
}

// registerCommandMenu publishes the slash-command menu. A failure is returned
// to the caller and does not disable the bot. The inline keyboard is untouched.
func registerCommandMenu(ctx context.Context, client commandMenuClient) error {
	if client == nil {
		return nil
	}
	var first error
	for _, languageCode := range commandMenuLanguages() {
		commands := menuCommands(languageCode)
		if err := client.SetMyCommands(ctx, commands, languageCode); err != nil && first == nil {
			first = err
		}
	}
	return first
}
