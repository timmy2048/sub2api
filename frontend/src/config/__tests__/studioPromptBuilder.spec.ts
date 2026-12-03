import { describe, expect, it } from 'vitest'

import {
  assembleVideoPrompt,
  emptyBuilderFields,
  hasBuilderContent,
  hasSegment,
  splitSegments,
  toggleSegment,
} from '../studioPromptBuilder'
import type { StudioTemplateFields } from '../studioTemplates'

function fullFields(): StudioTemplateFields {
  return {
    scene: 'A bamboo forest at dusk, drifting leaves, soft mist between the trunks',
    characters: 'A wuxia swordswoman in her late 20s, long black hair in a topknot, pale grey robes',
    beats: 'Shot 1, 0-3s: she raises the sword. Shot 2, 3-7s: she spins low. Shot 3, 7-10s: she holds the final thrust',
    camera: 'Dolly-in, then tracking into an orbit, then a slow push-in',
    lighting: 'Dappled green-grey forest light, low saturation, cool cyan-grey grade',
    audio: 'Wind through bamboo, the clean whoosh of the sword; no music',
    dialogue: '',
    constraints: 'No text, no subtitles, no music, no extra people',
  }
}

describe('assembleVideoPrompt', () => {
  it('assembles fields in compile order: header, scene, characters, beats, camera, lighting, audio, constraints', () => {
    const prompt = assembleVideoPrompt(fullFields(), '16:9', 10)
    expect(prompt.startsWith('16:9 video, 10 seconds.')).toBe(true)
    const order = [
      'A bamboo forest at dusk',
      'A wuxia swordswoman',
      'Shot 1, 0-3s',
      'Camera: Dolly-in',
      'Lighting: Dappled green-grey',
      'Sound: Wind through bamboo',
      'No text, no subtitles',
    ]
    let last = -1
    for (const piece of order) {
      const at = prompt.indexOf(piece)
      expect(at).toBeGreaterThan(last)
      last = at
    }
    expect(prompt).not.toContain('Dialogue:')
  })

  it('labels a 9:16 video as vertical and skips empty fields', () => {
    const fields = emptyBuilderFields()
    fields.scene = 'A quiet lake at dawn'
    const prompt = assembleVideoPrompt(fields, '9:16', 7)
    expect(prompt).toBe('Vertical 9:16 video, 7 seconds. A quiet lake at dawn.')
  })

  it('adds a missing sentence period instead of running sentences together', () => {
    const fields = emptyBuilderFields()
    fields.scene = 'A quiet lake at dawn'
    fields.characters = 'A lone traveller'
    const prompt = assembleVideoPrompt(fields, '16:9', 10)
    expect(prompt).toContain('A quiet lake at dawn. A lone traveller.')
  })

  it('includes dialogue when present', () => {
    const fields = fullFields()
    fields.dialogue = '"Hold the line." — angry, close to tears.'
    const prompt = assembleVideoPrompt(fields, '16:9', 10)
    expect(prompt).toContain('Dialogue: "Hold the line."')
  })
})

describe('builder content helpers', () => {
  it('reports empty fields as no content and any filled field as content', () => {
    expect(hasBuilderContent(emptyBuilderFields())).toBe(false)
    const fields = emptyBuilderFields()
    fields.camera = 'slow push-in'
    expect(hasBuilderContent(fields)).toBe(true)
  })
})

describe('segment helpers', () => {
  it('splits on commas and drops empty parts', () => {
    expect(splitSegments('slow push-in, golden hour , ,')).toEqual(['slow push-in', 'golden hour'])
    expect(splitSegments('')).toEqual([])
  })

  it('matches a segment case-insensitively', () => {
    expect(hasSegment('Slow Push-In, golden hour', 'slow push-in')).toBe(true)
    expect(hasSegment('slow push-in', 'push-in')).toBe(false)
  })

  it('toggles a segment on and off without touching the rest', () => {
    expect(toggleSegment('', 'slow push-in')).toBe('slow push-in')
    expect(toggleSegment('golden hour', 'slow push-in')).toBe('golden hour, slow push-in')
    expect(toggleSegment('golden hour, slow push-in', 'slow push-in')).toBe('golden hour')
    expect(toggleSegment('slow push-in', 'Slow Push-In')).toBe('')
  })
})
