import { describe, expect, it } from 'vitest'
import {
  buildCharacterDescription,
  buildCharacterLockDescription,
  buildCharacterViewPrompt,
  buildIdentityBlock,
  clearStoredStudioCharacters,
  emptyStudioCharacter,
  isExpiredAt,
  loadStudioCharacters,
  parseStudioCharacter,
  pruneExpiredCharacterReference,
  saveStudioCharacters,
  splitLines,
  STUDIO_CHARACTERS_KEY,
  STUDIO_CHARACTER_LOCK_SENTENCE,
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
    expressions: ['平静', '好奇', '微笑'],
    clothing: ['深蓝工装外套', '米色风衣'],
    referenceImageUrl: 'https://media.sujinai.com/muse/image/2026/12/live.webp',
    referenceCreationId: 'img_live',
    referenceExpiresAt: new Date(Date.now() + 3600000).toISOString(),
  }
}

describe('buildIdentityBlock', () => {
  it('assembles the continuity format with age as a range and marks with position and size', () => {
    const block = buildIdentityBlock(makeProfile())
    expect(block).toContain('IDENTITY — 阿棠')
    expect(block).toContain('Age: 28-32')
    expect(block).toContain('Marks: 左眉 3cm 淡色疤痕')
    expect(block).toContain('WARDROBE: 炭灰针织开衫配浅米长裤')
    // No LOCKED / FREE rows any more: the model has no fixed-vs-free split.
    expect(block).not.toContain('LOCKED:')
    expect(block).not.toContain('FREE:')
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

  it('ends with the keep line when a reference image is set, and omits it without one', () => {
    // "Filled means change it, empty means keep it as in the reference
    // image" only holds if the prompt says so.
    const withReference = buildCharacterDescription(makeProfile())
    expect(withReference).toContain('其余与参考图一致。')
    const noReference = buildCharacterDescription({ ...makeProfile(), referenceImageUrl: '' })
    expect(noReference).not.toContain('其余与参考图一致。')
    // The keep line is the last line, after expressions and outfits.
    expect(withReference.trimEnd().endsWith('其余与参考图一致。')).toBe(true)
  })
})

describe('buildCharacterLockDescription (Kainative)', () => {
  it('inserts the verbatim lock sentence instead of the identity block', () => {
    const text = buildCharacterLockDescription(makeProfile())
    expect(text).toContain(STUDIO_CHARACTER_LOCK_SENTENCE)
    expect(text).toContain('用首帧锁定同一张脸的骨相、脸型、眼距、眉形、眼型、鼻形、唇形和原有的小痣')
    expect(text).toContain('五官比例全程不变，不重新设计长相')
    // No verbatim facial details: the identity block lines are gone.
    expect(text).not.toContain('Face: 鹅蛋脸，杏眼，鼻梁窄直')
    expect(text).not.toContain('Marks: 左眉 3cm 淡色疤痕')
    expect(text).not.toContain('Age: 28-32')
    expect(text).not.toContain('LOCKED:')
    // Expressions and outfits are still carried, same format as before.
    expect(text).toContain('Expressions: 平静, 好奇, 微笑.')
    expect(text).toContain('Outfit options: 深蓝工装外套; 米色风衣.')
  })

  it('keeps the profile name as the header line', () => {
    const text = buildCharacterLockDescription(makeProfile())
    expect(text.startsWith('IDENTITY — 阿棠')).toBe(true)
  })
})

describe('buildCharacterViewPrompt', () => {
  it('produces three distinct prompts, one angle each, each carrying the identity block', () => {
    const profile = makeProfile()
    const front = buildCharacterViewPrompt(profile, 'front')
    const threeQuarter = buildCharacterViewPrompt(profile, 'threeQuarter')
    const rear = buildCharacterViewPrompt(profile, 'rear')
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
    expect(loaded[0].referenceImageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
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
      { ...good, injectedField: 'should be dropped' },
    ]))
    const loaded = loadStudioCharacters(storage)
    expect(loaded).toHaveLength(1)
    expect(loaded[0]).not.toHaveProperty('injectedField')
  })

  it('drops legacy fields from the old model (canon, LOCKED / FREE, views, corrections)', () => {
    const storage = memoryStorage()
    const legacy = {
      ...makeProfile(),
      locked: '脸型、发型',
      free: '表情',
      canonImageUrl: 'canon.webp',
      canonCreationId: 'img_canon',
      canonExpiresAt: new Date(Date.now() + 3600000).toISOString(),
      views: { front: { imageUrl: 'front.webp' } },
      corrections: [{ text: 'face drifted', createdAt: '2026-12-01T00:00:00.000Z' }],
    }
    storage.setItem(STUDIO_CHARACTERS_KEY, JSON.stringify([legacy]))
    const loaded = loadStudioCharacters(storage)
    expect(loaded).toHaveLength(1)
    expect(loaded[0]).not.toHaveProperty('locked')
    expect(loaded[0]).not.toHaveProperty('free')
    expect(loaded[0]).not.toHaveProperty('canonImageUrl')
    expect(loaded[0]).not.toHaveProperty('views')
    expect(loaded[0]).not.toHaveProperty('corrections')
    // The rest of the profile survives the migration.
    expect(loaded[0].name).toBe('阿棠')
    expect(loaded[0].face).toBe('鹅蛋脸，杏眼，鼻梁窄直')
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

  it('clearStoredStudioCharacters removes the legacy local key', () => {
    const storage = memoryStorage()
    saveStudioCharacters([makeProfile()], storage)
    expect(storage.getItem(STUDIO_CHARACTERS_KEY)).not.toBeNull()
    clearStoredStudioCharacters(storage)
    expect(storage.getItem(STUDIO_CHARACTERS_KEY)).toBeNull()
    expect(loadStudioCharacters(storage)).toEqual([])
  })
})

describe('studio character expiry', () => {
  const past = new Date(Date.now() - 60000).toISOString()
  const future = new Date(Date.now() + 3600000).toISOString()

  function expiryStorage(): Storage {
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

  it('isExpiredAt only treats a present, parseable, past timestamp as expired', () => {
    expect(isExpiredAt(past)).toBe(true)
    expect(isExpiredAt(future)).toBe(false)
    expect(isExpiredAt('')).toBe(false)
    expect(isExpiredAt(undefined)).toBe(false)
    expect(isExpiredAt(null)).toBe(false)
    expect(isExpiredAt('not a date')).toBe(false)
  })

  it('parse drops an expired reference but keeps a live one with its expiry', () => {
    const parsed = parseStudioCharacter({
      ...makeProfile(),
      referenceImageUrl: 'dead.webp',
      referenceCreationId: 'img_dead',
      referenceExpiresAt: past,
    })
    // Expired slot: gone entirely, not kept as a prompt-only slot.
    expect(parsed?.referenceImageUrl).toBe('')
    expect(parsed?.referenceCreationId).toBe('')
    expect(parsed?.referenceExpiresAt).toBe('')
    const live = parseStudioCharacter({
      ...makeProfile(),
      referenceImageUrl: 'live.webp',
      referenceCreationId: 'img_live',
      referenceExpiresAt: future,
    })
    expect(live?.referenceImageUrl).toBe('live.webp')
    expect(live?.referenceCreationId).toBe('img_live')
    expect(live?.referenceExpiresAt).toBe(future)
  })

  it('parse keeps a reference with no expiry info (legacy record)', () => {
    const parsed = parseStudioCharacter({
      ...makeProfile(),
      referenceImageUrl: 'ref.webp',
      referenceCreationId: 'img_x',
      referenceExpiresAt: '',
    })
    expect(parsed?.referenceImageUrl).toBe('ref.webp')
    expect(parsed?.referenceCreationId).toBe('img_x')
  })

  it('expiresAt round-trips through localStorage', () => {
    const profile = makeProfile()
    const storage = expiryStorage()
    saveStudioCharacters([profile], storage)
    const loaded = loadStudioCharacters(storage)
    expect(loaded).toHaveLength(1)
    expect(loaded[0].referenceExpiresAt).toBe(profile.referenceExpiresAt)
    expect(loaded[0].referenceImageUrl).toBe(profile.referenceImageUrl)
  })

  it('pruneExpiredCharacterReference clears only the expired reference slot', () => {
    const profile = makeProfile()
    profile.referenceImageUrl = 'dead.webp'
    profile.referenceCreationId = 'img_dead'
    profile.referenceExpiresAt = past
    pruneExpiredCharacterReference(profile)
    expect(profile.referenceImageUrl).toBe('')
    expect(profile.referenceCreationId).toBe('')
    expect(profile.referenceExpiresAt).toBe('')
    // A live reference survives the prune.
    const live = makeProfile()
    pruneExpiredCharacterReference(live)
    expect(live.referenceImageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
  })
})

describe('splitLines', () => {
  it('splits one-per-line input, trims, drops empties, caps the count', () => {
    expect(splitLines('平静\n\n 好奇 \n微笑\n', 6)).toEqual(['平静', '好奇', '微笑'])
    expect(splitLines('a\nb\nc\nd', 2)).toEqual(['a', 'b'])
  })
})
