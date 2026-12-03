import { describe, expect, it } from 'vitest'

import { emptyBuilderFields } from '@/config/studioPromptBuilder'
import { loadStudioDraft, saveStudioDraft, STUDIO_DRAFT_KEY, type StudioDraft } from '../useStudioDraft'

function memoryStorage(initial = new Map<string, string>()): { storage: Map<string, string>; memory: Storage } {
  const storage = initial
  const memory = {
    getItem: (key: string) => storage.get(key) ?? null,
    setItem: (key: string, value: string) => { storage.set(key, value) },
    removeItem: (key: string) => { storage.delete(key) },
    clear: () => storage.clear(),
    key: () => null,
    length: 0,
  } as Storage
  return { storage, memory }
}

describe('useStudioDraft', () => {
  it('round-trips the unsent draft fields', () => {
    const { memory } = memoryStorage()
    const draft: StudioDraft = {
      mode: 'video',
      prompt: 'slow push-in',
      aspectRatio: '9:16',
      duration: 8,
      selectedTemplateId: 'pov-coming-home',
      builder: emptyBuilderFields(),
      selectedCharacterId: null,
    }
    saveStudioDraft(draft, memory)
    expect(loadStudioDraft(memory)).toEqual(draft)
  })

  it('round-trips builder fields', () => {
    const { memory } = memoryStorage()
    const builder = emptyBuilderFields()
    builder.scene = 'A bamboo forest at dusk'
    builder.camera = 'slow push-in'
    const draft: StudioDraft = {
      mode: 'video',
      prompt: '',
      aspectRatio: '16:9',
      duration: 10,
      selectedTemplateId: null,
      builder,
      selectedCharacterId: null,
    }
    saveStudioDraft(draft, memory)
    expect(loadStudioDraft(memory).builder).toEqual(builder)
  })

  it('loads a pre-builder draft with empty builder fields', () => {
    const stored = JSON.stringify({
      mode: 'video',
      prompt: 'mist drifts',
      aspectRatio: '9:16',
      duration: 7,
      selectedTemplateId: null,
    })
    const { memory } = memoryStorage(new Map([[STUDIO_DRAFT_KEY, stored]]))
    const loaded = loadStudioDraft(memory)
    expect(loaded.prompt).toBe('mist drifts')
    expect(loaded.builder).toEqual(emptyBuilderFields())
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
