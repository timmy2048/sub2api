/* Character profiles for the studio (Layer 2).
 * Sources: character-continuity-skill (identity-block format, turnaround
 * phrasing, LOCKED/FREE lines), hechucaixuanzhi/character-anchor-skill
 * (anchor-card structure, feedback loop), nigo-studio/ai-film-skills
 * (three-view recipe: bust-up / full body front / full body rear, and
 * the Brief fields EYES/SKIN/HAIR expanded into specifics).
 * Adapted to Muse: no @Image syntax, no Seedance model IDs, no combined
 * three-panel sheet — continuity wins, so the three views are THREE
 * SEPARATE generations, one angle each, from the canon close-up.
 * First version stored profiles in browser localStorage only. Profiles now
 * live on the backend (studio_characters, one row per profile per user) and
 * follow the account across browsers and devices. localStorage is only
 * read once, to migrate profiles created before the backend existed: if
 * the backend list is empty and the local key still holds profiles, they
 * are uploaded once and the key is deleted. After that the key is never
 * read again. The identity block is pasted VERBATIM into the prompt
 * (three-view prompt / editor "fill prompt") on those paths.
 *
 * "Use" is different since the Kainative optimisation:
 * it inserts the first-frame lock sentence below instead of the verbatim
 * identity block — the article showed verbatim facial details make the
 * model redraw someone else's face when image and text fight. The profile
 * itself (LOCKED/FREE fields, three views) is unchanged; only what "use"
 * pastes changed.
 *
 * Honesty line, enforced by the UI: Muse video does not lock a person's
 * likeness. The lock sentence + first-frame reference make the face hold
 * more often, but never promise the same face. */

export type StudioCharacterViewId = 'front' | 'threeQuarter' | 'rear'

export const studioCharacterViewIds: StudioCharacterViewId[] = ['front', 'threeQuarter', 'rear']

export interface StudioCharacterViewRef {
  imageUrl: string
  /* Expiry of the attached media link (from the source creation's
   * expires_at). Absent = unknown expiry (legacy record): kept. */
  expiresAt?: string
}

export interface StudioCharacterCorrection {
  text: string
  createdAt: string
}

export interface StudioCharacterProfile {
  id: string
  name: string
  /* Identity block, continuity format. Age is a RANGE, marks carry
   * position + size, LOCKED/FREE declare where the model may improvise. */
  ageRange: string
  build: string
  face: string
  hair: string
  marks: string
  skin: string
  wardrobe: string
  locked: string
  free: string
  /* Expression list (ai-film: six expressions) and outfit options. */
  expressions: string[]
  clothing: string[]
  /* Canon close-up reference (a My Works image URL), and one attached
   * reference image per view. URLs are the 12-hour media links; when a
   * link expires the slot is dropped — expired references never survive
   * as prompt-only slots, and expired works never appear in My Works. */
  canonImageUrl: string
  canonCreationId: string
  canonExpiresAt: string
  views: Record<StudioCharacterViewId, StudioCharacterViewRef>
  /* Correction log (anchor's feedback loop, simplified): what drifted
   * and what to change next time, appended by the user. */
  corrections: StudioCharacterCorrection[]
  createdAt: string
  updatedAt: string
}

export const STUDIO_CHARACTERS_KEY = 'studio.characters.v1'

export const STUDIO_CHARACTER_MAX_EXPRESSIONS = 6
export const STUDIO_CHARACTER_MAX_CLOTHING = 8

export function newCharacterId(): string {
  try {
    const cryptoObj = (globalThis as { crypto?: { randomUUID?: () => string } }).crypto
    if (cryptoObj?.randomUUID) return `char_${cryptoObj.randomUUID()}`
  } catch {
    /* fall through to the timestamp fallback */
  }
  return `char_${Date.now().toString(36)}_${Math.floor(Math.random() * 1e6).toString(36)}`
}

export function emptyStudioCharacter(): StudioCharacterProfile {
  const now = new Date().toISOString()
  return {
    id: newCharacterId(),
    name: '',
    ageRange: '',
    build: '',
    face: '',
    hair: '',
    marks: '',
    skin: '',
    wardrobe: '',
    locked: '',
    free: '',
    expressions: [],
    clothing: [],
    canonImageUrl: '',
    canonCreationId: '',
    canonExpiresAt: '',
    views: {
      front: { imageUrl: '' },
      threeQuarter: { imageUrl: '' },
      rear: { imageUrl: '' },
    },
    corrections: [],
    createdAt: now,
    updatedAt: now,
  }
}

function cleanLine(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

/* True when an expiry timestamp is present and already passed. Absent,
 * empty or unparseable means unknown expiry: kept, never pruned. */
export function isExpiredAt(expiresAt: string | undefined | null, nowMs: number = Date.now()): boolean {
  if (!expiresAt) return false
  const time = new Date(expiresAt).getTime()
  return Number.isFinite(time) && time <= nowMs
}

/* Drop reference slots whose media link has expired: the canon close-up
 * and any attached view image. Slots with no expiry info are kept. */
export function pruneExpiredCharacterRefs(profile: StudioCharacterProfile, nowMs: number = Date.now()): void {
  if (isExpiredAt(profile.canonExpiresAt, nowMs)) {
    profile.canonImageUrl = ''
    profile.canonCreationId = ''
    profile.canonExpiresAt = ''
  }
  for (const id of studioCharacterViewIds) {
    const slot = profile.views[id]
    if (isExpiredAt(slot.expiresAt, nowMs)) {
      slot.imageUrl = ''
      delete slot.expiresAt
    }
  }
}

function cleanList(value: unknown, max: number): string[] {
  if (!Array.isArray(value)) return []
  return value
    .filter((item): item is string => typeof item === 'string')
    .map((item) => item.trim())
    .filter((item) => item.length > 0)
    .slice(0, max)
}

/* Validate one stored record; unknown fields are dropped, bad records
 * return null instead of throwing. */
export function parseStudioCharacter(value: unknown): StudioCharacterProfile | null {
  if (!value || typeof value !== 'object') return null
  const source = value as Partial<StudioCharacterProfile>
  if (typeof source.id !== 'string' || !source.id) return null
  if (typeof source.name !== 'string' || !source.name.trim()) return null
  const views: Record<StudioCharacterViewId, StudioCharacterViewRef> = { front: { imageUrl: '' }, threeQuarter: { imageUrl: '' }, rear: { imageUrl: '' } }
  const rawViews = source.views as Partial<Record<StudioCharacterViewId, Partial<StudioCharacterViewRef>>> | undefined
  if (rawViews && typeof rawViews === 'object') {
    for (const id of studioCharacterViewIds) {
      const slot = rawViews[id]
      if (slot && typeof slot === 'object') {
        const imageUrl = cleanLine(slot.imageUrl)
        const expiresAt = cleanLine(slot.expiresAt)
        views[id] = expiresAt ? { imageUrl, expiresAt } : { imageUrl }
      }
    }
  }
  const corrections = Array.isArray(source.corrections)
    ? source.corrections
      .filter((item): item is StudioCharacterCorrection =>
        !!item && typeof item === 'object' && typeof (item as StudioCharacterCorrection).text === 'string' &&
        !!(item as StudioCharacterCorrection).text.trim())
      .map((item) => ({ text: item.text.trim(), createdAt: typeof item.createdAt === 'string' ? item.createdAt : '' }))
    : []
  const now = new Date().toISOString()
  const profile: StudioCharacterProfile = {
    id: source.id,
    name: source.name.trim(),
    ageRange: cleanLine(source.ageRange),
    build: cleanLine(source.build),
    face: cleanLine(source.face),
    hair: cleanLine(source.hair),
    marks: cleanLine(source.marks),
    skin: cleanLine(source.skin),
    wardrobe: cleanLine(source.wardrobe),
    locked: cleanLine(source.locked),
    free: cleanLine(source.free),
    expressions: cleanList(source.expressions, STUDIO_CHARACTER_MAX_EXPRESSIONS),
    clothing: cleanList(source.clothing, STUDIO_CHARACTER_MAX_CLOTHING),
    canonImageUrl: cleanLine(source.canonImageUrl),
    canonCreationId: cleanLine(source.canonCreationId),
    canonExpiresAt: cleanLine(source.canonExpiresAt),
    views,
    corrections,
    createdAt: typeof source.createdAt === 'string' && source.createdAt ? source.createdAt : now,
    updatedAt: typeof source.updatedAt === 'string' && source.updatedAt ? source.updatedAt : now,
  }
  /* Expired attachments vanish on load: the slot is gone, not kept as a
   * prompt-only reference. */
  pruneExpiredCharacterRefs(profile)
  return profile
}

function safeStorage(): Storage | null {
  try {
    return typeof localStorage !== 'undefined' ? localStorage : null
  } catch {
    return null
  }
}

export function loadStudioCharacters(storage: Storage | null = safeStorage()): StudioCharacterProfile[] {
  if (!storage) return []
  try {
    const raw = storage.getItem(STUDIO_CHARACTERS_KEY)
    if (!raw) return []
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .map((item) => parseStudioCharacter(item))
      .filter((item): item is StudioCharacterProfile => item !== null)
  } catch {
    return []
  }
}

export function saveStudioCharacters(profiles: StudioCharacterProfile[], storage: Storage | null = safeStorage()): void {
  if (!storage) return
  try {
    storage.setItem(STUDIO_CHARACTERS_KEY, JSON.stringify(profiles))
  } catch {
    /* Storage full or unavailable: profiles stay in memory for the session. */
  }
}

/* Delete the legacy local key after a successful one-time migration to
 * the backend. Kept separate from load/save so the migration step is
 * explicit and only runs once the backend holds the profiles. */
export function clearStoredStudioCharacters(storage: Storage | null = safeStorage()): void {
  if (!storage) return
  try {
    storage.removeItem(STUDIO_CHARACTERS_KEY)
  } catch {
    /* A stale key that cannot be removed is harmless: it is never read again. */
  }
}

/* Assemble the identity block in continuity format. Empty fields are
 * skipped; the block is the verbatim text injected into prompts. */
export function buildIdentityBlock(profile: Pick<StudioCharacterProfile, 'name' | 'ageRange' | 'build' | 'face' | 'hair' | 'marks' | 'skin' | 'wardrobe' | 'locked' | 'free'>): string {
  const lines: string[] = [`IDENTITY — ${profile.name.trim() || 'Character'}`]
  const fields: [string, string][] = [
    ['Age', profile.ageRange],
    ['Build', profile.build],
    ['Face', profile.face],
    ['Hair', profile.hair],
    ['Marks', profile.marks],
    ['Skin', profile.skin],
  ]
  for (const [label, value] of fields) {
    const text = value.trim()
    if (text) lines.push(`${label}: ${text}`)
  }
  const wardrobe = profile.wardrobe.trim()
  if (wardrobe) {
    lines.push('')
    lines.push(`WARDROBE (locked): ${wardrobe}`)
  }
  const locked = profile.locked.trim()
  const free = profile.free.trim()
  if (locked || free) lines.push('')
  if (locked) lines.push(`LOCKED: ${locked}`)
  if (free) lines.push(`FREE: ${free}`)
  return lines.join('\n')
}

/* The full verbatim description: identity block, then the expression
 * list and outfit options as single lines. */
export function buildCharacterDescription(profile: StudioCharacterProfile): string {
  const parts = [buildIdentityBlock(profile)]
  if (profile.expressions.length > 0) parts.push(`Expressions: ${profile.expressions.join(', ')}.`)
  if (profile.clothing.length > 0) parts.push(`Outfit options: ${profile.clothing.join('; ')}.`)
  return parts.join('\n')
}

/* First-frame lock sentence, VERBATIM from Kainative's article
 * "一条 6000 字的 Muse 提示词，为什么能逼真到这个程度？" (X, 2026-11-27),
 * section 五 复制 1. The article's fix in one line — 脸交给图，文字只管动作:
 * delete every appearance description and replace it with this sentence,
 * so the model keeps the face from the first frame instead of redrawing
 * it from text. Deliberately overrides the PR #35 design (verbatim LOCKED
 * details into the builder characters field): the user approved that
 * conflict on 2026-12-04. Only the sentence is used here, not the
 * surrounding 复制 1 block — its first paragraph is a 9-second face
 * close-up preamble, not a lock sentence. */
export const STUDIO_CHARACTER_LOCK_SENTENCE =
  '用首帧锁定同一张脸的骨相、脸型、眼距、眉形、眼型、鼻形、唇形和原有的小痣，五官比例全程不变，不重新设计长相。具体特征全部以首帧为准。皮肤保留首帧的质感和细小肌理，不额外添加首帧没有的粗毛孔、斑点或痣。'

/* What "use" pastes into the builder characters field: the lock sentence
 * (never the verbatim facial details), then the changeable FREE parts —
 * expressions and outfit options — in the same format as
 * buildCharacterDescription. The still photo is still set as the
 * reference image by the caller, exactly as before. */
export function buildCharacterLockDescription(profile: StudioCharacterProfile): string {
  const parts = [`IDENTITY — ${profile.name.trim() || 'Character'}`, STUDIO_CHARACTER_LOCK_SENTENCE]
  if (profile.expressions.length > 0) parts.push(`Expressions: ${profile.expressions.join(', ')}.`)
  if (profile.clothing.length > 0) parts.push(`Outfit options: ${profile.clothing.join('; ')}.`)
  return parts.join('\n')
}

export interface StudioCharacterViewSpec {
  id: StudioCharacterViewId
  instruction: string
}

export const studioCharacterViewSpecs: StudioCharacterViewSpec[] = [
  {
    id: 'front',
    instruction: 'front bust-up portrait, chest-up, facing camera, head and shoulders',
  },
  {
    id: 'threeQuarter',
    instruction: 'three-quarter full-body view, standing straight, arms relaxed at sides, feet visible',
  },
  {
    id: 'rear',
    instruction: 'rear full-body view, seen from directly behind, heels visible',
  },
]

/* One view prompt per generation, from the canon close-up. Continuity's
 * turnaround phrasing: "rotate the camera", never "turn the head" —
 * the second invites a new pose and often a new face. The negative list
 * states what must not change. Never a combined three-panel sheet. */
export function buildThreeViewPrompt(profile: StudioCharacterProfile, view: StudioCharacterViewId): string {
  const spec = studioCharacterViewSpecs.find((item) => item.id === view) ?? studioCharacterViewSpecs[0]
  const identity = buildIdentityBlock(profile)
  return [
    'Same person, same face, same hair, same wardrobe, same lighting.',
    `Rotate the camera to a ${spec.instruction} of the same subject.`,
    'Neutral expression, mouth closed, head level, shoulders square.',
    'Identical even lighting, identical plain background.',
    'Do not change facial structure, age, hairstyle, skin tone or clothing.',
    '',
    identity,
    '',
    'Do not show: different person, different face, changed hairstyle, changed clothing, new expression, tilted head, different lighting, different background, stylised, beautified.',
  ].join('\n')
}

/* Split a textarea (one expression / outfit per line) into a clean list. */
export function splitLines(text: string, max: number): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
    .slice(0, max)
}

/* LOCKED / FREE chip options. The stored value is the plain Chinese
 * term; the profile string joins items with 、 (the old placeholder's
 * convention). The editor shows the options as toggleable chips plus
 * a custom input, and composes the same string — no backend change,
 * no migration. The displayed chip label is translated via
 * studio.characters.lockedOptions.<id> / freeOptions.<id>; the term
 * itself is what gets stored. */
export interface StudioCharacterLockedFreeOption {
  id: string
  term: string
}

export const studioCharacterLockedOptions: StudioCharacterLockedFreeOption[] = [
  { id: 'faceShape', term: '脸型' },
  { id: 'eyeShape', term: '眼睛形状' },
  { id: 'eyeColor', term: '眼睛颜色' },
  { id: 'nose', term: '鼻子' },
  { id: 'mouth', term: '嘴' },
  { id: 'marks', term: '特征标记' },
  { id: 'hairstyle', term: '发型' },
  { id: 'hairColor', term: '发色' },
  { id: 'skin', term: '肤色' },
  { id: 'build', term: '体型' },
  { id: 'ageRange', term: '年龄区间' },
]

export const studioCharacterFreeOptions: StudioCharacterLockedFreeOption[] = [
  { id: 'expression', term: '表情' },
  { id: 'clothing', term: '服装' },
  { id: 'pose', term: '姿势' },
  { id: 'headAngle', term: '头角度' },
  { id: 'background', term: '背景' },
  { id: 'lighting', term: '光线' },
  { id: 'camera', term: '镜头' },
  { id: 'action', term: '动作' },
]

/* Split a LOCKED / FREE string into items. Only 、 separates: any
 * other punctuation stays inside one item, so legacy free text
 * round-trips untouched. Duplicates collapse, order is kept. */
export function splitLockedFreeItems(value: string): string[] {
  const seen = new Set<string>()
  const items: string[] = []
  for (const part of value.split('、')) {
    const item = part.trim()
    if (item && !seen.has(item)) {
      seen.add(item)
      items.push(item)
    }
  }
  return items
}

export function joinLockedFreeItems(items: string[]): string {
  return items.join('、')
}

/* Partition a stored string into the known chips it contains and the
 * custom items left over. Custom items keep their original order. */
export function partitionLockedFreeItems(
  value: string,
  options: StudioCharacterLockedFreeOption[],
): { selected: string[]; custom: string[] } {
  const terms = new Set(options.map((option) => option.term))
  const selected: string[] = []
  const custom: string[] = []
  for (const item of splitLockedFreeItems(value)) {
    if (terms.has(item)) selected.push(item)
    else custom.push(item)
  }
  return { selected, custom }
}
