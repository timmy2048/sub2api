package service

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// MuseAccountSyncer is the optional hook used by admin account mutations.
type MuseAccountSyncer interface {
	OnAccountCreated(ctx context.Context, account *Account) error
	OnAccountUpdated(ctx context.Context, before, after *Account) error
	OnAccountDeleted(ctx context.Context, account *Account) error
	OnAccountSchedulable(ctx context.Context, account *Account, schedulable bool) error
	Probe(ctx context.Context, account *Account, action string) (map[string]any, error)
}

// MuseAccountService mirrors meta/muse accounts onto the internal engine.
type MuseAccountService struct {
	settings   *MuseSettingsService
	accounts   AccountRepository
	proxies    ProxyRepository
	rateLimits *RateLimitService
}

func NewMuseAccountService(settings *MuseSettingsService, accounts AccountRepository, proxies ProxyRepository, rateLimits *RateLimitService) *MuseAccountService {
	return &MuseAccountService{settings: settings, accounts: accounts, proxies: proxies, rateLimits: rateLimits}
}

func (s *MuseAccountService) Start() {
	if s == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			_ = s.SyncHealth(ctx)
			cancel()
		}
	}()
}

func (s *MuseAccountService) client(ctx context.Context) *MuseEngineClient {
	if s == nil || s.settings == nil {
		return &MuseEngineClient{}
	}
	return s.settings.Client(ctx)
}

func (s *MuseAccountService) OnAccountCreated(ctx context.Context, account *Account) error {
	if !isMuseAccount(account) {
		return nil
	}
	body, err := s.engineAccountBody(ctx, account, true)
	if err != nil {
		return err
	}
	created, err := s.client(ctx).CreateAccount(ctx, body)
	if err != nil {
		return err
	}
	if created == nil || len(created.Added) == 0 || created.Added[0].ID == "" {
		return fmt.Errorf("media engine did not return an account id")
	}
	extra := map[string]any{
		museExtraAccountID:   created.Added[0].ID,
		museExtraEssentialOK: len(created.EssentialMissing) == 0,
	}
	if created.Warning != "" {
		extra[museExtraNote] = created.Warning
	}
	if created.Added[0].ExpiresAt != nil {
		extra[museExtraExpiresAt] = *created.Added[0].ExpiresAt
	}
	if s.accounts != nil {
		if err := s.accounts.UpdateExtra(ctx, account.ID, extra); err != nil {
			// Local row could not record the engine id; remove the engine
			// account so the two sides do not drift apart.
			_ = s.client(ctx).DeleteAccount(ctx, created.Added[0].ID)
			return err
		}
	}
	if account.Extra == nil {
		account.Extra = map[string]any{}
	}
	for key, value := range extra {
		account.Extra[key] = value
	}
	if account.Credentials == nil {
		account.Credentials = map[string]any{}
	}
	account.Credentials[museCredAccountID] = created.Added[0].ID
	return nil
}

func (s *MuseAccountService) OnAccountUpdated(ctx context.Context, before, after *Account) error {
	if !isMuseAccount(after) {
		return nil
	}
	id := museAccountID(after)
	if id == "" {
		return s.OnAccountCreated(ctx, after)
	}
	client := s.client(ctx)
	if museCookiesChanged(before, after) {
		body, err := s.cookieBody(after)
		if err != nil {
			return err
		}
		if err := client.ReplaceCookies(ctx, id, body); err != nil {
			return err
		}
	}
	patch := map[string]any{}
	if before == nil || before.Name != after.Name {
		patch["label"] = after.Name
	}
	if before == nil || before.Status != after.Status || before.Schedulable != after.Schedulable {
		patch["enabled"] = after.IsActive() && after.Schedulable
	}
	if before == nil || !sameProxyID(before.ProxyID, after.ProxyID) {
		proxy, err := s.proxyFor(ctx, after)
		if err != nil {
			return err
		}
		if proxy == nil {
			patch["proxy"] = nil
		} else {
			patch["proxy"] = proxy
		}
	}
	if len(patch) == 0 {
		return nil
	}
	return client.PatchAccount(ctx, id, patch)
}

func (s *MuseAccountService) OnAccountDeleted(ctx context.Context, account *Account) error {
	if !isMuseAccount(account) {
		return nil
	}
	id := museAccountID(account)
	if id == "" {
		return nil
	}
	return s.client(ctx).DeleteAccount(ctx, id)
}

func (s *MuseAccountService) OnAccountSchedulable(ctx context.Context, account *Account, schedulable bool) error {
	if !isMuseAccount(account) {
		return nil
	}
	id := museAccountID(account)
	if id == "" {
		return nil
	}
	enabled := schedulable && account.IsActive()
	return s.client(ctx).PatchAccount(ctx, id, map[string]any{"enabled": enabled})
}

func (s *MuseAccountService) Probe(ctx context.Context, account *Account, action string) (map[string]any, error) {
	if !isMuseAccount(account) {
		return nil, fmt.Errorf("account is not a Meta Muse account")
	}
	id := museAccountID(account)
	if id == "" {
		return nil, fmt.Errorf("account is not synced")
	}
	client := s.client(ctx)
	var (
		result map[string]any
		err    error
	)
	switch action {
	case "proxy":
		result, err = client.TestProxy(ctx, id)
	case "quota":
		result, err = client.Quota(ctx, id)
	case "keepalive":
		result, err = client.Keepalive(ctx, id)
	default:
		result, err = client.TestAccount(ctx, id)
	}
	if err != nil {
		s.applyFailure(ctx, account, 0, err.Error())
		return nil, err
	}
	s.absorbProbe(ctx, account, action, result)
	return result, nil
}

// SyncHealth refreshes local status from the engine account list and applies
// the gateway auto-pause threshold to weekly and permanent/extra quota.
// A threshold pause is cleared when the refreshed snapshot is schedulable again.
func (s *MuseAccountService) SyncHealth(ctx context.Context) error {
	if s == nil || s.accounts == nil {
		return nil
	}
	remote, err := s.client(ctx).ListAccounts(ctx)
	if err != nil {
		return err
	}
	byID := map[string]map[string]any{}
	for _, item := range remote {
		id, _ := item["id"].(string)
		if id != "" {
			byID[id] = item
		}
	}
	local, err := s.accounts.ListByPlatform(ctx, PlatformMeta)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := range local {
		account := &local[i]
		if !isMuseAccount(account) {
			continue
		}
		remoteAccount := byID[museAccountID(account)]
		if remoteAccount == nil {
			continue
		}
		s.applyRemoteAccount(ctx, account, remoteAccount, now)
	}
	return nil
}

func (s *MuseAccountService) applyRemoteAccount(ctx context.Context, account *Account, remote map[string]any, now time.Time) {
	extra := map[string]any{}
	if note, ok := remote["note"].(string); ok {
		extra[museExtraNote] = note
	}
	if ok, exists := remote["ok"]; exists {
		extra[museExtraOK] = ok
	}
	if count, ok := remote["cookie_count"]; ok {
		extra[museExtraCookieCount] = count
	}
	if essential, ok := remote["essential_ok"]; ok {
		extra[museExtraEssentialOK] = essential
	}
	if keepalive, ok := remote["last_keepalive"]; ok {
		extra[museExtraLastKeepalive] = keepalive
	}
	if expires, ok := remote["expires_at"]; ok {
		extra[museExtraExpiresAt] = expires
	}
	if estimated, ok := remote["expires_estimated"]; ok {
		extra[museExtraExpiresEstimated] = estimated
	}
	if quota, ok := remote["quota"].(map[string]any); ok {
		ApplyMuseQuotaSnapshot(extra, quota, now)
	}
	if s.accounts != nil && len(extra) > 0 {
		_ = s.accounts.UpdateExtra(ctx, account.ID, extra)
		if account.Extra == nil {
			account.Extra = map[string]any{}
		}
		for key, value := range extra {
			account.Extra[key] = value
		}
	}
	if ok, exists := remote["ok"].(bool); exists && !ok && account.IsActive() {
		_ = s.accounts.SetError(ctx, account.ID, publicMediaMessage(stringField(remote, "note")))
		_ = s.accounts.SetSchedulable(ctx, account.ID, false)
	}
	s.applySchedulingThreshold(ctx, account)
}

func (s *MuseAccountService) applySchedulingThreshold(ctx context.Context, account *Account) {
	if s == nil || s.rateLimits == nil || account == nil {
		return
	}
	s.rateLimits.ApplyAccountSchedulingThreshold(ctx, account)
}

func (s *MuseAccountService) applyFailure(ctx context.Context, account *Account, status int, message string) {
	if s == nil || s.accounts == nil || account == nil {
		return
	}
	switch ClassifyMuseFailure(status, message) {
	case MusePoolRateLimit:
		_ = s.accounts.SetRateLimited(ctx, account.ID, time.Now().Add(5*time.Minute))
	case MusePoolQuotaSleep:
		until := time.Now().Add(24 * time.Hour)
		if reset := parseSchedulingResetAt(nil); reset != nil {
			until = *reset
		}
		if account.Extra != nil {
			if parsed := parseSchedulingResetAt(account.Extra[museExtraWeeklyResetAt]); parsed != nil {
				until = *parsed
			}
		}
		_ = s.accounts.SetTempUnschedulable(ctx, account.ID, until, "weekly quota exhausted")
	case MusePoolAuthError:
		_ = s.accounts.SetError(ctx, account.ID, publicMediaMessage(message))
		_ = s.accounts.SetSchedulable(ctx, account.ID, false)
	case MusePoolGeoWarning:
		_ = s.accounts.SetTempUnschedulable(ctx, account.ID, time.Now().Add(15*time.Minute), "geo or network restriction")
		_ = s.accounts.UpdateExtra(ctx, account.ID, map[string]any{museExtraNote: publicMediaMessage(message)})
	}
}

func (s *MuseAccountService) absorbProbe(ctx context.Context, account *Account, action string, result map[string]any) {
	if result == nil {
		return
	}
	extra := map[string]any{}
	if action == "quota" {
		ApplyMuseQuotaSnapshot(extra, result, time.Now().UTC())
	}
	if quota, ok := result["quota"].(map[string]any); ok {
		ApplyMuseQuotaSnapshot(extra, quota, time.Now().UTC())
	}
	if note, ok := result["message"].(string); ok && note != "" {
		extra[museExtraNote] = note
	}
	if ok, exists := result["ok"].(bool); exists {
		extra[museExtraOK] = ok
		if !ok {
			s.applyFailure(ctx, account, 401, stringField(result, "message"))
		}
	}
	if s.accounts != nil && len(extra) > 0 {
		_ = s.accounts.UpdateExtra(ctx, account.ID, extra)
		if account.Extra == nil {
			account.Extra = map[string]any{}
		}
		for key, value := range extra {
			account.Extra[key] = value
		}
	}
	s.applySchedulingThreshold(ctx, account)
}

func (s *MuseAccountService) engineAccountBody(ctx context.Context, account *Account, includeCookies bool) (map[string]any, error) {
	body := map[string]any{"label": account.Name}
	if includeCookies {
		cookies, err := s.cookieBody(account)
		if err != nil {
			return nil, err
		}
		for key, value := range cookies {
			body[key] = value
		}
	}
	proxy, err := s.proxyFor(ctx, account)
	if err != nil {
		return nil, err
	}
	if proxy != nil {
		body["proxy"] = proxy
	}
	return body, nil
}

func (s *MuseAccountService) cookieBody(account *Account) (map[string]any, error) {
	if account == nil || account.Credentials == nil {
		return nil, fmt.Errorf("cookie session is empty")
	}
	body := map[string]any{}
	if cookies, ok := account.Credentials[museCredCookies].(map[string]any); ok && len(cookies) > 0 {
		body["cookies"] = cookies
	} else if cookies, ok := account.Credentials[museCredCookies].(map[string]string); ok && len(cookies) > 0 {
		body["cookies"] = cookies
	}
	if header, ok := account.Credentials[museCredCookieHeader].(string); ok && strings.TrimSpace(header) != "" {
		body["cookie_header"] = header
	}
	if expires, ok := account.Credentials[museCredExpires]; ok {
		body["expires"] = expires
	}
	if len(body) == 0 {
		if raw, ok := account.Credentials[museCredSession].(string); ok && strings.TrimSpace(raw) != "" {
			imported, err := ParseMuseSession(raw)
			if err != nil {
				return nil, err
			}
			if len(imported.Cookies) > 0 {
				body["cookies"] = imported.Cookies
			}
			if imported.CookieHeader != "" {
				body["cookie_header"] = imported.CookieHeader
			}
			if len(imported.Expires) > 0 {
				body["expires"] = imported.Expires
			}
		}
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("cookie session is empty")
	}
	return body, nil
}

func (s *MuseAccountService) proxyFor(ctx context.Context, account *Account) (*MuseProxy, error) {
	if account == nil || account.ProxyID == nil || *account.ProxyID <= 0 || s.proxies == nil {
		if account != nil && account.Proxy != nil {
			return MuseProxyFromServiceProxy(account.Proxy)
		}
		return nil, nil
	}
	proxy, err := s.proxies.GetByID(ctx, *account.ProxyID)
	if err != nil {
		return nil, err
	}
	return MuseProxyFromServiceProxy(proxy)
}

func museCookiesChanged(before, after *Account) bool {
	if after == nil || after.Credentials == nil {
		return false
	}
	if _, ok := after.Credentials[museCredSession]; ok {
		return true
	}
	if before == nil {
		return true
	}
	return fmt.Sprint(before.Credentials[museCredCookies]) != fmt.Sprint(after.Credentials[museCredCookies]) ||
		fmt.Sprint(before.Credentials[museCredCookieHeader]) != fmt.Sprint(after.Credentials[museCredCookieHeader])
}

func sameProxyID(left, right *int64) bool {
	if left == nil && right == nil {
		return true
	}
	if left == nil || right == nil {
		return false
	}
	return *left == *right
}

func cloneAccountSnapshot(account *Account) *Account {
	if account == nil {
		return nil
	}
	copied := *account
	copied.Credentials = cloneAnyMap(account.Credentials)
	copied.Extra = cloneAnyMap(account.Extra)
	return &copied
}

func cloneAnyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func stringField(values map[string]any, key string) string {
	if values == nil {
		return ""
	}
	text, _ := values[key].(string)
	return text
}

func publicMediaMessage(message string) string {
	message = strings.TrimSpace(message)
	replacer := strings.NewReplacer("muse2api", "SuJin AI", "Muse2API", "SuJin AI", "sub2api", "SuJin AI", "Sub2API", "SuJin AI")
	message = replacer.Replace(message)
	if message == "" {
		return "SuJin AI could not complete this request"
	}
	return message
}
