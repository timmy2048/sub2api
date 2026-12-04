import { describe, expect, it } from 'vitest'
import {
  buildCharacterDescription,
  buildCharacterLockDescription,
  buildIdentityBlock,
  buildThreeViewPrompt,
  clearStoredStudioCharacters,
  emptyStudioCharacter,
  isExpiredAt,
  joinLockedFreeItems,
  loadStudioCharacters,
  parseStudioCharacter,
  partitionLockedFreeItems,
  pruneExpiredCharacterRefs,
  saveStudioCharacters,
  splitLines,
  splitLockedFreeItems,
  studioCharacterFreeOptions,
  studioCharacterLockedOptions,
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
    // The changeable FREE parts are still carried, same format as before.
    expect(text).toContain('Expressions: 平静, 好奇, 微笑.')
    expect(text).toContain('Outfit options: 深蓝工装外套; 米色风衣.')
  })

  it('keeps the profile name as the header line', () => {
    const text = buildCharacterLockDescription(makeProfile())
    expect(text.startsWith('IDENTITY — 阿棠')).toBe(true)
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

  it('parse drops an expired view attachment but keeps a live one with its expiry', () => {
    const parsed = parseStudioCharacter({
      ...makeProfile(),
      views: {
        front: { imageUrl: 'front.webp', expiresAt: past },
        threeQuarter: { imageUrl: 'side.webp', expiresAt: future },
        rear: { imageUrl: 'rear.webp' },
      },
    })
    // Expired slot: gone entirely, not kept as a prompt-only slot.
    expect(parsed?.views.front.imageUrl).toBe('')
    expect(parsed?.views.front.expiresAt).toBeUndefined()
    expect(parsed?.views.threeQuarter).toEqual({ imageUrl: 'side.webp', expiresAt: future })
    // No expiry info (legacy): kept.
    expect(parsed?.views.rear.imageUrl).toBe('rear.webp')
    expect(parsed?.views.rear.expiresAt).toBeUndefined()
  })

  it('parse drops an expired canon attachment', () => {
    const parsed = parseStudioCharacter({
      ...makeProfile(),
      canonImageUrl: 'canon.webp',
      canonCreationId: 'img_dead',
      canonExpiresAt: past,
    })
    expect(parsed?.canonImageUrl).toBe('')
    expect(parsed?.canonCreationId).toBe('')
    expect(parsed?.canonExpiresAt).toBe('')
  })

  it('parse keeps a canon attachment with no expiry info (legacy record)', () => {
    const parsed = parseStudioCharacter({
      ...makeProfile(),
      canonImageUrl: 'canon.webp',
      canonCreationId: 'img_x',
    })
    expect(parsed?.canonImageUrl).toBe('canon.webp')
    expect(parsed?.canonCreationId).toBe('img_x')
  })

  it('expiresAt round-trips through localStorage', () => {
    const profile = makeProfile()
    profile.canonImageUrl = 'canon.webp'
    profile.canonCreationId = 'img_live'
    profile.canonExpiresAt = future
    profile.views.front = { imageUrl: 'front.webp', expiresAt: future }
    const storage = expiryStorage()
    saveStudioCharacters([profile], storage)
    const loaded = loadStudioCharacters(storage)
    expect(loaded).toHaveLength(1)
    expect(loaded[0].canonExpiresAt).toBe(future)
    expect(loaded[0].views.front).toEqual({ imageUrl: 'front.webp', expiresAt: future })
  })

  it('pruneExpiredCharacterRefs clears only the expired slots', () => {
    const profile = makeProfile()
    profile.canonImageUrl = 'canon.webp'
    profile.canonCreationId = 'img_dead'
    profile.canonExpiresAt = past
    profile.views.front = { imageUrl: 'front.webp', expiresAt: past }
    profile.views.threeQuarter = { imageUrl: 'side.webp', expiresAt: future }
    profile.views.rear = { imageUrl: 'rear.webp' }
    pruneExpiredCharacterRefs(profile)
    expect(profile.canonImageUrl).toBe('')
    expect(profile.canonCreationId).toBe('')
    expect(profile.canonExpiresAt).toBe('')
    expect(profile.views.front.imageUrl).toBe('')
    expect(profile.views.front.expiresAt).toBeUndefined()
    expect(profile.views.threeQuarter).toEqual({ imageUrl: 'side.webp', expiresAt: future })
    expect(profile.views.rear.imageUrl).toBe('rear.webp')
  })
})

describe('splitLines', () => {
  it('splits one-per-line input, trims, drops empties, caps the count', () => {
    expect(splitLines('平静\n\n 好奇 \n微笑\n', 6)).toEqual(['平静', '好奇', '微笑'])
    expect(splitLines('a\nb\nc\nd', 2)).toEqual(['a', 'b'])
  })
})

describe('LOCKED / FREE chip items', () => {
  it('splits on 、 only, trims, drops empties and duplicates', () => {
    expect(splitLockedFreeItems('脸型、 左眉疤痕 、、发型、脸型')).toEqual(['脸型', '左眉疤痕', '发型'])
    expect(splitLockedFreeItems('')).toEqual([])
    expect(splitLockedFreeItems('表情、姿势')).toEqual(['表情', '姿势'])
  })

  it('keeps other punctuation inside one item so legacy text survives', () => {
    // A legacy item written with commas must not be torn apart.
    expect(splitLockedFreeItems('左眉疤痕，长3cm、发型')).toEqual(['左眉疤痕，长3cm', '发型'])
    expect(joinLockedFreeItems(splitLockedFreeItems('左眉疤痕，长3cm、发型'))).toBe('左眉疤痕，长3cm、发型')
  })

  it('joins items with 、', () => {
    expect(joinLockedFreeItems(['脸型', '发型'])).toBe('脸型、发型')
    expect(joinLockedFreeItems([])).toBe('')
  })

  it('partitions a stored string into known chips and custom items', () => {
    expect(partitionLockedFreeItems('脸型、左眉疤痕、发型、服装', studioCharacterLockedOptions)).toEqual({
      selected: ['脸型', '发型'],
      custom: ['左眉疤痕', '服装'],
    })
    expect(partitionLockedFreeItems('表情、姿势', studioCharacterFreeOptions)).toEqual({
      selected: ['表情', '姿势'],
      custom: [],
    })
    expect(partitionLockedFreeItems('', studioCharacterLockedOptions)).toEqual({ selected: [], custom: [] })
  })

  it('round-trips a legacy free-text value without losing anything', () => {
    const legacy = '脸型、眼睛颜色、左眉疤痕、发型、服装'
    expect(joinLockedFreeItems(splitLockedFreeItems(legacy))).toBe(legacy)
    const { selected, custom } = partitionLockedFreeItems(legacy, studioCharacterLockedOptions)
    expect([...selected, ...custom].sort()).toEqual(splitLockedFreeItems(legacy).sort())
  })

  it('chip option terms are unique within each list', () => {
    for (const options of [studioCharacterLockedOptions, studioCharacterFreeOptions]) {
      const terms = options.map((option) => option.term)
      expect(new Set(terms).size).toBe(terms.length)
      const ids = options.map((option) => option.id)
      expect(new Set(ids).size).toBe(ids.length)
    }
  })
})
