package service

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	MuseModelImage = "muse-image"
	MuseModelVideo = "muse-video"

	museExtraAccountID        = "muse_account_id"
	museExtraOK               = "muse_ok"
	museExtraNote             = "muse_note"
	museExtraExpiresAt        = "muse_expires_at"
	museExtraExpiresEstimated = "muse_expires_estimated"
	museExtraQuota            = "muse_quota"
	museExtraCookieCount      = "muse_cookie_count"
	museExtraEssentialOK      = "muse_essential_ok"
	museExtraLastKeepalive    = "muse_last_keepalive"
	museExtraWeeklyUsed       = "muse_weekly_used_percent"
	museExtraWeeklyResetAt    = "muse_weekly_reset_at"
	museExtraExtraUsed        = "muse_extra_used_percent"
	museExtraExtraLeft        = "muse_extra_left"
	museExtraExtraExpires     = "muse_extra_expires"

	museCredCookies      = "cookies"
	museCredCookieHeader = "cookie_header"
	museCredExpires      = "expires"
	museCredSession      = "muse_session"
	museCredAccountID    = "muse_account_id"
)

// MuseModelIDs is the public model list for a Meta Muse group.
func MuseModelIDs() []string {
	return []string{MuseModelImage, MuseModelVideo}
}

// MuseCookieImport is the normalized cookie payload forwarded to the engine.
type MuseCookieImport struct {
	Label         string
	Cookies       map[string]string
	CookieHeader  string
	Expires       map[string]int64
	EssentialMiss []string
}

// ParseMuseSession accepts the browser-extension JSON {cookies, expires}, a
// Cookie-Editor JSON array of cookie objects, a Netscape cookie file, a raw
// Cookie header, or a JSON cookie map. Only hatch_sess is required.
func ParseMuseSession(raw string) (MuseCookieImport, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return MuseCookieImport{}, fmt.Errorf("cookie session is empty")
	}
	var imported MuseCookieImport
	switch {
	case strings.HasPrefix(raw, "{"):
		var payload map[string]any
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			return MuseCookieImport{}, fmt.Errorf("cookie JSON is invalid")
		}
		imported = museImportFromObject(payload)
	case strings.HasPrefix(raw, "["):
		var items []map[string]any
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			return MuseCookieImport{}, fmt.Errorf("cookie JSON is invalid")
		}
		imported = museImportFromCookieEditor(items)
	default:
		if cookies, expires, ok := parseNetscapeCookieFile(raw); ok {
			imported.Cookies = cookies
			imported.Expires = expires
			imported.CookieHeader = buildCookieHeader(cookies)
		} else {
			imported.Cookies = parseCookieHeader(raw)
			imported.CookieHeader = raw
		}
	}
	if len(imported.Cookies) == 0 {
		return MuseCookieImport{}, fmt.Errorf("no cookies were parsed")
	}
	if _, ok := imported.Cookies["hatch_sess"]; !ok && !cookieHeaderHas(imported.CookieHeader, "hatch_sess") {
		imported.EssentialMiss = []string{"hatch_sess"}
	}
	return imported, nil
}

func museImportFromObject(payload map[string]any) MuseCookieImport {
	out := MuseCookieImport{Cookies: map[string]string{}, Expires: map[string]int64{}}
	if label, ok := payload["label"].(string); ok {
		out.Label = strings.TrimSpace(label)
	}
	if header, ok := payload["cookie_header"].(string); ok {
		out.CookieHeader = strings.TrimSpace(header)
		for name, value := range parseCookieHeader(header) {
			out.Cookies[name] = value
		}
	}
	if cookies, ok := payload["cookies"].(map[string]any); ok {
		for name, value := range stringMap(cookies) {
			out.Cookies[name] = value
		}
	} else if _, hasEnvelope := payload["cookies"]; !hasEnvelope && payload["cookie_header"] == nil && payload["expires"] == nil {
		for name, value := range stringMap(payload) {
			if name == "label" || name == "proxy" {
				continue
			}
			out.Cookies[name] = value
		}
	}
	if expires, ok := payload["expires"].(map[string]any); ok {
		for name, value := range expires {
			if unix, ok := unixSeconds(value); ok {
				out.Expires[name] = unix
			}
		}
	}
	return out
}

// museImportFromCookieEditor reads a Cookie-Editor export:
// [{"name":"hatch_sess","value":"...","expirationDate":1809095377.456}, ...].
// Empty names are skipped. expirationDate wins; expires is used only when
// expirationDate is absent. Both are unix seconds and must be > 0.
func museImportFromCookieEditor(items []map[string]any) MuseCookieImport {
	out := MuseCookieImport{Cookies: map[string]string{}, Expires: map[string]int64{}}
	for _, item := range items {
		if item == nil {
			continue
		}
		name, _ := item["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		value, _ := item["value"].(string)
		out.Cookies[name] = value
		if unix, ok := cookieEditorExpiry(item); ok {
			out.Expires[name] = unix
		}
	}
	return out
}

func cookieEditorExpiry(item map[string]any) (int64, bool) {
	raw, ok := item["expirationDate"]
	if !ok {
		raw, ok = item["expires"]
		if !ok {
			return 0, false
		}
	}
	return unixSeconds(raw)
}

func parseCookieHeader(raw string) map[string]string {
	out := map[string]string{}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == '\n' })
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "#") {
			continue
		}
		name, value, ok := strings.Cut(part, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		if _, exists := out[name]; exists {
			continue
		}
		out[name] = strings.TrimSpace(value)
	}
	return out
}

// parseNetscapeCookieFile reads the tab-separated Netscape cookie file format
// (curl -c / Cookie-Editor txt export): domain, flag, path, secure, expires,
// name, value. Comment lines are skipped except #HttpOnly_ rows, which carry
// a real cookie. ok is false when no line matches the format.
func parseNetscapeCookieFile(raw string) (map[string]string, map[string]int64, bool) {
	cookies := map[string]string{}
	expires := map[string]int64{}
	matched := false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "#HttpOnly_") {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		} else if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 7 {
			continue
		}
		name := strings.TrimSpace(fields[5])
		if name == "" {
			continue
		}
		matched = true
		if _, exists := cookies[name]; exists {
			continue
		}
		cookies[name] = fields[6]
		if unix, err := strconv.ParseInt(strings.TrimSpace(fields[4]), 10, 64); err == nil && unix > 0 {
			expires[name] = unix
		}
	}
	return cookies, expires, matched
}

func buildCookieHeader(cookies map[string]string) string {
	names := make([]string, 0, len(cookies))
	for name := range cookies {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+cookies[name])
	}
	return strings.Join(parts, "; ")
}

func cookieHeaderHas(header, name string) bool {
	_, ok := parseCookieHeader(header)[name]
	return ok
}

func stringMap(in map[string]any) map[string]string {
	out := map[string]string{}
	for key, value := range in {
		switch typed := value.(type) {
		case string:
			if strings.TrimSpace(typed) != "" {
				out[key] = typed
			}
		}
	}
	return out
}

func unixSeconds(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		if typed <= 0 {
			return 0, false
		}
		return int64(typed), true
	case int64:
		return typed, typed > 0
	case int:
		return int64(typed), typed > 0
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil && parsed > 0
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return parsed, err == nil && parsed > 0
	default:
		return 0, false
	}
}

// MuseProxy is the engine's per-account proxy object.
type MuseProxy struct {
	Server   string `json:"server"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// MuseProxyFromServiceProxy converts a SuJin AI proxy row. https is rejected.
func MuseProxyFromServiceProxy(proxy *Proxy) (*MuseProxy, error) {
	if proxy == nil {
		return nil, nil
	}
	scheme := strings.ToLower(strings.TrimSpace(proxy.Protocol))
	switch scheme {
	case "http", "socks5", "socks5h":
	case "socks":
		scheme = "socks5"
	default:
		return nil, fmt.Errorf("proxy scheme %q is not supported", proxy.Protocol)
	}
	if proxy.Host == "" || proxy.Port <= 0 {
		return nil, fmt.Errorf("proxy host and port are required")
	}
	return &MuseProxy{
		Server:   scheme + "://" + net.JoinHostPort(proxy.Host, strconv.Itoa(proxy.Port)),
		Username: proxy.Username,
		Password: proxy.Password,
	}, nil
}

// MuseProxyFromURL parses scheme://user:pass@host:port into the engine shape.
func MuseProxyFromURL(raw string) (*MuseProxy, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	proxy := &Proxy{Protocol: parsed.Scheme, Host: parsed.Hostname()}
	port := parsed.Port()
	if port == "" {
		switch strings.ToLower(parsed.Scheme) {
		case "http":
			port = "80"
		default:
			port = "1080"
		}
	}
	proxy.Port, err = strconv.Atoi(port)
	if err != nil {
		return nil, err
	}
	if parsed.User != nil {
		proxy.Username = parsed.User.Username()
		proxy.Password, _ = parsed.User.Password()
	}
	return MuseProxyFromServiceProxy(proxy)
}

// MusePoolAction is the account-pool reaction SuJin AI owns because the engine
// does not implement structured cooldowns.
type MusePoolAction string

const (
	MusePoolNone       MusePoolAction = ""
	MusePoolRateLimit  MusePoolAction = "rate_limit"
	MusePoolQuotaSleep MusePoolAction = "quota_sleep"
	MusePoolAuthError  MusePoolAction = "auth_error"
	MusePoolGeoWarning MusePoolAction = "geo_warning"
	MusePoolRefusal    MusePoolAction = "refusal"
)

// ClassifyMuseFailure maps an engine HTTP status and error text onto a pool action.
func ClassifyMuseFailure(status int, message string) MusePoolAction {
	text := strings.ToLower(message)
	switch {
	case strings.Contains(message, "账号额度不足") || strings.Contains(text, "quota") && strings.Contains(text, "exhaust"):
		return MusePoolQuotaSleep
	case status == 429 || strings.Contains(text, "rate limit") || strings.Contains(text, "too many") || strings.Contains(text, "queue is full"):
		return MusePoolRateLimit
	case status == 401 || strings.Contains(text, "museautherror") || strings.Contains(text, "cookie") && strings.Contains(text, "invalid") || strings.Contains(text, "会话") && strings.Contains(text, "无效"):
		return MusePoolAuthError
	case status == 403 || strings.Contains(message, "访问被拒绝") || strings.Contains(message, "国家/地区") || strings.Contains(text, "not supported") && strings.Contains(text, "region"):
		return MusePoolGeoWarning
	case strings.Contains(message, "不支持视频生成") || strings.Contains(text, "refus"):
		return MusePoolRefusal
	default:
		return MusePoolNone
	}
}

// MuseWeeklyResetTime turns a Settings label such as "Sep 30" into the next
// reset instant. An unparseable label falls back to seven days from now so a
// threshold pause always has an end.
func MuseWeeklyResetTime(label string, now time.Time) time.Time {
	now = now.UTC()
	label = strings.TrimSpace(label)
	if label != "" {
		for _, layout := range []string{"Jan 2", "January 2", "Jan 2 2006", "2006-01-02"} {
			parsed, err := time.Parse(layout, label)
			if err != nil {
				continue
			}
			year := now.Year()
			reset := time.Date(year, parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
			if !reset.After(now) {
				reset = reset.AddDate(1, 0, 0)
			}
			return reset
		}
		if unix, err := strconv.ParseInt(label, 10, 64); err == nil && unix > now.Unix() {
			return time.Unix(unix, 0).UTC()
		}
	}
	return now.Add(7 * 24 * time.Hour)
}

// museExtraLeftAmount matches a leading amount in labels such as
// "2B tokens left" or "0 tokens left". A zero amount means the permanent
// quota is exhausted even when extra_used_pct is missing.
var museExtraLeftAmount = regexp.MustCompile(`(?i)^\s*([0-9]+(?:\.[0-9]+)?)`)

// ApplyMuseQuotaSnapshot copies a quota object onto account extra keys the
// scheduling-threshold evaluator reads. Weekly usage and the permanent/extra
// quota are stored together. Absent extra fields are written as null so a
// later JSON merge does not keep a stale permanent-quota snapshot.
func ApplyMuseQuotaSnapshot(extra map[string]any, quota map[string]any, now time.Time) {
	if extra == nil || quota == nil {
		return
	}
	extra[museExtraQuota] = quota
	if pct, ok := quota["weekly_used_pct"]; ok && pct != nil {
		extra[museExtraWeeklyUsed] = pct
	}
	label, _ := quota["weekly_reset"].(string)
	extra[museExtraWeeklyResetAt] = MuseWeeklyResetTime(label, now).Format(time.RFC3339)
	extra[museExtraExtraUsed] = nil
	if pct, ok := quota["extra_used_pct"]; ok && pct != nil {
		extra[museExtraExtraUsed] = pct
	}
	extra[museExtraExtraLeft] = nil
	if left, ok := quota["extra_left"]; ok && left != nil {
		extra[museExtraExtraLeft] = left
	}
	extra[museExtraExtraExpires] = nil
	if expires, ok := quota["extra_expires"]; ok && expires != nil {
		extra[museExtraExtraExpires] = expires
	}
}

// museWeeklyUsedPercent reads the weekly Muse quota percent. The dedicated
// extra key wins; otherwise the nested quota object is used.
func museWeeklyUsedPercent(extra map[string]any) (float64, bool) {
	if len(extra) == 0 {
		return 0, false
	}
	if used, ok := extra[museExtraWeeklyUsed]; ok && used != nil {
		return schedulingPercentValue(used), true
	}
	if quota, isMap := extra[museExtraQuota].(map[string]any); isMap {
		if used, ok := quota["weekly_used_pct"]; ok && used != nil {
			return schedulingPercentValue(used), true
		}
	}
	return 0, false
}

// musePermanentQuotaUsable reports whether the account still has permanent/extra
// quota below the same Meta scheduling threshold used for the weekly window.
// Missing extra_used_pct and a missing or zero extra_left means there is no
// usable permanent quota.
func musePermanentQuotaUsable(extra map[string]any, threshold int) bool {
	if threshold <= 0 {
		threshold = 100
	}
	usedRaw, hasUsed := museQuotaField(extra, "extra_used_pct", museExtraExtraUsed)
	leftRaw, hasLeft := museQuotaField(extra, "extra_left", museExtraExtraLeft)
	if hasLeft && museExtraLeftExhausted(leftRaw) {
		return false
	}
	if hasUsed {
		return schedulingPercentValue(usedRaw) < float64(threshold)
	}
	return hasLeft
}

// museQuotaField reads a quota attribute. A stored muse_quota object is
// authoritative, including when the attribute is absent. Dedicated extra keys
// are the fallback for snapshots that only copied those keys.
func museQuotaField(extra map[string]any, quotaKey, dedicatedKey string) (any, bool) {
	if len(extra) == 0 {
		return nil, false
	}
	if quota, ok := extra[museExtraQuota].(map[string]any); ok {
		value, present := quota[quotaKey]
		if !present || value == nil {
			return nil, false
		}
		return value, true
	}
	value, present := extra[dedicatedKey]
	if !present || value == nil {
		return nil, false
	}
	return value, true
}

func museExtraLeftExhausted(raw any) bool {
	switch typed := raw.(type) {
	case nil:
		return true
	case string:
		return museExtraLeftTextExhausted(typed)
	case float64:
		return typed <= 0
	case float32:
		return float64(typed) <= 0
	case int:
		return typed <= 0
	case int64:
		return typed <= 0
	case json.Number:
		value, err := typed.Float64()
		return err != nil || value <= 0
	default:
		return museExtraLeftTextExhausted(fmt.Sprint(typed))
	}
}

func museExtraLeftTextExhausted(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	match := museExtraLeftAmount.FindStringSubmatch(raw)
	if match == nil {
		return false
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return false
	}
	return value <= 0
}

// NormalizeMuseCredentials parses a pasted session into stored cookie fields.
// An empty paste leaves the existing cookies in place.
func NormalizeMuseCredentials(creds map[string]any) (map[string]any, error) {
	if creds == nil {
		return map[string]any{}, nil
	}
	raw, _ := creds[museCredSession].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		delete(creds, museCredSession)
		return creds, nil
	}
	imported, err := ParseMuseSession(raw)
	if err != nil {
		return nil, err
	}
	if len(imported.Cookies) > 0 {
		creds[museCredCookies] = imported.Cookies
	}
	if imported.CookieHeader != "" {
		creds[museCredCookieHeader] = imported.CookieHeader
	}
	if len(imported.Expires) > 0 {
		expires := map[string]any{}
		for name, unix := range imported.Expires {
			expires[name] = unix
		}
		creds[museCredExpires] = expires
	}
	delete(creds, museCredSession)
	return creds, nil
}

func museAccountID(account *Account) string {
	if account == nil {
		return ""
	}
	if account.Extra != nil {
		if id, ok := account.Extra[museExtraAccountID].(string); ok && id != "" {
			return id
		}
	}
	if account.Credentials != nil {
		if id, ok := account.Credentials[museCredAccountID].(string); ok {
			return id
		}
	}
	return ""
}

func isMuseAccount(account *Account) bool {
	return account != nil && account.Platform == PlatformMeta && account.Type == AccountTypeMuse
}
