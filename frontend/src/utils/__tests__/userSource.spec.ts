import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  captureUserSource,
  clearUserSource,
  loadUserSource,
  normalizeUserSourceKey,
  resolveUserSourceFromReferer,
  storeUserSource,
  userSourceDisplayLabel,
  userSourceLabel,
  userSourcePayload,
  USER_SOURCE_LABELS
} from '../userSource'

describe('normalizeUserSourceKey', () => {
  it('lowercases and trims', () => {
    expect(normalizeUserSourceKey('  ZhiHu ')).toBe('zhihu')
    expect(normalizeUserSourceKey('GOOGLE')).toBe('google')
  })

  it('returns empty for non-strings and empty input', () => {
    expect(normalizeUserSourceKey(undefined)).toBe('')
    expect(normalizeUserSourceKey(null)).toBe('')
    expect(normalizeUserSourceKey(42)).toBe('')
    expect(normalizeUserSourceKey('   ')).toBe('')
  })

  it('takes the first value of an array (multi-value query param)', () => {
    expect(normalizeUserSourceKey(['Reddit', 'other'])).toBe('reddit')
  })
})

describe('userSourceLabel', () => {
  it('maps known keys to their Chinese label', () => {
    expect(userSourceLabel('zhihu')).toBe('知乎')
    expect(userSourceLabel('telegram')).toBe('Telegram')
    expect(userSourceLabel('direct')).toBe('直接访问')
  })

  it('returns the raw key for unknown sources instead of dropping it', () => {
    expect(userSourceLabel('some-new-channel')).toBe('some-new-channel')
  })

  it('defaults to direct when empty', () => {
    expect(userSourceLabel('')).toBe('直接访问')
    expect(userSourceLabel(undefined)).toBe('直接访问')
  })

  it('covers all 19 canonical keys', () => {
    expect(Object.keys(USER_SOURCE_LABELS)).toHaveLength(19)
    for (const key of ['zhihu', 'juejin', 'csdn', 'github', 'devto', 'medium', 'producthunt', 'alternativeto', 'peerpush', 'cnblogs', 'linuxdo', 'v2ex', 'reddit', 'hashnode', 'google', 'direct', 'invite', 'other', 'telegram']) {
      expect(USER_SOURCE_LABELS[key]).toBeTruthy()
    }
  })
})

describe('userSourceDisplayLabel', () => {
  const t = (key: string) => `T:${key}`
  const te = (key: string) => key === 'admin.users.sources.zhihu' || key === 'admin.users.sources.direct'

  it('uses the i18n label when the key exists', () => {
    expect(userSourceDisplayLabel('zhihu', t, te)).toBe('T:admin.users.sources.zhihu')
  })

  it('falls back to the raw key for unknown sources', () => {
    expect(userSourceDisplayLabel('brand-new', t, te)).toBe('brand-new')
  })

  it('falls back to the direct i18n label when empty', () => {
    expect(userSourceDisplayLabel('', t, te)).toBe('T:admin.users.sources.direct')
  })
})

describe('resolveUserSourceFromReferer', () => {
  it('maps known referer domains', () => {
    expect(resolveUserSourceFromReferer('https://www.zhihu.com/question/1', 'sujinai.com')).toBe('zhihu')
    expect(resolveUserSourceFromReferer('https://juejin.cn/post/1', 'sujinai.com')).toBe('juejin')
    expect(resolveUserSourceFromReferer('https://github.com/foo/bar', 'sujinai.com')).toBe('github')
    expect(resolveUserSourceFromReferer('https://www.google.com/search?q=x', 'sujinai.com')).toBe('google')
    expect(resolveUserSourceFromReferer('https://www.google.co.jp/search?q=x', 'sujinai.com')).toBe('google')
  })

  it('maps unknown external domains to other', () => {
    expect(resolveUserSourceFromReferer('https://example.com/page', 'sujinai.com')).toBe('other')
  })

  it('ignores same-site referers and empty referers', () => {
    expect(resolveUserSourceFromReferer('https://sujinai.com/pricing', 'sujinai.com')).toBe('')
    expect(resolveUserSourceFromReferer('https://app.sujinai.com/', 'sujinai.com')).toBe('')
    expect(resolveUserSourceFromReferer('', 'sujinai.com')).toBe('')
    expect(resolveUserSourceFromReferer('not-a-url', 'sujinai.com')).toBe('')
  })
})

describe('localStorage round-trip', () => {
  beforeEach(() => {
    clearUserSource()
  })

  it('stores and loads a source', () => {
    storeUserSource('zhihu')
    expect(loadUserSource()).toBe('zhihu')
  })

  it('expires after 30 days', () => {
    const now = Date.now()
    storeUserSource('reddit', now - 31 * 24 * 60 * 60 * 1000)
    expect(loadUserSource(now)).toBe('')
    expect(loadUserSource()).toBe('')
  })

  it('keeps a source stored within the TTL', () => {
    const now = Date.now()
    storeUserSource('github', now - 29 * 24 * 60 * 60 * 1000)
    expect(loadUserSource(now)).toBe('github')
  })

  it('userSourcePayload returns the stored source, empty object when none', () => {
    expect(userSourcePayload()).toEqual({})
    storeUserSource('v2ex')
    expect(userSourcePayload()).toEqual({ source: 'v2ex' })
    expect(userSourcePayload('  JueJin ')).toEqual({ source: 'juejin' })
  })
})

describe('captureUserSource', () => {
  beforeEach(() => {
    clearUserSource()
    vi.stubGlobal('location', new URL('https://sujinai.com/'))
  })

  it('captures utm_source on first landing', () => {
    vi.stubGlobal('location', new URL('https://sujinai.com/?utm_source=peerpush'))
    expect(captureUserSource()).toBe('peerpush')
    expect(loadUserSource()).toBe('peerpush')
  })

  it('never overwrites an already stored source (first-touch)', () => {
    storeUserSource('zhihu')
    vi.stubGlobal('location', new URL('https://sujinai.com/?utm_source=reddit'))
    expect(captureUserSource()).toBe('zhihu')
    expect(loadUserSource()).toBe('zhihu')
  })

  it('falls back to the referer domain when there is no utm_source', () => {
    Object.defineProperty(document, 'referrer', { value: 'https://linux.do/t/123', configurable: true })
    expect(captureUserSource()).toBe('linuxdo')
    expect(loadUserSource()).toBe('linuxdo')
  })
})
