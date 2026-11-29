/**
 * Shared language preference for the SuJin AI app and the public marketing pages.
 * The contract lives in docs/language-preference.md. Keep this module in step
 * with backend/internal/pkg/locale.
 */

export const LOCALE_COOKIE_NAME = 'sujin_lang'
export const LEGACY_LOCALE_COOKIE_NAME = 'sub2api_locale'
export const LOCALE_STORAGE_KEY = 'sujin_lang'
export const LEGACY_LOCALE_STORAGE_KEY = 'sub2api_locale'
export const LOCALE_COOKIE_MAX_AGE_SECONDS = 60 * 60 * 24 * 365
export const SHARED_COOKIE_DOMAIN = 'sujinai.com'

/**
 * Domain attribute for the preference cookie. The apex and www share one
 * cookie. Every other host, including local development, omits Domain.
 */
export function cookieDomain(hostname: string | null | undefined): string | null {
  const host = String(hostname || '')
    .trim()
    .toLowerCase()
    .replace(/\.$/, '')
  if (host === SHARED_COOKIE_DOMAIN || host === `www.${SHARED_COOKIE_DOMAIN}`) {
    return SHARED_COOKIE_DOMAIN
  }
  return null
}

export const LOCALES = ['zh', 'zh-Hant', 'en'] as const
export type LocaleCode = (typeof LOCALES)[number]

export interface LanguageEnvironment {
  /** Cookie sujin_lang. This wins once it holds a valid value. */
  cookie: string | null
  /** Leftover cookie sub2api_locale. Read only when sujin_lang is missing. */
  legacyCookie: string | null
  /** localStorage.sujin_lang. */
  storage: string | null
  /** Leftover localStorage.sub2api_locale. Read last, then migrated away. */
  legacyStorage: string | null
  languages: readonly string[]
  userAgent: string
}

export interface NavigationDecision {
  locale: LocaleCode
  redirectTo: string | null
  persist: boolean
}

const SEARCH_CRAWLER =
  /googlebot|google-inspectiontool|adsbot-google|storebot-google|googleother|bingbot|baiduspider|yandexbot|duckduckbot|slurp|applebot|petalbot|bytespider|sogou|exabot|ia_archiver|semrushbot|ahrefsbot|mj12bot|dotbot|amazonbot|facebookexternalhit|facebot|twitterbot|linkedinbot|embedly|pinterestbot|slackbot|telegrambot|whatsapp|discordbot|yisouspider|360spider|haosouspider|seznambot|qwantify|coccocbot/i

export function isLocaleCode(value: string | null | undefined): value is LocaleCode {
  return value === 'zh' || value === 'zh-Hant' || value === 'en'
}

export function canonicalLocale(value: string | null | undefined): LocaleCode | null {
  if (!value) return null
  const normalized = value.trim().toLowerCase()
  if (normalized === 'zh') return 'zh'
  if (normalized === 'zh-hant') return 'zh-Hant'
  if (normalized === 'en') return 'en'
  return null
}

export function htmlLang(locale: LocaleCode): 'zh-Hans' | 'zh-Hant' | 'en' {
  if (locale === 'zh-Hant') return 'zh-Hant'
  if (locale === 'zh') return 'zh-Hans'
  return 'en'
}

export function isChineseLocale(locale: string | null | undefined): boolean {
  const value = String(locale || '').toLowerCase()
  return value === 'zh' || value.startsWith('zh-')
}

/** BCP 47 tag for Intl date formatting. */
export function intlDateLocale(locale: string | null | undefined): string {
  if (canonicalLocale(locale) === 'zh-Hant') return 'zh-Hant'
  if (isChineseLocale(locale)) return 'zh-CN'
  return 'en-US'
}

export function normalizePath(path: string): string {
  const bare = (path || '/').split('?')[0]?.split('#')[0] || '/'
  if (bare.length > 1 && bare.endsWith('/')) return bare.slice(0, -1)
  return bare || '/'
}

/** Language chosen by /zh, /zh-hant, or /en. Root is not explicit. */
export function explicitPublicLocale(path: string): LocaleCode | null {
  switch (normalizePath(path)) {
    case '/zh':
      return 'zh'
    case '/zh-hant':
      return 'zh-Hant'
    case '/en':
      return 'en'
    default:
      return null
  }
}

export function publicPathForLocale(locale: LocaleCode): string {
  if (locale === 'zh-Hant') return '/zh-hant/'
  if (locale === 'en') return '/en/'
  return '/'
}

export function isMarketingPath(path: string): boolean {
  const normalized = normalizePath(path)
  return normalized === '/' || normalized === '/home' || explicitPublicLocale(path) !== null
}

/**
 * Where a language switch should navigate. Null means the URL stays put
 * (app pages, or the visitor is already on that language's public path).
 */
export function localeSwitchHref(path: string, locale: LocaleCode): string | null {
  if (!isMarketingPath(path)) return null
  const target = publicPathForLocale(locale)
  if (normalizePath(path) === normalizePath(target)) return null
  return target
}

export function isSearchCrawler(userAgent: string | null | undefined): boolean {
  return SEARCH_CRAWLER.test(userAgent || '')
}

export function matchLanguageTag(raw: string): LocaleCode | null {
  const tag = raw.trim().toLowerCase().replace(/_/g, '-')
  if (!tag || tag === '*') return null
  if (tag === 'cn') return 'zh'
  const primary = tag.split('-')[0]
  if (primary === 'zh') return isTraditionalChineseTag(tag) ? 'zh-Hant' : 'zh'
  if (primary === 'en') return 'en'
  return null
}

function isTraditionalChineseTag(tag: string): boolean {
  const parts = tag.split('-')
  if (parts.includes('hant')) return true
  if (parts.includes('hans')) return false
  return parts.slice(1).some((part) => part === 'tw' || part === 'hk' || part === 'mo')
}

/** First recognized language wins. An empty or unrecognized list is English. */
export function detectLocale(languages: readonly string[]): LocaleCode {
  for (const language of languages) {
    const matched = matchLanguageTag(language)
    if (matched) return matched
  }
  return 'en'
}

export function resolveNavigationLocale(path: string, env: LanguageEnvironment): NavigationDecision {
  const normalized = normalizePath(path)
  const cookie = canonicalLocale(env.cookie)
  const legacyCookie = canonicalLocale(env.legacyCookie)
  const storage = canonicalLocale(env.storage)
  const legacyStorage = canonicalLocale(env.legacyStorage)
  const saved = cookie ?? legacyCookie ?? storage ?? legacyStorage
  const crawler = isSearchCrawler(env.userAgent)
  const explicit = explicitPublicLocale(normalized)

  const persist = (locale: LocaleCode, allowed: boolean) =>
    allowed && (cookie !== locale || storage !== locale || legacyStorage !== null)

  if (explicit) {
    return { locale: explicit, redirectTo: null, persist: persist(explicit, !crawler) }
  }

  if (normalized === '/' || normalized === '/home') {
    if (crawler) {
      return {
        locale: 'zh',
        redirectTo: normalized === '/home' ? '/' : null,
        persist: false
      }
    }
    const locale = saved ?? detectLocale(env.languages)
    const canonical = publicPathForLocale(locale)
    const redirectTo = normalized === '/home' || canonical !== '/' ? canonical : null
    return { locale, redirectTo, persist: persist(locale, true) }
  }

  const locale = saved ?? detectLocale(env.languages)
  return { locale, redirectTo: null, persist: persist(locale, !crawler) }
}

function readNamedCookie(name: string): string | null {
  if (typeof document === 'undefined') return null
  const prefix = `${name}=`
  for (const part of document.cookie.split(';')) {
    const trimmed = part.trim()
    if (trimmed.startsWith(prefix)) {
      try {
        return decodeURIComponent(trimmed.slice(prefix.length))
      } catch {
        return trimmed.slice(prefix.length)
      }
    }
  }
  return null
}

export function readLocaleCookie(): string | null {
  return readNamedCookie(LOCALE_COOKIE_NAME)
}

export function readLegacyLocaleCookie(): string | null {
  return readNamedCookie(LEGACY_LOCALE_COOKIE_NAME)
}

export function localeCookieAssignment(locale: LocaleCode, hostname: string, secure: boolean): string {
  const domain = cookieDomain(hostname)
  const domainAttribute = domain ? `; Domain=${domain}` : ''
  const secureAttribute = secure ? '; Secure' : ''
  return `${LOCALE_COOKIE_NAME}=${encodeURIComponent(locale)}; Path=/; Max-Age=${LOCALE_COOKIE_MAX_AGE_SECONDS}; SameSite=Lax${domainAttribute}${secureAttribute}`
}

export function writeLocaleCookie(locale: LocaleCode, hostname?: string): void {
  if (typeof document === 'undefined') return
  const host = hostname ?? (typeof location !== 'undefined' ? location.hostname : '')
  const secure = typeof location !== 'undefined' && location.protocol === 'https:'
  document.cookie = localeCookieAssignment(locale, host, secure)
}

export function readStoredLocale(): string | null {
  return readStorageKey(LOCALE_STORAGE_KEY)
}

export function readLegacyStoredLocale(): string | null {
  return readStorageKey(LEGACY_LOCALE_STORAGE_KEY)
}

function readStorageKey(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

export function writeStoredLocale(locale: LocaleCode): void {
  try {
    localStorage.setItem(LOCALE_STORAGE_KEY, locale)
    localStorage.removeItem(LEGACY_LOCALE_STORAGE_KEY)
  } catch {
    // Private mode can reject storage; the cookie still carries the preference.
  }
}

export function persistLocalePreference(locale: LocaleCode): void {
  writeLocaleCookie(locale)
  writeStoredLocale(locale)
}

export function readLanguageEnvironment(): LanguageEnvironment {
  const languages =
    typeof navigator !== 'undefined' && navigator.languages && navigator.languages.length > 0
      ? navigator.languages
      : [typeof navigator !== 'undefined' ? navigator.language : '']
  return {
    cookie: readLocaleCookie(),
    legacyCookie: readLegacyLocaleCookie(),
    storage: readStoredLocale(),
    legacyStorage: readLegacyStoredLocale(),
    languages,
    userAgent: typeof navigator !== 'undefined' ? navigator.userAgent : ''
  }
}
