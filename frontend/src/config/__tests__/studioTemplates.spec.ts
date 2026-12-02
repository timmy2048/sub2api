import { describe, expect, it } from 'vitest'

import { loadStudioTemplates, studioTemplateText, type StudioTemplate } from '../studioTemplates'

describe('studioTemplates', () => {
  const templates = loadStudioTemplates()

  it('loads twelve enabled templates with e-commerce first', () => {
    expect(templates).toHaveLength(12)
    expect(templates.slice(0, 4).every((item) => item.category === 'ecommerce')).toBe(true)
    expect(templates.map((item) => item.order)).toEqual([...templates.map((item) => item.order)].sort((a, b) => a - b))
    const categories = new Set(templates.map((item) => item.category))
    expect([...categories].sort()).toEqual(['cinematic', 'ecommerce', 'nature', 'portrait', 'scifi', 'short_video'])
  })

  it('keeps localized copy and empty previews renderable', () => {
    for (const item of templates) {
      expect(item.prompt.trim().length).toBeGreaterThan(20)
      expect(studioTemplateText(item, 'zh', 'title')).not.toBe(item.title.en)
      expect(studioTemplateText(item, 'zh-Hant', 'subtitle').length).toBeGreaterThan(0)
      expect(item.previewUrl ?? '').toBe('')
    }
  })

  it('filters disabled entries and sorts by order without UI code', () => {
    const source: StudioTemplate[] = [
      { ...templates[2], id: 'late', enabled: true, order: 30 },
      { ...templates[0], id: 'hidden', enabled: false, order: 1 },
      { ...templates[1], id: 'early', enabled: true, order: 5 },
    ]
    expect(loadStudioTemplates(source).map((item) => item.id)).toEqual(['early', 'late'])
  })
})
