import { describe, expect, it } from 'vitest'

import {
  studioCameraBannedWords,
  studioCameraRules,
  studioCameraVocabulary,
} from '../studioCameraVocabulary'

describe('studioCameraVocabulary', () => {
  it('has five chip groups with bilingual labels and plain English terms', () => {
    expect(studioCameraVocabulary.map((group) => group.id)).toEqual([
      'shotSizes',
      'angles',
      'movements',
      'lenses',
      'endings',
    ])
    const counts: Record<string, number> = {}
    for (const group of studioCameraVocabulary) {
      counts[group.id] = group.items.length
      for (const item of group.items) {
        expect(item.zh.trim().length).toBeGreaterThan(0)
        expect(item.en.trim().length).toBeGreaterThan(0)
        expect(item.en).not.toContain('@')
        expect(item.en.toLowerCase()).not.toContain('seedance')
        expect(item.note.trim().length).toBeGreaterThan(0)
      }
    }
    expect(counts).toEqual({ shotSizes: 8, angles: 8, movements: 10, lenses: 5, endings: 6 })
  })

  it('keeps banned empty words out of the chips', () => {
    expect(studioCameraBannedWords.length).toBeGreaterThan(0)
    const chipTerms = new Set(
      studioCameraVocabulary.flatMap((group) => group.items.map((item) => item.en.toLowerCase())),
    )
    for (const banned of studioCameraBannedWords) {
      expect(banned.en.trim().length).toBeGreaterThan(0)
      expect(banned.reason.trim().length).toBeGreaterThan(0)
      expect(chipTerms.has(banned.en.toLowerCase())).toBe(false)
    }
  })

  it('keeps camera guidance rules as data for the lint step', () => {
    expect(studioCameraRules.length).toBeGreaterThan(0)
    for (const rule of studioCameraRules) {
      expect(rule.trim().length).toBeGreaterThan(0)
    }
  })
})
