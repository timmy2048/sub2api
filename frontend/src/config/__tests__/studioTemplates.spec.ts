import { describe, expect, it } from 'vitest'

import { loadStudioTemplates, studioTemplateText, type StudioTemplate } from '../studioTemplates'
import { assembleVideoPrompt } from '../studioPromptBuilder'

describe('studioTemplates', () => {
  const templates = loadStudioTemplates()
  const video = templates.filter((item) => item.kind === 'video')
  const image = templates.filter((item) => item.kind === 'image')

  it('loads sixteen enabled templates: eleven structured video, five image', () => {
    expect(templates).toHaveLength(16)
    expect(video).toHaveLength(11)
    expect(image).toHaveLength(5)
    expect(templates.map((item) => item.order)).toEqual([...templates.map((item) => item.order)].sort((a, b) => a - b))
    const categories = new Set(templates.map((item) => item.category))
    expect([...categories].sort()).toEqual(['cinematic', 'ecommerce', 'nature', 'portrait', 'short_video'])
  })

  it('keeps the five image templates untouched and drops the seven flat video templates', () => {
    expect(image.map((item) => item.id).sort()).toEqual([
      'alpine-dawn',
      'editorial-portrait',
      'minimalist-sneaker-hero',
      'skincare-serum-macro',
      'studio-headshot',
    ])
    for (const item of image) {
      expect(item.fields).toBeUndefined()
      expect(item.source).toBeUndefined()
    }
    const ids = new Set(templates.map((item) => item.id))
    for (const dropped of [
      'luxury-perfume-spin',
      'artisan-coffee-commercial',
      'cinematic-night-drive',
      'cinematic-rain-window',
      'vertical-street-style',
      'vertical-product-unbox',
      'cyberpunk-alley',
    ]) {
      expect(ids.has(dropped)).toBe(false)
    }
  })

  it('gives every video template structured builder fields and a source', () => {
    for (const item of video) {
      expect(item.fields).toBeDefined()
      expect(item.duration).toBeLessThanOrEqual(10)
      expect(item.source === 'muse-tested' || item.source === 'seedance-adapted-unverified').toBe(true)
      const fields = item.fields!
      for (const key of ['scene', 'characters', 'beats', 'camera', 'lighting', 'audio', 'dialogue', 'constraints'] as const) {
        expect(typeof fields[key]).toBe('string')
      }
      expect(fields.scene.trim().length).toBeGreaterThan(0)
      expect(fields.beats.trim().length).toBeGreaterThan(0)
      expect(item.prompt.trim().length).toBeGreaterThan(100)
      expect(item.prompt).not.toContain('@Image')
      expect(item.prompt).not.toContain('@Video')
    }
    const tested = video.filter((item) => item.source === 'muse-tested')
    const adapted = video.filter((item) => item.source === 'seedance-adapted-unverified')
    expect(tested.length).toBeGreaterThan(0)
    expect(adapted.length).toBeGreaterThan(0)
  })

  it('assembles each video template from its own fields without losing the scene', () => {
    for (const item of video) {
      const assembled = assembleVideoPrompt(item.fields!, item.aspectRatio, item.duration ?? 10)
      expect(assembled.length).toBeGreaterThan(100)
      expect(assembled).toContain(item.fields!.scene.trim().slice(0, 40))
      expect(assembled).not.toContain('@Image')
      expect(assembled).not.toContain('15 seconds')
    }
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
