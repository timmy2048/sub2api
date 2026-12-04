/* Character profiles for the studio: a reusable person for image and
 * video generation.
 *
 * The model is deliberately small — a prompt can cover everything, and
 * the feature items exist only to help a new user start creating, the
 * way a game's character creator ("捏脸") lets you shape a character
 * without writing the prompt from scratch. A profile is:
 *   name + one reference image + feature items (age, build, face, hair,
 *   marks, skin, wardrobe, expressions, clothing).
 * One rule for every item: filled means "change it to this", empty means
 * "keep it as in the reference image". There is no canon slot, no
 * LOCKED / FREE, no correction log, no stored three-view slots — the
 * reference image is just the reference image, shared by image and
 * video generation, and the prompt carries the change / keep
 * instructions each time.
 *
 * Profiles live on the backend (studio_characters, one row per profile
 * per user) and follow the account across browsers and devices.
 * localStorage is only read once, to migrate profiles created before
 * the backend existed: if the backend list is empty and the local key
 * still holds profiles, they are uploaded once and the key is deleted.
 * After that the key is never read again.
 *
 * Prompt assembly: the identity block is pasted into the prompt (the
 * editor "fill" path). When a reference image is set, the description
 * ends with "其余与参考图一致。" so "empty means keep" actually holds —
 * without that line the model is free to improvise the unfilled parts.
 * "Use" for video is different since the Kainative optimisation: it
 * inserts the first-frame lock sentence below instead of the verbatim
 * identity block — the article showed verbatim facial details make the
 * model redraw someone else's face when image and text fight. The
 * first frame there is the same reference image.
 *
 * Honesty line, enforced by the UI: Muse video does not lock a person's
 * likeness. The lock sentence + reference image make the face hold
 * more often, but never promise the same face. */

export type StudioCharacterViewId = 'front' | 'threeQuarter' | 'rear'

export const studioCharacterViewIds: StudioCharacterViewId[] = ['front', 'threeQuarter', 'rear']

export interface StudioCharacterProfile {
  id: string
  name: string
  /* Feature items ("捏脸" fields). Age is a RANGE, marks carry position
   * + size. Filled = change this aspect to the written value; empty =
   * keep it as in the reference image. */
  ageRange: string
  build: string
  face: string
  hair: string
  marks: string
  skin: string
  wardrobe: string
  /* Expression list (ai-film: six expressions) and outfit options. Same
   * rule: listed = use one of these, unlisted = keep as in the
   * reference image. */
  expressions: string[]
  clothing: string[]
  /* The reference image (a My Works image URL). URLs are the 12-hour
   * media links; when the link expires the slot is dropped — an expired
   * reference never survives as a prompt-only slot, and expired works
   * never appear in My Works. */
  referenceImageUrl: string
  referenceCreationId: string
  referenceExpiresAt: string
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
    expressions: [],
    clothing: [],
    referenceImageUrl: '',
    referenceCreationId: '',
    referenceExpiresAt: '',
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

/* Drop the reference slot when its media link has expired. A slot with
 * no expiry info is kept. */
export function pruneExpiredCharacterReference(profile: StudioCharacterProfile, nowMs: number = Date.now()): void {
  if (isExpiredAt(profile.referenceExpiresAt, nowMs)) {
    profile.referenceImageUrl = ''
    profile.referenceCreationId = ''
    profile.referenceExpiresAt = ''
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
 * return null instead of throwing. Records from the old model (canon,
 * LOCKED / FREE, views, corrections) parse cleanly with those fields
 * dropped — the new model has no place for them. */
export function parseStudioCharacter(value: unknown): StudioCharacterProfile | null {
  if (!value || typeof value !== 'object') return null
  const source = value as Partial<StudioCharacterProfile>
  if (typeof source.id !== 'string' || !source.id) return null
  if (typeof source.name !== 'string' || !source.name.trim()) return null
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
    expressions: cleanList(source.expressions, STUDIO_CHARACTER_MAX_EXPRESSIONS),
    clothing: cleanList(source.clothing, STUDIO_CHARACTER_MAX_CLOTHING),
    referenceImageUrl: cleanLine(source.referenceImageUrl),
    referenceCreationId: cleanLine(source.referenceCreationId),
    referenceExpiresAt: cleanLine(source.referenceExpiresAt),
    createdAt: typeof source.createdAt === 'string' && source.createdAt ? source.createdAt : now,
    updatedAt: typeof source.updatedAt === 'string' && source.updatedAt ? source.updatedAt : now,
  }
  /* An expired reference vanishes on load: the slot is gone, not kept
   * as a prompt-only reference. */
  pruneExpiredCharacterReference(profile)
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
export function buildIdentityBlock(profile: Pick<StudioCharacterProfile, 'name' | 'ageRange' | 'build' | 'face' | 'hair' | 'marks' | 'skin' | 'wardrobe'>): string {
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
    lines.push(`WARDROBE: ${wardrobe}`)
  }
  return lines.join('\n')
}

/* The full description for image generation: identity block, then the
 * expression list and outfit options as single lines. When a reference
 * image is set, the description ends with the keep line — filled items
 * say what to change, and everything else stays as in the reference
 * image. Without a reference image there is nothing to keep, so the
 * line is left out. */
export function buildCharacterDescription(profile: StudioCharacterProfile): string {
  const parts = [buildIdentityBlock(profile)]
  if (profile.expressions.length > 0) parts.push(`Expressions: ${profile.expressions.join(', ')}.`)
  if (profile.clothing.length > 0) parts.push(`Outfit options: ${profile.clothing.join('; ')}.`)
  if (profile.referenceImageUrl.trim()) parts.push('其余与参考图一致。')
  return parts.join('\n')
}

/* First-frame lock sentence, VERBATIM from Kainative's article
 * "一条 6000 字的 Muse 提示词，为什么能逼真到这个程度？" (X, 2026-11-27),
 * section 五 复制 1. The article's fix in one line — 脸交给图，文字只管动作:
 * delete every appearance description and replace it with this sentence,
 * so the model keeps the face from the first frame instead of redrawing
 * it from text. Only the sentence is used here, not the surrounding
 * 复制 1 block — its first paragraph is a 9-second face close-up
 * preamble, not a lock sentence. The first frame is the character's
 * reference image, the same one image generation uses. */
export const STUDIO_CHARACTER_LOCK_SENTENCE =
  '用首帧锁定同一张脸的骨相、脸型、眼距、眉形、眼型、鼻形、唇形和原有的小痣，五官比例全程不变，不重新设计长相。具体特征全部以首帧为准。皮肤保留首帧的质感和细小肌理，不额外添加首帧没有的粗毛孔、斑点或痣。'

/* What "use" pastes into the builder characters field: the lock sentence
 * (never the verbatim facial details), then the expressions and outfit
 * options — in the same format as buildCharacterDescription. The
 * reference image is set as the first frame by the caller. */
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

/* One per-side prompt, from the reference image. Continuity's turnaround
 * phrasing: "rotate the camera", never "turn the head" — the second
 * invites a new pose and often a new face. The negative list states what
 * must not change. Never a combined three-panel sheet. Sides are
 * generated one at a time, only the sides the user checked. */
export function buildCharacterViewPrompt(profile: StudioCharacterProfile, view: StudioCharacterViewId): string {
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
