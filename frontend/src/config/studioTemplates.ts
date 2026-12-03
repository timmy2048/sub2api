import rawTemplates from './studioTemplates.json'

export type StudioKind = 'image' | 'video'

export type StudioCategory = 'ecommerce' | 'cinematic' | 'short_video' | 'portrait' | 'nature'

export type StudioLocale = 'en' | 'zh' | 'zh-Hant'

export interface StudioLocalizedText {
  en: string
  zh: string
  'zh-Hant': string
}

/* Structured prompt-builder fields (Layer 1). The field order matches the
 * six-part prompt template (muse-video-prompt-skill): one-sentence scene,
 * characters, beats with a time axis, camera, lighting, audio, dialogue,
 * constraints. Video templates carry these; image templates do not. */
export interface StudioTemplateFields {
  scene: string
  characters: string
  beats: string
  camera: string
  lighting: string
  audio: string
  dialogue: string
  constraints: string
}

export const studioTemplateFieldKeys: (keyof StudioTemplateFields)[] = [
  'scene',
  'characters',
  'beats',
  'camera',
  'lighting',
  'audio',
  'dialogue',
  'constraints',
]

/* Where a video template's content comes from, and whether it was verified
 * on Muse. 'muse-tested' = a muse-video-prompt-skill case, tested on Muse
 * 2026-10-05. 'seedance-adapted-unverified' = adapted from a Seedance
 * example/recipe and compressed to 10s; not yet verified on Muse. */
export type StudioTemplateSource = 'muse-tested' | 'seedance-adapted-unverified'

export interface StudioTemplate {
  id: string
  kind: StudioKind
  category: StudioCategory
  enabled: boolean
  order: number
  title: StudioLocalizedText
  subtitle: StudioLocalizedText
  prompt: string
  aspectRatio: string
  duration?: number
  tags: string[]
  previewUrl?: string
  posterUrl?: string
  fields?: StudioTemplateFields
  source?: StudioTemplateSource
}

const templates = rawTemplates as StudioTemplate[]

export function loadStudioTemplates(source: readonly StudioTemplate[] = templates): StudioTemplate[] {
  return source
    .filter((item) => item.enabled)
    .slice()
    .sort((a, b) => a.order - b.order || a.id.localeCompare(b.id))
}

export function studioTemplateText(template: StudioTemplate, locale: string, field: 'title' | 'subtitle'): string {
  const bag = template[field]
  if (locale === 'zh-Hant' || locale.toLowerCase().startsWith('zh-hant')) {
    return bag['zh-Hant'] || bag.en
  }
  if (locale === 'zh' || locale.toLowerCase().startsWith('zh')) {
    return bag.zh || bag.en
  }
  return bag.en
}

export const studioCategories: StudioCategory[] = ['ecommerce', 'cinematic', 'short_video', 'portrait', 'nature']
