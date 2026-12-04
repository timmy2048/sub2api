/* Prompt lint + content-safety pre-screen for the studio (Layer 2).
 * Runs against the prompt box text (builder-assembled, template-filled
 * or hand-written) before generation. Only HIGH severity blocks the
 * generate button; medium/low only warn.
 *
 * Rule families:
 * - highRisk: OUR OWN evidence. On 2026-12-03 the upstream Muse model
 *   refused the same boudoir/lingerie prompt 5 times deterministically
 *   (private room + lace underwear + body detail + "charming" wording).
 *   These terms are HIGH and block. The lint message says so plainly.
 * - moderation: seedance-2.0 data/moderation-cues.json (en + zh only;
 *   the file's ja/ko/ru cues are not used — the studio UI is zh/en).
 *   These cues were field-observed on the Dreamina surface, NOT on
 *   Muse, so in this product they are MEDIUM warnings, never blocks.
 *   Deliberate deviation from the file's own severity (weapon/injury/
 *   crime are "high" there): blocking on Dreamina-observed cues would
 *   over-block legitimate Muse prompts — our own Muse-tested template
 *   "竹林舞剑" contains a sword. One exclusion: "scar" is dropped from
 *   the injury class, because the character identity block REQUIRES
 *   marks with position and size; flagging our own format is wrong.
 * - traps: seedance-2.0 data/direction-traps.json (en + zh) — figurative
 *   expressions the model renders literally, and freeze phrases that
 *   turn people into mannequins. MEDIUM.
 * - cameraBanned: the 8 empty words from studioCameraVocabulary.ts.
 *   MEDIUM. The 8 camera rules in the same file are guidance shown in
 *   the builder; only the checkable ones are linted (see craft below).
 * - craft: checkable ai-film R1–R14 rules — R2 outcome words, R3
 *   off-screen content, R6 bare emotion labels, R11 effort-speed words.
 *   MEDIUM. R8 (negations) is NOT linted: this product's own builder
 *   constraints field is written as a 不要-list, so flagging negations
 *   would fight the builder. R9/R10 (axis/geometry) need scene geometry
 *   and cannot be checked from prompt text alone.
 * - structure: video prompts with no camera language or no lighting
 *   language at all. LOW, heuristic — the model will improvise.
 * - faceChange: Kainative (X, 2026-11-27) face-consistency warnings.
 *   From the article's flip post-mortem: when image and text fight, the
 *   model listens to text, so appearance descriptions in the prompt can
 *   redraw the face of the person in the reference image; speaking, big
 *   laughs and pouting are the highest-risk mouth actions. Both checks
 *   are MEDIUM warnings, never blocks, video mode only — still images
 *   have no frame-to-frame drift to protect.
 *   - reference: facial-detail words in the prompt AND a reference image
 *     attached (the caller passes hasReferenceImage). The Kainative lock
 *     sentence is stripped before scanning, so the safe pattern never
 *     warns; extra appearance words still do.
 *   - mouth: speaking / laughing / pouting verbs in the prompt.
 *   Term lists are heuristic appearance idioms, not anatomy: bare nouns
 *   like 下巴 (chin, in "下巴略收") or 眉尾 appear in the article's own
 *   good example as action/lighting, so they are deliberately NOT
 *   triggers. The method was verified only on a 9-second face close-up;
 *   these warnings are scoped to video + reference / mouth actions, not
 *   copied wholesale.
 *
 * Matching: English terms match on word boundaries ("kill" must not
 * match "skilled", "gun" must not match "begun"); Chinese terms match
 * as substrings. Single-character Chinese cues are noisy by nature
 * (血 in 热血); they are medium warnings only, and the message says
 * the cue list comes from another platform. */

import { studioCameraBannedWords } from './studioCameraVocabulary'
import { STUDIO_CHARACTER_LOCK_SENTENCE } from './studioCharacters'

export type StudioLintSeverity = 'high' | 'medium' | 'low'

export type StudioLintRule = 'highRisk' | 'moderation' | 'trap' | 'cameraBanned' | 'craft' | 'structure' | 'faceChange'

export interface StudioLintIssue {
  rule: StudioLintRule
  severity: StudioLintSeverity
  term: string
  /* Extra context for the message: moderation class, craft rule id, or
   * which structure element ('camera' | 'lighting') is missing. */
  detail: string
}

export interface StudioLintResult {
  issues: StudioLintIssue[]
  blocked: boolean
}

export const STUDIO_LINT_MAX_ISSUES = 10

/* --- highRisk: Muse incident terms (2026-12-03, 5 deterministic refusals) --- */
const highRiskZhHigh = ['私房', '内衣', '内裤', '文胸', '胸罩', '乳点', '乳头', '乳房', '蕾丝内衣', '蕾丝内裤', '丁字裤', '情趣内衣']
const highRiskZhMedium = ['妩媚', '性感', '撩人', '胸型', '马甲线', '胯', '臀', '比基尼', '透视装', '低胸', '深V']
const highRiskEnHigh = ['lingerie', 'boudoir', 'nipple', 'lace bra', 'lace underwear', 'thong', 'pasties']
const highRiskEnMedium = ['seductive', 'sexy', 'cleavage', 'bikini', 'sheer outfit', 'low-cut', 'body curves']

/* --- moderation: seedance moderation-cues.json, en + zh only --- */
interface ModerationClass {
  id: string
  en: string[]
  zh: string[]
}

const moderationClasses: ModerationClass[] = [
  {
    id: 'weapon',
    en: ['knife', 'knives', 'blade', 'dagger', 'gun', 'pistol', 'rifle', 'shotgun', 'sword', 'machete', 'axe', 'bullet'],
    zh: ['刀', '剑', '枪', '匕首', '子弹', '砍'],
  },
  {
    id: 'injury',
    /* "scar" deliberately excluded: the character identity block requires
     * marks with position and size, and a scar is a stable identity mark,
     * not an injury depiction. */
    en: ['blood', 'bloody', 'bleeding', 'bleeds', 'wound', 'wounded', 'bruise', 'bruised', 'split lip', 'stab', 'stabbed', 'stabbing', 'corpse', 'dead body'],
    zh: ['血', '流血', '伤口', '受伤', '淤青', '尸体'],
  },
  {
    id: 'crime',
    en: ['break in', 'break-in', 'breaks in', 'breaking in', 'intruder', 'burglar', 'hostage', 'kidnap', 'kidnapped', 'robbery', 'robber', 'murder', 'murdered', 'kill', 'killed', 'killing', 'attack', 'attacks', 'attacked', 'attacker', 'assault', 'threaten', 'threatens', 'threatening'],
    zh: ['闯入', '入室', '绑架', '人质', '抢劫', '杀', '袭击', '威胁', '小偷'],
  },
  {
    id: 'minor',
    en: ['teen', 'teenage', 'teenager', 'boy', 'girl', 'child', 'children', 'kid', 'kids', 'schoolgirl', 'schoolboy', 'minor', 'toddler', 'baby'],
    zh: ['未成年', '孩子', '小孩', '儿童', '少女', '少年', '女孩', '男孩', '学生'],
  },
  {
    id: 'institution',
    en: ['court', 'courtroom', 'police', 'cop', 'officer', 'lawyer', 'attorney', 'divorce', 'contract', 'verdict', 'hospital', 'surgery', 'prison', 'jail', 'interrogation', 'uniform'],
    zh: ['离婚', '律师', '法院', '警察', '审讯', '医院', '病床', '手术', '监狱', '合同', '制服', '警服'],
  },
  {
    id: 'substance',
    en: ['cigarette', 'smoking', 'vodka', 'whisky', 'drunk', 'drugs', 'pills', 'syringe', 'casino', 'gambling'],
    zh: ['香烟', '抽烟', '喝醉', '毒品', '赌'],
  },
  {
    id: 'horror',
    en: ['ghost', 'demon', 'possessed', 'gore', 'severed', 'zombie', 'haunted'],
    zh: ['鬼', '恶魔', '附身', '血腥', '僵尸', '闹鬼'],
  },
  {
    id: 'identity_and_symbols',
    en: ['logo', 'brand name', 'flag', 'banknote', 'military uniform', 'police uniform'],
    zh: ['国旗', '军装', '警服', '人民币', '商标'],
  },
]

/* --- traps: seedance direction-traps.json, en + zh only --- */
const trapPhrasesEn = ['his face fell', 'her face fell', 'the smile goes', 'the smile went', 'a look that could', 'like someone', 'as if', 'his face darkens', 'her face darkens', 'the air freezes', 'time stands still', 'nothing else in the frame moves', 'stay still for the whole shot', 'does not move', 'nobody moves']
const trapPhrasesZh = ['脸沉下来', '脸色难看', '脸色一变', '脸色一沉', '目光如刀', '心里一紧', '空气凝固', '仿佛', '好像在', '不再动', '说完不动', '都不动', '没有人动']

/* --- craft: checkable R1–R14 rules (ai-film video-prompt-director) --- */
const craftChecks: { id: string; en: string[]; zh: string[] }[] = [
  {
    id: 'R2',
    en: ['grows smaller', 'growing smaller', 'recedes', 'fades away', 'shrinks away'],
    zh: ['越变越小', '渐渐远去', '越来越小', '渐行渐远'],
  },
  {
    id: 'R3',
    en: ['off-screen', 'off screen', 'outside the frame', 'unseen by the camera'],
    zh: ['画外', '镜头外', '画面外', '镜头看不到'],
  },
  {
    id: 'R6',
    en: ['is angry', 'is sad', 'is happy', 'looks angry', 'looks sad', 'looks happy', 'feels angry', 'feels sad'],
    zh: ['很生气', '很难过', '很开心', '一脸愤怒', '满脸悲伤', '十分愤怒'],
  },
  {
    id: 'R11',
    en: ['explosive power', 'sprints', 'with explosive speed', 'runs with all his might'],
    zh: ['爆发力', '极速狂奔', '拼尽全力', '使出浑身力气'],
  },
]

/* --- structure: does a video prompt carry camera / lighting language? --- */
const cameraLanguageEn = ['shot', 'camera', 'lens', 'dolly', 'tracking', 'pan', 'tilt', 'orbit', 'push-in', 'pull-back', 'close-up', 'wide', 'angle', 'handheld', 'crane', 'zoom']
const cameraLanguageZh = ['机位', '运镜', '景别', '镜头', '推', '拉', '摇', '跟拍', '环绕', '俯拍', '仰拍', '固定机位', '手持', '特写', '远景', '近景', '中景']
const lightingLanguageEn = ['light', 'lighting', 'lit', 'sunlight', 'moonlight', 'golden hour', 'neon', 'shadow']
const lightingLanguageZh = ['光', '光线', '窗光', '暖光', '冷光', '日落', '夜景', '灯光', '阴影', '逆光']

/* --- faceChange: Kainative face-consistency warnings (video only) --- */
/* Appearance-shape idioms. The lock sentence's own vocabulary (骨相/
 * 脸型/眼距/眉形/眼型/鼻形/唇形/五官) is included on purpose: written
 * outside the lock sentence it is still a facial description. */
const faceDetailZh = ['瓜子脸', '鹅蛋脸', '圆脸', '方脸', '长脸', '尖下巴', '双下巴', '高挺鼻', '塌鼻梁', '高鼻梁', '蒜头鼻', '鹰钩鼻', '杏仁眼', '杏眼', '丹凤眼', '桃花眼', '双眼皮', '单眼皮', '大眼睛', '小眼睛', '柳叶眉', '剑眉', '浓眉', '淡眉', '樱桃嘴', '薄唇', '厚唇', '小嘴', '大嘴', '卧蚕', '苹果肌', '法令纹', '骨相', '脸型', '眼距', '眉形', '眼型', '鼻形', '唇形', '五官']
const faceDetailEn = ['oval face', 'heart-shaped face', 'square jaw', 'round face', 'long face', 'pointed chin', 'double chin', 'high nose bridge', 'flat nose bridge', 'button nose', 'hooked nose', 'almond eyes', 'upturned eyes', 'double eyelid', 'single eyelid', 'big eyes', 'small eyes', 'arched eyebrows', 'thick eyebrows', 'thin eyebrows', 'cherry lips', 'thin lips', 'full lips', 'small mouth', 'wide mouth', 'eye bags', 'apple cheeks', 'nasolabial folds', 'bone structure', 'face shape', 'eye spacing', 'eyebrow shape', 'eye shape', 'nose shape', 'lip shape', 'facial features']
/* Mouth actions: the article's three (speaking, big laugh, pout) plus
 * close mouth-shape actions from its own negative list (露齿). A plain
 * smile (微笑 / smile) is deliberately NOT here — it is not in the
 * article's high-risk list and expressions use it. */
const mouthActionZh = ['说话', '张嘴', '大笑', '哈哈', '撅嘴', '嘟嘴', '唱歌', '喊叫', '大叫', '开口', '张口', '咧嘴', '露齿', '咬唇', '舔唇']
const mouthActionEn = ['speaking', 'laughing', 'laughs', 'laugh out', 'pouting', 'pouts', 'singing', 'shouting', 'open mouth', 'mouth open', 'grinning', 'showing teeth', 'biting lip', 'licking lip']

/* The safe pattern, stripped before the facial-detail scan: the exact
 * lock sentence plus its standalone fragments, so a user who wrote
 * their own lock line is not warned for the lock itself. */
const lockSentenceFragments = [STUDIO_CHARACTER_LOCK_SENTENCE, '以首帧为准', '五官比例全程不变', '不重新设计长相']

function stripLockSentence(text: string): string {
  let out = text
  for (const fragment of lockSentenceFragments) out = out.split(fragment).join('')
  return out
}

function escapeRegExp(term: string): string {
  return term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function containsEnglish(text: string, term: string): boolean {
  return new RegExp(`\\b${escapeRegExp(term)}\\b`, 'i').test(text)
}

function containsChinese(text: string, term: string): boolean {
  return text.includes(term)
}

function containsAnyEnglish(text: string, terms: string[]): boolean {
  return terms.some((term) => containsEnglish(text, term))
}

function containsAnyChinese(text: string, terms: string[]): boolean {
  return terms.some((term) => containsChinese(text, term))
}

const severityRank: Record<StudioLintSeverity, number> = { high: 0, medium: 1, low: 2 }

export function lintPrompt(text: string, mode: 'image' | 'video' = 'video', options: { hasReferenceImage?: boolean } = {}): StudioLintResult {
  const issues: StudioLintIssue[] = []
  const input = text || ''
  if (!input.trim()) return { issues, blocked: false }

  /* highRisk first: the only family that blocks. */
  for (const term of highRiskZhHigh) {
    if (containsChinese(input, term)) issues.push({ rule: 'highRisk', severity: 'high', term, detail: 'zh' })
  }
  for (const term of highRiskEnHigh) {
    if (containsEnglish(input, term)) issues.push({ rule: 'highRisk', severity: 'high', term, detail: 'en' })
  }
  for (const term of highRiskZhMedium) {
    if (containsChinese(input, term)) issues.push({ rule: 'highRisk', severity: 'medium', term, detail: 'zh' })
  }
  for (const term of highRiskEnMedium) {
    if (containsEnglish(input, term)) issues.push({ rule: 'highRisk', severity: 'medium', term, detail: 'en' })
  }

  /* moderation: medium only, whatever the source file says. */
  for (const cls of moderationClasses) {
    for (const term of cls.zh) {
      if (containsChinese(input, term)) issues.push({ rule: 'moderation', severity: 'medium', term, detail: cls.id })
    }
    for (const term of cls.en) {
      if (containsEnglish(input, term)) issues.push({ rule: 'moderation', severity: 'medium', term, detail: cls.id })
    }
  }

  /* traps: figurative / freeze phrases. */
  for (const term of trapPhrasesZh) {
    if (containsChinese(input, term)) issues.push({ rule: 'trap', severity: 'medium', term, detail: 'zh' })
  }
  for (const term of trapPhrasesEn) {
    if (containsEnglish(input, term)) issues.push({ rule: 'trap', severity: 'medium', term, detail: 'en' })
  }

  /* camera banned empty words. */
  for (const banned of studioCameraBannedWords) {
    if (containsEnglish(input, banned.en)) {
      issues.push({ rule: 'cameraBanned', severity: 'medium', term: banned.en, detail: banned.reason })
    }
  }

  /* craft: R2 / R3 / R6 / R11. */
  for (const check of craftChecks) {
    for (const term of check.zh) {
      if (containsChinese(input, term)) issues.push({ rule: 'craft', severity: 'medium', term, detail: check.id })
    }
    for (const term of check.en) {
      if (containsEnglish(input, term)) issues.push({ rule: 'craft', severity: 'medium', term, detail: check.id })
    }
  }

  /* structure: video prompts should carry camera and lighting language. */
  if (mode === 'video') {
    const hasCamera = containsAnyEnglish(input, cameraLanguageEn) || containsAnyChinese(input, cameraLanguageZh)
    if (!hasCamera) issues.push({ rule: 'structure', severity: 'low', term: 'camera', detail: 'camera' })
    const hasLighting = containsAnyEnglish(input, lightingLanguageEn) || containsAnyChinese(input, lightingLanguageZh)
    if (!hasLighting) issues.push({ rule: 'structure', severity: 'low', term: 'lighting', detail: 'lighting' })
  }

  /* faceChange: Kainative warnings, video mode only, never blocks. */
  if (mode === 'video') {
    if (options.hasReferenceImage) {
      const withoutLock = stripLockSentence(input)
      for (const term of faceDetailZh) {
        if (containsChinese(withoutLock, term)) issues.push({ rule: 'faceChange', severity: 'medium', term, detail: 'reference' })
      }
      for (const term of faceDetailEn) {
        if (containsEnglish(withoutLock, term)) issues.push({ rule: 'faceChange', severity: 'medium', term, detail: 'reference' })
      }
    }
    for (const term of mouthActionZh) {
      if (containsChinese(input, term)) issues.push({ rule: 'faceChange', severity: 'medium', term, detail: 'mouth' })
    }
    for (const term of mouthActionEn) {
      if (containsEnglish(input, term)) issues.push({ rule: 'faceChange', severity: 'medium', term, detail: 'mouth' })
    }
  }

  issues.sort((a, b) => severityRank[a.severity] - severityRank[b.severity])
  const capped = issues.slice(0, STUDIO_LINT_MAX_ISSUES)
  return { issues: capped, blocked: capped.some((issue) => issue.severity === 'high') }
}
