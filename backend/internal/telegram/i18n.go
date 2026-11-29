package telegram

import (
	"fmt"
	"strings"
)

const (
	langRU     = "ru"
	langEN     = "en"
	langZHHant = "zh-Hant"

	// Brand is the product name. The Han characters are U+7D20 U+69FF.
	Brand = "素槿 (SuJin AI)"
)

func normalizeLanguage(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	switch {
	case code == langEN || strings.HasPrefix(code, "en-"):
		return langEN
	case code == "zh-hant" || code == "zh-tw" || code == "zh-hk" || code == "zh-mo" || strings.Contains(code, "hant"):
		return langZHHant
	default:
		return langRU
	}
}

func text(lang, key string, args ...any) string {
	lang = normalizeLanguage(lang)
	pattern := messages[lang][key]
	if pattern == "" {
		pattern = messages[langRU][key]
	}
	if pattern == "" {
		pattern = messages[langEN][key]
	}
	if len(args) == 0 {
		return pattern
	}
	return fmt.Sprintf(pattern, args...)
}

var messages = map[string]map[string]string{
	langRU: {
		"welcome":           Brand + "\n\nМожно смотреть баланс и расход, создавать ключи API и пополнять счёт. Списание идёт по тарифу вашего счёта.",
		"menu":              "Выберите действие.",
		"balance":           "Баланс: %s",
		"usage":             "Запросы: %d\nТокены: %d\nСписано: %s\nСегодня списано: %s\nСписание идёт по тарифу вашего счёта.",
		"keys_empty":        "Ключей API пока нет.",
		"keys_header":       "Ключи API:",
		"key_line":          "%s — %s — %s",
		"key_prompt":        "Отправьте название нового ключа API.",
		"key_created":       "Ключ создан и использует группу вашего счёта.\nСохраните его: он показывается один раз.\n\n%s",
		"key_bad_name":      "Название должно быть от 1 до 64 символов.",
		"amount_invalid":    "Введите положительную сумму, не больше двух знаков после запятой.",
		"topup_unavailable": "Пополнение пока недоступно.",
		"topup_pick":        "Выберите способ пополнения.",
		"topup_amount":      "Введите сумму баланса, которую нужно зачислить. Не больше двух знаков после запятой.",
		"topup_invoice":     "Отправьте %s %s.\nСеть: %s\nАдрес: %s\nРеференс: %s\n\nПосле подтверждения оплаты эта сумма будет зачислена на этот счёт. Ключ API автоматически не создаётся.",
		"topup_too_small":   "Сумма слишком маленькая для выбранного способа.",
		"language":          "Выберите язык интерфейса.",
		"language_saved":    "Язык интерфейса изменён. Тариф счёта не меняется.",
		"cancelled":         "Отменено.",
		"group_unavailable": "Сейчас нельзя открыть счёт. Попробуйте позже.",
		"error":             "Что-то пошло не так. Попробуйте ещё раз.",
		"help":              "Команды: /balance, /usage, /keys, /newkey, /topup, /language, /bind, /cancel",
		"bind_ok":           "Сайт и Telegram теперь один счёт. Баланс, заказы и ключи API общие.",
		"bind_already":      "Этот Telegram уже привязан к этому счёту.",
		"bind_invalid":      "Код привязки недействителен или истёк. Создайте новый на сайте.",
		"bind_conflict":     "Этот Telegram уже привязан к другому счёту сайта.",
		"bind_taken":        "Этот счёт сайта уже привязан к другому Telegram.",
		"bind_prompt":       "Отправьте код с сайта командой /bind и самим кодом, или откройте ссылку с сайта.",
		"bind_not_website":  "Привязать можно только счёт, созданный на сайте.",
		"bind_unavailable":  "Привязка сейчас недоступна.",
		"cmd_start":         "Открыть меню",
		"cmd_menu":          "Показать меню",
		"cmd_balance":       "Показать баланс",
		"cmd_usage":         "Показать расход",
		"cmd_keys":          "Список ключей",
		"cmd_newkey":        "Создать ключ",
		"cmd_topup":         "Пополнить счёт",
		"cmd_language":      "Сменить язык",
		"cmd_bind":          "Привязать сайт",
		"cmd_cancel":        "Отменить ввод",
		"cmd_help":          "Список команд",
		"status_active":     "активен",
		"status_disabled":   "отключён",
		"btn_balance":       "Баланс",
		"btn_usage":         "Расход",
		"btn_keys":          "Ключи",
		"btn_newkey":        "Новый ключ",
		"btn_topup":         "Пополнить",
		"btn_language":      "Язык",
		"btn_cancel":        "Отмена",
		"btn_ru":            "Русский",
		"btn_en":            "English",
		"btn_zh_hant":       "繁體中文",
	},
	langEN: {
		"welcome":           Brand + "\n\nYou can view balance and usage, create API keys, and top up. Usage is billed according to this account's tariff.",
		"menu":              "Choose an action.",
		"balance":           "Balance: %s",
		"usage":             "Requests: %d\nTokens: %d\nCharged: %s\nCharged today: %s\nUsage is billed according to this account's tariff.",
		"keys_empty":        "You have no API keys yet.",
		"keys_header":       "API keys:",
		"key_line":          "%s — %s — %s",
		"key_prompt":        "Send a name for the new API key.",
		"key_created":       "The key is created and uses your account group.\nSave it now. It is shown once.\n\n%s",
		"key_bad_name":      "Use a name from 1 to 64 characters.",
		"amount_invalid":    "Enter a positive amount with at most two decimal places.",
		"topup_unavailable": "Top-up is not available yet.",
		"topup_pick":        "Choose a top-up option.",
		"topup_amount":      "Enter the account balance to add. Use at most two decimal places.",
		"topup_invoice":     "Send %s %s.\nNetwork: %s\nAddress: %s\nReference: %s\n\nAfter the payment is confirmed, that balance is credited to this account. An API key is not created automatically.",
		"topup_too_small":   "That amount is too small for the selected option.",
		"language":          "Choose the interface language.",
		"language_saved":    "The interface language was changed. The account tariff is unchanged.",
		"cancelled":         "Cancelled.",
		"group_unavailable": "An account cannot be opened right now. Please try again later.",
		"error":             "Something went wrong. Please try again.",
		"help":              "Commands: /balance, /usage, /keys, /newkey, /topup, /language, /bind, /cancel",
		"bind_ok":           "This Telegram account and the website account are now one account. Balance, orders, and API keys are shared.",
		"bind_already":      "This Telegram account is already linked to this website account.",
		"bind_invalid":      "That link code is invalid or expired. Create a new one on the website.",
		"bind_conflict":     "This Telegram account is already linked to another website account.",
		"bind_taken":        "That website account is already linked to another Telegram account.",
		"bind_prompt":       "Send /bind followed by the code from the website, or open the website link.",
		"bind_not_website":  "Only a website account can be linked.",
		"bind_unavailable":  "Linking is unavailable right now.",
		"cmd_start":         "Open the menu",
		"cmd_menu":          "Show the menu",
		"cmd_balance":       "Show balance",
		"cmd_usage":         "Show usage",
		"cmd_keys":          "List API keys",
		"cmd_newkey":        "Create an API key",
		"cmd_topup":         "Top up balance",
		"cmd_language":      "Change language",
		"cmd_bind":          "Link a website account",
		"cmd_cancel":        "Cancel input",
		"cmd_help":          "List commands",
		"status_active":     "active",
		"status_disabled":   "disabled",
		"btn_balance":       "Balance",
		"btn_usage":         "Usage",
		"btn_keys":          "Keys",
		"btn_newkey":        "New key",
		"btn_topup":         "Top up",
		"btn_language":      "Language",
		"btn_cancel":        "Cancel",
		"btn_ru":            "Русский",
		"btn_en":            "English",
		"btn_zh_hant":       "繁體中文",
	},
	langZHHant: {
		"welcome":           Brand + "\n\n你可以查看餘額與用量、建立 API 金鑰，以及儲值。用量依這個帳戶的資費計算。",
		"menu":              "請選擇操作。",
		"balance":           "餘額：%s",
		"usage":             "請求數：%d\nToken 數：%d\n已扣：%s\n今日已扣：%s\n用量依這個帳戶的資費計算。",
		"keys_empty":        "還沒有 API 金鑰。",
		"keys_header":       "API 金鑰：",
		"key_line":          "%s — %s — %s",
		"key_prompt":        "請傳送新 API 金鑰的名稱。",
		"key_created":       "金鑰已建立，並使用你的帳戶分組。\n請立即保存，它只顯示一次。\n\n%s",
		"key_bad_name":      "名稱需要 1 到 64 個字。",
		"amount_invalid":    "請輸入正數，最多兩位小數。",
		"topup_unavailable": "儲值尚未開放。",
		"topup_pick":        "請選擇儲值方式。",
		"topup_amount":      "請輸入要增加的帳戶餘額，最多兩位小數。",
		"topup_invoice":     "請轉帳 %s %s。\n網路：%s\n地址：%s\n參考編號：%s\n\n付款確認後，這筆餘額會記入這個帳戶。不會自動建立 API 金鑰。",
		"topup_too_small":   "這個金額對所選方式太小。",
		"language":          "請選擇介面語言。",
		"language_saved":    "介面語言已更改。帳戶資費不會改變。",
		"cancelled":         "已取消。",
		"group_unavailable": "目前無法開通帳戶，請稍後再試。",
		"error":             "發生問題，請再試一次。",
		"help":              "指令：/balance、/usage、/keys、/newkey、/topup、/language、/bind、/cancel",
		"bind_ok":           "Telegram 與網站現在是同一個帳戶。餘額、訂單和 API 金鑰已合併。",
		"bind_already":      "這個 Telegram 已經綁定這個網站帳戶。",
		"bind_invalid":      "綁定碼無效或已過期。請在網站上重新產生。",
		"bind_conflict":     "這個 Telegram 已經綁定另一個網站帳戶。",
		"bind_taken":        "這個網站帳戶已經綁定另一個 Telegram。",
		"bind_prompt":       "請傳送 /bind 加上網站上的綁定碼，或開啟網站給的連結。",
		"bind_not_website":  "只能綁定在網站建立的帳戶。",
		"bind_unavailable":  "目前無法綁定。",
		"cmd_start":         "開啟選單",
		"cmd_menu":          "顯示選單",
		"cmd_balance":       "查看餘額",
		"cmd_usage":         "查看用量",
		"cmd_keys":          "金鑰列表",
		"cmd_newkey":        "建立金鑰",
		"cmd_topup":         "帳戶儲值",
		"cmd_language":      "切換語言",
		"cmd_bind":          "綁定網站",
		"cmd_cancel":        "取消輸入",
		"cmd_help":          "指令列表",
		"status_active":     "啟用",
		"status_disabled":   "停用",
		"btn_balance":       "餘額",
		"btn_usage":         "用量",
		"btn_keys":          "金鑰",
		"btn_newkey":        "新金鑰",
		"btn_topup":         "儲值",
		"btn_language":      "語言",
		"btn_cancel":        "取消",
		"btn_ru":            "Русский",
		"btn_en":            "English",
		"btn_zh_hant":       "繁體中文",
	},
}
