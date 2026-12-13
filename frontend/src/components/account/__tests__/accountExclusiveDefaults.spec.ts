import { describe, expect, it } from 'vitest'
import {
  EXCLUSIVE_ACCOUNT_DEFAULTS,
  hasExclusiveGroup,
  restoreNonExclusiveState,
  type ExclusiveAccountDefaultsState,
} from '../accountExclusiveDefaults'

describe('hasExclusiveGroup', () => {
  const groups = [
    { id: 3, exclusive_scheduling_enabled: false },
    { id: 7, exclusive_scheduling_enabled: true },
  ]
  it('detects exclusive group selection', () => {
    expect(hasExclusiveGroup([7], groups)).toBe(true)
    expect(hasExclusiveGroup([3], groups)).toBe(false)
    expect(hasExclusiveGroup([], groups)).toBe(false)
  })
})

describe('EXCLUSIVE_ACCOUNT_DEFAULTS', () => {
  it('matches the exclusive account template', () => {
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.concurrency).toBe(10)
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.maxSessions).toBe(10)
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.baseRpm).toBe(15)
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.tlsFingerprintEnabled).toBe(true)
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.sessionIdMaskingEnabled).toBe(false)
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.cacheTTLOverrideTarget).toBe('5m')
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.interceptWarmupRequests).toBe(true)
    expect(EXCLUSIVE_ACCOUNT_DEFAULTS.windowCostEnabled).toBe(false)
  })
})

describe('restoreNonExclusiveState', () => {
  it('restores untouched fields and keeps user edits', () => {
    const snapshot: ExclusiveAccountDefaultsState = {
      ...EXCLUSIVE_ACCOUNT_DEFAULTS,
      concurrency: 3,
      maxSessions: null,
      tlsFingerprintEnabled: false,
    }
    const current: ExclusiveAccountDefaultsState = {
      ...EXCLUSIVE_ACCOUNT_DEFAULTS,
      concurrency: 6, // user edited after defaults were applied
    }
    const next = restoreNonExclusiveState(current, snapshot)
    expect(next.concurrency).toBe(6)
    expect(next.maxSessions).toBeNull()
    expect(next.tlsFingerprintEnabled).toBe(false)
  })
})
