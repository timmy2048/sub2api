// Exclusive-scheduling account-layer defaults.
// When an exclusive group (exclusive_scheduling_enabled) is selected in the
// create-account form, these values are applied so the operator only fills
// name / notes / proxy / expiry. Every value stays editable afterwards.

export interface ExclusiveAccountDefaultsState {
  concurrency: number
  sessionLimitEnabled: boolean
  maxSessions: number | null
  sessionIdleTimeout: number | null
  rpmLimitEnabled: boolean
  baseRpm: number | null
  rpmStrategy: 'tiered' | 'sticky_exempt'
  tlsFingerprintEnabled: boolean
  sessionIdMaskingEnabled: boolean
  cacheTTLOverrideEnabled: boolean
  cacheTTLOverrideTarget: string
  interceptWarmupRequests: boolean
  windowCostEnabled: boolean
  userMsgQueueMode: string
  customBaseUrlEnabled: boolean
  tempUnschedEnabled: boolean
  tempUnschedRules: ExclusiveTempUnschedRule[]
}

export interface ExclusiveTempUnschedRule {
  error_code: number
  keywords: string
  duration_minutes: number
  description: string
  scope: 'account' | 'model'
}

export const EXCLUSIVE_ACCOUNT_DEFAULTS: ExclusiveAccountDefaultsState = {
  concurrency: 10,
  // Max sessions not configured (0 = disabled) in exclusive mode.
  sessionLimitEnabled: false,
  maxSessions: null,
  sessionIdleTimeout: null,
  rpmLimitEnabled: true,
  baseRpm: 15,
  rpmStrategy: 'tiered',
  tlsFingerprintEnabled: true,
  sessionIdMaskingEnabled: false,
  cacheTTLOverrideEnabled: true,
  cacheTTLOverrideTarget: '5m',
  interceptWarmupRequests: true,
  // No 5h window cost limit in exclusive mode.
  windowCostEnabled: false,
  userMsgQueueMode: 'throttle',
  customBaseUrlEnabled: false,
  tempUnschedEnabled: true,
  tempUnschedRules: [
    {
      error_code: 429,
      keywords: 'overloaded',
      duration_minutes: 10,
      description: '429 model cooldown',
      scope: 'model',
    },
    {
      error_code: 503,
      keywords: 'unavailable',
      duration_minutes: 30,
      description: '503 account cooldown',
      scope: 'account',
    },
  ],
}

export function hasExclusiveGroup(
  groupIds: number[],
  groups: Array<{ id: number; exclusive_scheduling_enabled?: boolean }>,
): boolean {
  const selected = new Set(groupIds)
  return groups.some((g) => selected.has(g.id) && g.exclusive_scheduling_enabled === true)
}

/**
 * Restore the pre-exclusive snapshot for fields the user did not touch
 * (still equal to the applied default); keep fields the user edited.
 */
export function restoreNonExclusiveState(
  current: ExclusiveAccountDefaultsState,
  snapshot: ExclusiveAccountDefaultsState,
): ExclusiveAccountDefaultsState {
  const next = { ...current }
  ;(Object.keys(EXCLUSIVE_ACCOUNT_DEFAULTS) as Array<keyof ExclusiveAccountDefaultsState>).forEach(
    (key) => {
      if (JSON.stringify(current[key]) === JSON.stringify(EXCLUSIVE_ACCOUNT_DEFAULTS[key])) {
        ;(next as Record<string, unknown>)[key] = snapshot[key]
      }
    },
  )
  return next
}
