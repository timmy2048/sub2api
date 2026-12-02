export type StudioDraftMode = 'image' | 'video'

export interface StudioDraft {
  mode: StudioDraftMode
  prompt: string
  aspectRatio: string
  duration: number
  selectedTemplateId: string | null
}

export const STUDIO_DRAFT_KEY = 'studio.draft.v1'

export function defaultStudioDraft(): StudioDraft {
  return {
    mode: 'image',
    prompt: '',
    aspectRatio: '1:1',
    duration: 5,
    selectedTemplateId: null,
  }
}

function isMode(value: unknown): value is StudioDraftMode {
  return value === 'image' || value === 'video'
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
