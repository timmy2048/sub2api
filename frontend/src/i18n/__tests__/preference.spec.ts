import { afterEach, describe, expect, it } from 'vitest'

import {
  LEGACY_LOCALE_STORAGE_KEY,
  LOCALE_COOKIE_NAME,
  LOCALE_STORAGE_KEY,
  cookieDomain,
  detectLocale,
  localeCookieAssignment,
  localeSwitchHref,
  persistLocalePreference,
  resolveNavigationLocale,
  type LanguageEnvironment
} from '../preference'

const browser = (overrides: Partial<LanguageEnvironment> = {}): LanguageEnvironment => ({
  cookie: null,
  legacyCookie: null,
  storage: null,
  legacyStorage: null,
  languages: ['en-US'],
  userAgent: 'Mozilla/5.0',
  ...overrides
})

describe('detectLocale', () => {
  it('keeps simplified Chinese on the listed simplified tags', () => {
    expect(detectLocale(['zh-CN'])).toBe('zh')
    expect(detectLocale(['zh-Hans'])).toBe('zh')
    expect(detectLocale(['zh-SG'])).toBe('zh')
    expect(detectLocale(['zh'])).toBe('zh')
    expect(detectLocale(['zh-CN', 'zh-TW'])).toBe('zh')
  })

  it('sends traditional Chinese tags to zh-Hant instead of simplified', () => {
    expect(detectLocale(['zh-TW'])).toBe('zh-Hant')
    expect(detectLocale(['zh-HK', 'zh', 'en'])).toBe('zh-Hant')
    expect(detectLocale(['zh-MO'])).toBe('zh-Hant')
    expect(detectLocale(['zh-Hant'])).toBe('zh-Hant')
    expect(detectLocale(['zh-Hant-TW'])).toBe('zh-Hant')
  })

  it('uses English for English and for unrecognized languages', () => {
    expect(detectLocale(['en-US', 'en'])).toBe('en')
    expect(detectLocale(['ja-JP'])).toBe('en')
    expect(detectLocale(['fr', 'de'])).toBe('en')
    expect(detectLocale([])).toBe('en')
  })
})

describe('resolveNavigationLocale', () => {
  it('redirects a first visit to / from the browser language', () => {
    expect(resolveNavigationLocale('/', browser({ languages: ['zh-TW', 'zh'] }))).toMatchObject({
      locale: 'zh-Hant',
      redirectTo: '/zh-hant/',
      persist: true
    })
    expect(resolveNavigationLocale('/', browser({ languages: ['zh-CN'] }))).toMatchObject({
      locale: 'zh',
      redirectTo: null,
      persist: true
    })
    expect(resolveNavigationLocale('/', browser({ languages: ['en-GB'] }))).toMatchObject({
      locale: 'en',
      redirectTo: '/en/'
    })
    expect(resolveNavigationLocale('/', browser({ languages: ['ja'] }))).toMatchObject({
      locale: 'en',
      redirectTo: '/en/'
    })
  })

  it('does not language-redirect a search crawler on /', () => {
    const decision = resolveNavigationLocale(
      '/',
      browser({
        languages: ['en-US'],
        userAgent: 'Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)'
      })
    )
    expect(decision).toMatchObject({ locale: 'zh', redirectTo: null, persist: false })
  })

  it('keeps a direct first visit to a language path and remembers it', () => {
    expect(
      resolveNavigationLocale('/en/', browser({ languages: ['zh-CN'] }))
    ).toMatchObject({ locale: 'en', redirectTo: null, persist: true })
    expect(
      resolveNavigationLocale('/zh-hant', browser({ languages: ['en-US'] }))
    ).toMatchObject({ locale: 'zh-Hant', redirectTo: null, persist: true })
    expect(resolveNavigationLocale('/zh/', browser({ languages: ['en-US'] }))).toMatchObject({
      locale: 'zh',
      redirectTo: null,
      persist: true
    })
  })

  it('uses the saved preference instead of the browser after it exists', () => {
    expect(
      resolveNavigationLocale('/', browser({ cookie: 'en', storage: 'en', languages: ['zh-CN'] }))
    ).toMatchObject({ locale: 'en', redirectTo: '/en/', persist: false })
    expect(
      resolveNavigationLocale('/login', browser({ storage: 'zh-Hant', languages: ['en-US'] }))
    ).toMatchObject({ locale: 'zh-Hant', redirectTo: null, persist: true })
  })

  it('prefers sujin_lang over a leftover cookie and localStorage', () => {
    expect(
      resolveNavigationLocale(
        '/dashboard',
        browser({ cookie: 'zh', legacyCookie: 'en', storage: 'en' })
      )
    ).toMatchObject({ locale: 'zh', redirectTo: null, persist: true })
  })

  it('reads sujin_lang storage before a leftover sub2api_locale value', () => {
    expect(
      resolveNavigationLocale(
        '/login',
        browser({ storage: 'en', legacyStorage: 'zh-Hant', languages: ['zh-TW'] })
      )
    ).toMatchObject({ locale: 'en', redirectTo: null, persist: true })
    expect(
      resolveNavigationLocale('/', browser({ legacyStorage: 'zh-Hant', languages: ['en-US'] }))
    ).toMatchObject({ locale: 'zh-Hant', redirectTo: '/zh-hant/', persist: true })
  })

  it('copies a leftover sub2api_locale cookie into sujin_lang and ignores invalid leftovers', () => {
    expect(
      resolveNavigationLocale('/', browser({ legacyCookie: 'zh-Hant', languages: ['en-US'] }))
    ).toMatchObject({ locale: 'zh-Hant', redirectTo: '/zh-hant/', persist: true })
    expect(
      resolveNavigationLocale('/', browser({ legacyCookie: 'ru', legacyStorage: 'fr', languages: ['ja'] }))
    ).toMatchObject({ locale: 'en', redirectTo: '/en/' })
  })

  it('lets an explicit public path replace the saved preference without prefixing app urls', () => {
    expect(
      resolveNavigationLocale('/zh-hant/', browser({ cookie: 'en' }))
    ).toMatchObject({ locale: 'zh-Hant', redirectTo: null, persist: true })
    expect(
      resolveNavigationLocale('/register', browser({ cookie: 'zh-Hant', storage: 'zh-Hant' }))
    ).toMatchObject({ locale: 'zh-Hant', redirectTo: null, persist: false })
  })
})

describe('localeSwitchHref', () => {
  it('navigates marketing pages to the canonical language path', () => {
    expect(localeSwitchHref('/zh-hant/', 'en')).toBe('/en/')
    expect(localeSwitchHref('/en', 'zh')).toBe('/')
    expect(localeSwitchHref('/', 'zh-Hant')).toBe('/zh-hant/')
    expect(localeSwitchHref('/', 'zh')).toBeNull()
  })

  it('leaves app urls unprefixed', () => {
    expect(localeSwitchHref('/login', 'en')).toBeNull()
    expect(localeSwitchHref('/dashboard', 'zh-Hant')).toBeNull()
  })
})

describe('cookieDomain', () => {
  it('shares sujinai.com and www, and stays host-only elsewhere', () => {
    expect(cookieDomain('sujinai.com')).toBe('sujinai.com')
    expect(cookieDomain('www.sujinai.com')).toBe('sujinai.com')
    expect(cookieDomain('WWW.SUJINAI.COM')).toBe('sujinai.com')
    expect(cookieDomain('localhost')).toBeNull()
    expect(cookieDomain('127.0.0.1')).toBeNull()
    expect(cookieDomain('preview.sujinai.com')).toBeNull()
    expect(cookieDomain('')).toBeNull()
  })

  it('writes Domain only for the shared production hosts', () => {
    expect(localeCookieAssignment('zh-Hant', 'www.sujinai.com', true)).toBe(
      `${LOCALE_COOKIE_NAME}=zh-Hant; Path=/; Max-Age=31536000; SameSite=Lax; Domain=sujinai.com; Secure`
    )
    expect(localeCookieAssignment('en', 'sujinai.com', true)).toContain('; Domain=sujinai.com; Secure')
    expect(localeCookieAssignment('zh', 'localhost', false)).toBe(
      `${LOCALE_COOKIE_NAME}=zh; Path=/; Max-Age=31536000; SameSite=Lax`
    )
    expect(localeCookieAssignment('en', 'preview.sujinai.com', true)).not.toContain('Domain=')
  })
})

describe('persistLocalePreference', () => {
  afterEach(() => {
    localStorage.removeItem(LOCALE_STORAGE_KEY)
    localStorage.removeItem(LEGACY_LOCALE_STORAGE_KEY)
    document.cookie = `${LOCALE_COOKIE_NAME}=; Path=/; Max-Age=0`
  })

  it('writes sujin_lang and drops the leftover localStorage key', () => {
    localStorage.setItem(LEGACY_LOCALE_STORAGE_KEY, 'zh')
    persistLocalePreference('zh-Hant')
    expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('zh-Hant')
    expect(localStorage.getItem(LEGACY_LOCALE_STORAGE_KEY)).toBeNull()
    expect(document.cookie).toContain(`${LOCALE_COOKIE_NAME}=zh-Hant`)
    expect(document.cookie).not.toContain('sub2api_locale=')
  })
})
