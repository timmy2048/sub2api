import rawTemplates from './studioTemplates.json'

export type StudioKind = 'image' | 'video'

export type StudioCategory = 'ecommerce' | 'cinematic' | 'short_video' | 'portrait' | 'scifi' | 'nature'

export type StudioLocale = 'en' | 'zh' | 'zh-Hant'

export interface StudioLocalizedText {
  en: string
  zh: string
  'zh-Hant': string
}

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

export const studioCategories: StudioCategory[] = ['ecommerce', 'cinematic', 'short_video', 'portrait', 'scifi', 'nature']
