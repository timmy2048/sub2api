import { describe, expect, it } from 'vitest'
import {
  buildCharacterDescription,
  buildIdentityBlock,
  buildThreeViewPrompt,
  emptyStudioCharacter,
  loadStudioCharacters,
  parseStudioCharacter,
  saveStudioCharacters,
  splitLines,
  STUDIO_CHARACTERS_KEY,
  type StudioCharacterProfile,
} from '../studioCharacters'

function makeProfile(): StudioCharacterProfile {
  const profile = emptyStudioCharacter()
  return {
    ...profile,
    name: '阿棠',
    ageRange: '28-32',
    build: '中等身高，偏瘦，肩窄',
    face: '鹅蛋脸，杏眼，鼻梁窄直',
    hair: '黑色短发，侧分',
    marks: '左眉 3cm 淡色疤痕',
    skin: '冷白，可见毛孔',
    wardrobe: '炭灰针织开衫配浅米长裤',
    locked: '脸型、眼睛颜色、左眉疤痕、发型、服装',
    free: '表情、姿势、头角度',
    expressions: ['平静', '好奇', '微笑'],
    clothing: ['深蓝工装外套', '米色风衣'],
  }
}

describe('buildIdentityBlock', () => {
  it('assembles the continuity format with age as a range and marks with position and size', () => {
    const block = buildIdentityBlock(makeProfile())
    expect(block).toContain('IDENTITY — 阿棠')
    expect(block).toContain('Age: 28-32')
    expect(block).toContain('Marks: 左眉 3cm 淡色疤痕')
    expect(block).toContain('WARDROBE (locked): 炭灰针织开衫配浅米长裤')
    expect(block).toContain('LOCKED: 脸型、眼睛颜色、左眉疤痕、发型、服装')
    expect(block).toContain('FREE: 表情、姿势、头角度')
    // Field order is the continuity order: Age, Build, Face, Hair, Marks, Skin.
    const order = ['Age:', 'Build:', 'Face:', 'Hair:', 'Marks:', 'Skin:']
    const positions = order.map((label) => block.indexOf(label))
    expect(positions).toEqual([...positions].sort((a, b) => a - b))
  })

  it('skips empty fields instead of printing blank lines', () => {
    const profile = emptyStudioCharacter()
    profile.name = '空白'
    const block = buildIdentityBlock(profile)
    expect(block).toBe('IDENTITY — 空白')
    expect(block).not.toContain('Age:')
    expect(block).not.toContain('LOCKED:')
  })
})

describe('buildCharacterDescription', () => {
  it('appends expressions and outfit options after the identity block', () => {
    const text = buildCharacterDescription(makeProfile())
    expect(text.startsWith('IDENTITY — 阿棠')).toBe(true)
    expect(text).toContain('Expressions: 平静, 好奇, 微笑.')
    expect(text).toContain('Outfit options: 深蓝工装外套; 米色风衣.')
  })
})

describe('buildThreeViewPrompt', () => {
  it('produces three distinct prompts, one angle each, each carrying the identity block', () => {
    const profile = makeProfile()
    const front = buildThreeViewPrompt(profile, 'front')
    const threeQuarter = buildThreeViewPrompt(profile, 'threeQuarter')
    const rear = buildThreeViewPrompt(profile, 'rear')
    expect(front).not.toBe(threeQuarter)
    expect(threeQuarter).not.toBe(rear)
    for (const prompt of [front, threeQuarter, rear]) {
      expect(prompt).toContain('Same person, same face')
      expect(prompt).toContain('Rotate the camera')
      expect(prompt).not.toContain('turn her head')
      expect(prompt).toContain('IDENTITY — 阿棠')
      expect(prompt).toContain('Age: 28-32')
    }
    expect(front).toContain('front bust-up portrait')
    expect(threeQuarter).toContain('three-quarter full-body view')
    expect(rear).toContain('rear full-body view')
    // Not a combined three-panel sheet: no sheet/panel layout language.
    for (const prompt of [front, threeQuarter, rear]) {
      expect(prompt).not.toMatch(/three panels|side by side|16:9.*sheet/i)
    }
  })
})

describe('studio characters storage', () => {
  function memoryStorage(): Storage {
    const data = new Map<string, string>()
    return {
      getItem: (key: string) => data.get(key) ?? null,
      setItem: (key: string, value: string) => { data.set(key, value) },
      removeItem: (key: string) => { data.delete(key) },
      clear: () => { data.clear() },
      key: (index: number) => [...data.keys()][index] ?? null,
      get length() { return data.size },
    } as Storage
  }

  it('round-trips profiles through localStorage', () => {
    const storage = memoryStorage()
    saveStudioCharacters([makeProfile()], storage)
    const loaded = loadStudioCharacters(storage)
    expect(loaded).toHaveLength(1)
    expect(loaded[0].name).toBe('阿棠')
    expect(loaded[0].expressions).toEqual(['平静', '好奇', '微笑'])
    expect(loaded[0].views.front.imageUrl).toBe('')
  })

  it('returns an empty list on bad JSON or a non-array payload', () => {
    const storage = memoryStorage()
    storage.setItem(STUDIO_CHARACTERS_KEY, '{not json')
    expect(loadStudioCharacters(storage)).toEqual([])
    storage.setItem(STUDIO_CHARACTERS_KEY, '{"name":"x"}')
    expect(loadStudioCharacters(storage)).toEqual([])
  })

  it('drops records without an id or name, and drops unknown fields', () => {
    const storage = memoryStorage()
    const good = makeProfile()
    storage.setItem(STUDIO_CHARACTERS_KEY, JSON.stringify([
      { id: '', name: 'no id' },
      { id: 'x1' },
      { ...good, injectedField: 'should be dropped', views: { front: { imageUrl: 'a.png', extra: 1 } } },
    ]))
    const loaded = loadStudioCharacters(storage)
    expect(loaded).toHaveLength(1)
    expect(loaded[0]).not.toHaveProperty('injectedField')
    expect(loaded[0].views.front).toEqual({ imageUrl: 'a.png' })
  })

  it('caps expressions at 6 and clothing at 8', () => {
    const parsed = parseStudioCharacter({
      ...makeProfile(),
      expressions: ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'],
      clothing: ['1', '2', '3', '4', '5', '6', '7', '8', '9', '10'],
    })
    expect(parsed?.expressions).toHaveLength(6)
    expect(parsed?.clothing).toHaveLength(8)
  })

  it('keeps a correction log on the profile', () => {
    const profile = makeProfile()
    profile.corrections = [{ text: '眼睛画大了，下次把眼睛写小一点', createdAt: '2026-12-03T00:00:00.000Z' }]
    const storage = memoryStorage()
    saveStudioCharacters([profile], storage)
    const loaded = loadStudioCharacters(storage)
    expect(loaded[0].corrections).toEqual([{ text: '眼睛画大了，下次把眼睛写小一点', createdAt: '2026-12-03T00:00:00.000Z' }])
  })
})

describe('splitLines', () => {
  it('splits one-per-line input, trims, drops empties, caps the count', () => {
    expect(splitLines('平静\n\n 好奇 \n微笑\n', 6)).toEqual(['平静', '好奇', '微笑'])
    expect(splitLines('a\nb\nc\nd', 2)).toEqual(['a', 'b'])
  })
})
