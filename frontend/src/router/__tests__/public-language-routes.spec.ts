import { describe, expect, it } from 'vitest'

import router from '@/router'

describe('public language routes', () => {
  it('serves simplified, traditional, and english homepages without prefixing the app', () => {
    expect(router.resolve('/').name).toBe('HomeCanonical')
    expect(router.resolve('/zh').name).toBe('HomeZh')
    expect(router.resolve('/zh/').name).toBe('HomeZh')
    expect(router.resolve('/zh-hant').name).toBe('HomeZhHant')
    expect(router.resolve('/zh-hant/').name).toBe('HomeZhHant')
    expect(router.resolve('/en').name).toBe('HomeEn')
    expect(router.resolve('/en/').name).toBe('HomeEn')
    expect(router.resolve('/login').path).toBe('/login')
    expect(router.resolve('/register').path).toBe('/register')
    expect(router.resolve('/dashboard').path).toBe('/dashboard')
  })
})
