import { emptyBuilderFields } from '@/config/studioPromptBuilder'
import type { StudioTemplateFields } from '@/config/studioTemplates'

export type StudioDraftMode = 'image' | 'video'

export interface StudioDraft {
  mode: StudioDraftMode
  prompt: string
  aspectRatio: string
  duration: number
  selectedTemplateId: string | null
  /* Prompt-builder fields (video mode). Persisted with the draft so a
   * refresh restores the builder, not just the assembled prompt. */
  builder: StudioTemplateFields
  /* The character profile currently in use (Layer 2). Persisted so the
   * active profile survives a refresh; the injected identity block
   * itself lives in builder.characters. */
  selectedCharacterId: string | null
}

export const STUDIO_DRAFT_KEY = 'studio.draft.v1'

export function defaultStudioDraft(): StudioDraft {
  return {
    mode: 'image',
    prompt: '',
    aspectRatio: '1:1',
    duration: 5,
    selectedTemplateId: null,
    builder: emptyBuilderFields(),
    selectedCharacterId: null,
  }
}

function isMode(value: unknown): value is StudioDraftMode {
  return value === 'image' || value === 'video'
}

function loadBuilder(value: unknown): StudioTemplateFields {
  const fallback = emptyBuilderFields()
  if (!value || typeof value !== 'object') return fallback
  const source = value as Partial<StudioTemplateFields>
  const next = { ...fallback }
  for (const key of Object.keys(fallback) as (keyof StudioTemplateFields)[]) {
    if (typeof source[key] === 'string') next[key] = source[key] as string
  }
  return next
}

export function loadStudioDraft(storage: Storage | null = safeStorage()): StudioDraft {
  const fallback = defaultStudioDraft()
  if (!storage) return fallback
  try {
    const raw = storage.getItem(STUDIO_DRAFT_KEY)
    if (!raw) return fallback
    const parsed = JSON.parse(raw) as Partial<StudioDraft>
    const duration = Number(parsed.duration)
    return {
      mode: isMode(parsed.mode) ? parsed.mode : fallback.mode,
      prompt: typeof parsed.prompt === 'string' ? parsed.prompt : '',
      aspectRatio: typeof parsed.aspectRatio === 'string' && parsed.aspectRatio ? parsed.aspectRatio : fallback.aspectRatio,
      duration: Number.isFinite(duration) ? Math.min(10, Math.max(1, Math.round(duration))) : fallback.duration,
      selectedTemplateId: typeof parsed.selectedTemplateId === 'string' ? parsed.selectedTemplateId : null,
      builder: loadBuilder(parsed.builder),
      selectedCharacterId: typeof parsed.selectedCharacterId === 'string' ? parsed.selectedCharacterId : null,
    }
  } catch {
    return fallback
  }
}

export function saveStudioDraft(draft: StudioDraft, storage: Storage | null = safeStorage()): void {
  if (!storage) return
  const payload: StudioDraft = {
    mode: draft.mode,
    prompt: draft.prompt,
    aspectRatio: draft.aspectRatio,
    duration: draft.duration,
    selectedTemplateId: draft.selectedTemplateId,
    builder: draft.builder,
    selectedCharacterId: draft.selectedCharacterId,
  }
  storage.setItem(STUDIO_DRAFT_KEY, JSON.stringify(payload))
}

function safeStorage(): Storage | null {
  try {
    return globalThis.localStorage ?? null
  } catch {
    return null
  }
}
