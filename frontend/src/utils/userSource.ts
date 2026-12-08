// User acquisition source capture (Option A).
//
// First-touch attribution: on the visitor's first landing, resolve the
// source from the URL utm_source (preferred) or the external Referer
// domain, and keep it in localStorage (30-day TTL, same as the affiliate
// referral code) so it survives page navigation and the OAuth redirect
// round-trip. Registration sends it to the backend, which stores it on
// the user row once and never changes it.
//
// The stored value is a plain string key. Known keys map to display
// labels below; unknown keys are kept as-is (a new utm_source value works
// without a code change).

const USER_SOURCE_KEY = 'sujinai_user_source'
const USER_SOURCE_TTL_MS = 30 * 24 * 60 * 60 * 1000

export const USER_SOURCE_DIRECT = 'direct'
export const USER_SOURCE_OTHER = 'other'
export const USER_SOURCE_INVITE = 'invite'
export const USER_SOURCE_TELEGRAM = 'telegram'

// Canonical source keys -> display labels (Chinese). The admin list shows
// the label; unknown keys are shown as-is.
export const USER_SOURCE_LABELS: Record<string, string> = {
  zhihu: '知乎',
  juejin: '掘金',
  csdn: 'CSDN',
  github: 'GitHub',
  devto: 'DEV.to',
  medium: 'Medium',
  producthunt: 'Product Hunt',
  alternativeto: 'AlternativeTo',
  peerpush: 'PeerPush',
  cnblogs: '博客园',
  linuxdo: 'Linux.do',
  v2ex: 'V2EX',
  reddit: 'Reddit',
  hashnode: 'Hashnode',
  google: 'Google 搜索',
  direct: '直接访问',
  invite: '邀请',
  other: '其他',
  telegram: 'Telegram'
}

// Referer hostname (suffix match) -> source key.
const REFERER_DOMAIN_SOURCE: Array<[string, string]> = [
  ['zhihu.com', 'zhihu'],
  ['juejin.cn', 'juejin'],
  ['csdn.net', 'csdn'],
  ['github.com', 'github'],
  ['dev.to', 'devto'],
  ['medium.com', 'medium'],
  ['producthunt.com', 'producthunt'],
  ['alternativeto.net', 'alternativeto'],
  ['linux.do', 'linuxdo'],
  ['v2ex.com', 'v2ex'],
  ['reddit.com', 'reddit'],
  ['hashnode.com', 'hashnode'],
  ['cnblogs.com', 'cnblogs'],
  ['peerpush.io', 'peerpush']
]

export function userSourceLabel(key?: unknown): string {
  const normalized = normalizeUserSourceKey(key)
  if (!normalized) {
    return USER_SOURCE_LABELS[USER_SOURCE_DIRECT]
  }
  return USER_SOURCE_LABELS[normalized] ?? normalized
}

/**
 * Display label for a source key, translated through the i18n sources map.
 * Falls back to the raw key for unknown sources (never drop the value).
 * Pass the component's `t` and `te` from useI18n().
 */
export function userSourceDisplayLabel(
  value: string | null | undefined,
  t: (key: string) => string,
  te: (key: string) => boolean
): string {
  const normalized = normalizeUserSourceKey(value)
  if (!normalized) return t('admin.users.sources.direct')
  const key = `admin.users.sources.${normalized}`
  return te(key) ? t(key) : normalized
}

export function normalizeUserSourceKey(value?: unknown): string {
  const raw = Array.isArray(value) ? value[0] : value
  if (typeof raw !== 'string') {
    return ''
  }
  return raw.trim().toLowerCase()
}

// Resolve a source key from a Referer URL. Returns '' when the referer is
// empty, same-site, or unusable. External-but-unknown domains map to 'other'.
export function resolveUserSourceFromReferer(referer: string, siteHost?: string): string {
  if (!referer) {
    return ''
  }
  let host = ''
  try {
    host = new URL(referer).hostname.toLowerCase()
  } catch {
    return ''
  }
  if (!host) {
    return ''
  }
  const self = (siteHost || (typeof window !== 'undefined' ? window.location.hostname : '')).toLowerCase()
  if (self && (host === self || host.endsWith(`.${self}`))) {
    return ''
  }
  if (host.includes('google.')) {
    return 'google'
  }
  for (const [domain, key] of REFERER_DOMAIN_SOURCE) {
    if (host === domain || host.endsWith(`.${domain}`)) {
      return key
    }
  }
  return USER_SOURCE_OTHER
}

interface StoredUserSource {
  source: string
  storedAt: number
}

export function loadUserSource(now = Date.now()): string {
  if (typeof window === 'undefined') {
    return ''
  }
  try {
    const raw = window.localStorage.getItem(USER_SOURCE_KEY)
    if (!raw) {
      return ''
    }
    const parsed = JSON.parse(raw) as Partial<StoredUserSource>
    const source = normalizeUserSourceKey(parsed.source)
    const storedAt = Number(parsed.storedAt) || 0
    if (!source || storedAt <= 0 || now - storedAt > USER_SOURCE_TTL_MS) {
      clearUserSource()
      return ''
    }
    return source
  } catch {
    clearUserSource()
    return ''
  }
}

export function storeUserSource(value?: unknown, now = Date.now()): void {
  if (typeof window === 'undefined') {
    return
  }
  const source = normalizeUserSourceKey(value)
  if (!source) {
    return
  }
  try {
    const payload: StoredUserSource = { source, storedAt: now }
    window.localStorage.setItem(USER_SOURCE_KEY, JSON.stringify(payload))
  } catch {
    // 忽略浏览器存储异常。
  }
}

export function clearUserSource(): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.removeItem(USER_SOURCE_KEY)
  } catch {
    // 忽略浏览器存储异常。
  }
}

// Capture the acquisition source on landing (first-touch only: an already
// stored source is never overwritten). utm_source wins over Referer.
export function captureUserSource(now = Date.now()): string {
  if (typeof window === 'undefined') {
    return ''
  }
  const existing = loadUserSource(now)
  if (existing) {
    return existing
  }
  const params = new URLSearchParams(window.location.search)
  const utm = normalizeUserSourceKey(params.get('utm_source'))
  if (utm) {
    storeUserSource(utm, now)
    return utm
  }
  const fromReferer = resolveUserSourceFromReferer(document.referrer)
  if (fromReferer) {
    storeUserSource(fromReferer, now)
    return fromReferer
  }
  return ''
}

export function userSourcePayload(value?: unknown): { source?: string } {
  const source = normalizeUserSourceKey(value) || loadUserSource()
  return source ? { source } : {}
}
