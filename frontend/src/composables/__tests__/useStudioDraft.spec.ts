import { describe, expect, it } from 'vitest'

import { loadStudioDraft, saveStudioDraft, type StudioDraft } from '../useStudioDraft'

describe('useStudioDraft', () => {
  it('round-trips the unsent draft fields', () => {
    const storage = new Map<string, string>()
    const memory = {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => { storage.set(key, value) },
      removeItem: (key: string) => { storage.delete(key) },
      clear: () => storage.clear(),
      key: () => null,
      length: 0,
    } as Storage
    const draft: StudioDraft = {
      mode: 'video',
      prompt: 'slow push-in',
      aspectRatio: '9:16',
      duration: 8,
      selectedTemplateId: 'vertical-street-style',
    }
    saveStudioDraft(draft, memory)
    expect(loadStudioDraft(memory)).toEqual(draft)
  })

  it('falls back when storage is corrupt', () => {
    const memory = {
      getItem: () => '{',
      setItem: () => undefined,
      removeItem: () => undefined,
      clear: () => undefined,
      key: () => null,
      length: 0,
    } as Storage
    expect(loadStudioDraft(memory).mode).toBe('image')
  })
})
