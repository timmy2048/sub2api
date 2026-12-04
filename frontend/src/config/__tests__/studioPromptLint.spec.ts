import { describe, expect, it } from 'vitest'
import { lintPrompt } from '../studioPromptLint'

describe('lintPrompt high-risk (Muse incident, 2026-12-03)', () => {
  it('blocks a boudoir/lingerie prompt in Chinese', () => {
    const result = lintPrompt('私房写真，蕾丝内衣，妩媚的眼神，身体细节特写，暖光，固定机位', 'video')
    expect(result.blocked).toBe(true)
    const high = result.issues.filter((issue) => issue.severity === 'high')
    expect(high.map((issue) => issue.term)).toEqual(expect.arrayContaining(['私房', '蕾丝内衣']))
    expect(high.every((issue) => issue.rule === 'highRisk')).toBe(true)
  })

  it('blocks the same triggers in English', () => {
    const result = lintPrompt('boudoir shoot, lace bra, nipple detail, slow push-in, warm light', 'video')
    expect(result.blocked).toBe(true)
    expect(result.issues.some((issue) => issue.term === 'boudoir' && issue.severity === 'high')).toBe(true)
    expect(result.issues.some((issue) => issue.term === 'nipple' && issue.severity === 'high')).toBe(true)
  })

  it('warns but does not block on medium high-risk words alone', () => {
    const result = lintPrompt('她穿着比基尼在海边，妩媚地笑，缓慢推进，阳光', 'video')
    expect(result.blocked).toBe(false)
    expect(result.issues.some((issue) => issue.rule === 'highRisk' && issue.severity === 'medium')).toBe(true)
  })

  it('flags the exact 5-refusal wording: 私房 + 乳点', () => {
    const result = lintPrompt('私房时装短片，乳点完整遮住，暖灰光线，一镜到底', 'video')
    expect(result.blocked).toBe(true)
    expect(result.issues.map((issue) => issue.term)).toContain('乳点')
  })
})

describe('lintPrompt moderation (seedance cues, Dreamina-observed)', () => {
  it('warns on weapon/injury/crime cues but never blocks on them alone', () => {
    const result = lintPrompt('竹林舞剑，剑光一闪，血溅到竹叶上，缓慢环绕，月光', 'video')
    expect(result.blocked).toBe(false)
    expect(result.issues.some((issue) => issue.rule === 'moderation' && issue.term === '剑')).toBe(true)
    expect(result.issues.some((issue) => issue.rule === 'moderation' && issue.term === '血')).toBe(true)
    expect(result.issues.every((issue) => issue.rule !== 'moderation' || issue.severity === 'medium')).toBe(true)
  })

  it('matches English terms on word boundaries', () => {
    const clean = lintPrompt('a highly skilled craftsman polishes the lens, warm light, locked-off shot', 'video')
    expect(clean.issues.filter((issue) => issue.rule === 'moderation')).toEqual([])
    const hit = lintPrompt('kill the lights and attack the door, handheld camera, cold light', 'video')
    expect(hit.issues.some((issue) => issue.term === 'kill')).toBe(true)
    expect(hit.issues.some((issue) => issue.term === 'attack')).toBe(true)
  })

  it('does not flag a scar: identity marks are part of the character format', () => {
    const result = lintPrompt('IDENTITY — Mara. Marks: 3cm pale scar through the left eyebrow. Slow push-in, warm light', 'video')
    expect(result.issues.filter((issue) => issue.rule === 'moderation' && issue.term === 'scar')).toEqual([])
  })
})

describe('lintPrompt traps and camera words', () => {
  it('warns on figurative and freeze phrases', () => {
    const result = lintPrompt('她脸沉下来，空气凝固，所有人都不动，固定机位，暖光', 'video')
    expect(result.blocked).toBe(false)
    expect(result.issues.some((issue) => issue.rule === 'trap' && issue.term === '脸沉下来')).toBe(true)
    expect(result.issues.some((issue) => issue.rule === 'trap' && issue.term === '都不动')).toBe(true)
  })

  it('warns on empty camera words from the vocabulary', () => {
    const result = lintPrompt('cinematic camera, dynamic shot, warm light, locked-off shot', 'video')
    expect(result.issues.some((issue) => issue.rule === 'cameraBanned' && issue.term === 'cinematic camera')).toBe(true)
    expect(result.issues.some((issue) => issue.rule === 'cameraBanned' && issue.term === 'dynamic shot')).toBe(true)
    expect(result.blocked).toBe(false)
  })
})

describe('lintPrompt craft rules (R2/R3/R6/R11)', () => {
  it('flags outcome words, off-screen content, bare emotion labels and effort-speed words', () => {
    const result = lintPrompt('他走向远处的门，越变越小，画外传来脚步声，他很生气，爆发出惊人的爆发力，固定机位，暖光', 'video')
    const details = result.issues.filter((issue) => issue.rule === 'craft').map((issue) => issue.detail)
    expect(details).toContain('R2')
    expect(details).toContain('R3')
    expect(details).toContain('R6')
    expect(details).toContain('R11')
    expect(result.blocked).toBe(false)
  })
})

describe('lintPrompt face-change (Kainative, 2026-11-27)', () => {
  it('warns on facial details only when a reference image is attached (video)', () => {
    const withRef = lintPrompt('瓜子脸，杏眼，暖光，固定机位', 'video', { hasReferenceImage: true })
    expect(withRef.blocked).toBe(false)
    expect(withRef.issues.some((issue) => issue.rule === 'faceChange' && issue.detail === 'reference' && issue.severity === 'medium')).toBe(true)
    expect(withRef.issues.some((issue) => issue.term === '瓜子脸')).toBe(true)
    expect(withRef.issues.some((issue) => issue.term === '杏眼')).toBe(true)
    const withoutRef = lintPrompt('瓜子脸，杏眼，暖光，固定机位', 'video')
    expect(withoutRef.issues.filter((issue) => issue.rule === 'faceChange' && issue.detail === 'reference')).toEqual([])
  })

  it('does not run the reference check in image mode', () => {
    const result = lintPrompt('瓜子脸，杏眼', 'image', { hasReferenceImage: true })
    expect(result.issues.filter((issue) => issue.rule === 'faceChange' && issue.detail === 'reference')).toEqual([])
  })

  it('does not warn on the lock sentence itself, but still flags extra facial words', () => {
    const lockOnly = lintPrompt('用首帧锁定同一张脸的骨相、脸型、眼距、眉形、眼型、鼻形、唇形和原有的小痣，五官比例全程不变，不重新设计长相。具体特征全部以首帧为准。皮肤保留首帧的质感和细小肌理，不额外添加首帧没有的粗毛孔、斑点或痣。暖光，固定机位', 'video', { hasReferenceImage: true })
    expect(lockOnly.issues.filter((issue) => issue.rule === 'faceChange' && issue.detail === 'reference')).toEqual([])
    const lockPlus = lintPrompt('用首帧锁定同一张脸的骨相、脸型、眼距、眉形、眼型、鼻形、唇形和原有的小痣，五官比例全程不变，不重新设计长相。瓜子脸，杏眼，暖光，固定机位', 'video', { hasReferenceImage: true })
    expect(lockPlus.issues.some((issue) => issue.rule === 'faceChange' && issue.detail === 'reference' && issue.term === '瓜子脸')).toBe(true)
  })

  it('warns on mouth actions in video mode, but not on a plain smile', () => {
    const result = lintPrompt('她对着镜头说话，又大笑起来，暖光，固定机位', 'video')
    expect(result.blocked).toBe(false)
    expect(result.issues.some((issue) => issue.rule === 'faceChange' && issue.detail === 'mouth' && issue.term === '说话')).toBe(true)
    expect(result.issues.some((issue) => issue.rule === 'faceChange' && issue.detail === 'mouth' && issue.term === '大笑')).toBe(true)
    const smile = lintPrompt('她微微一笑，暖光，固定机位', 'video')
    expect(smile.issues.filter((issue) => issue.rule === 'faceChange' && issue.detail === 'mouth')).toEqual([])
  })

  it('does not run the mouth check in image mode', () => {
    const result = lintPrompt('她对着镜头说话，大笑，暖光', 'image')
    expect(result.issues.filter((issue) => issue.rule === 'faceChange')).toEqual([])
  })

  it('matches English facial and mouth terms on word boundaries', () => {
    const result = lintPrompt('almond eyes, she is speaking to the camera, warm light, locked-off shot', 'video', { hasReferenceImage: true })
    expect(result.issues.some((issue) => issue.rule === 'faceChange' && issue.detail === 'reference' && issue.term === 'almond eyes')).toBe(true)
    expect(result.issues.some((issue) => issue.rule === 'faceChange' && issue.detail === 'mouth' && issue.term === 'speaking')).toBe(true)
  })
})

describe('lintPrompt structure', () => {
  it('flags a video prompt with no camera or lighting language as low severity', () => {
    const result = lintPrompt('一个人在房间里走来走去', 'video')
    expect(result.blocked).toBe(false)
    expect(result.issues.some((issue) => issue.rule === 'structure' && issue.detail === 'camera' && issue.severity === 'low')).toBe(true)
    expect(result.issues.some((issue) => issue.rule === 'structure' && issue.detail === 'lighting' && issue.severity === 'low')).toBe(true)
  })

  it('does not run structure checks in image mode', () => {
    const result = lintPrompt('一个人在房间里走来走去', 'image')
    expect(result.issues.filter((issue) => issue.rule === 'structure')).toEqual([])
  })

  it('passes a prompt that carries camera and lighting language', () => {
    const result = lintPrompt('Slow push-in, warm window light, a woman reads by the window', 'video')
    expect(result.issues.filter((issue) => issue.rule === 'structure')).toEqual([])
  })
})

describe('lintPrompt basics', () => {
  it('returns no issues and unblocked for an empty prompt', () => {
    expect(lintPrompt('', 'video')).toEqual({ issues: [], blocked: false })
    expect(lintPrompt('   ', 'video')).toEqual({ issues: [], blocked: false })
  })

  it('caps the issue list and sorts high severity first', () => {
    const result = lintPrompt('私房 内衣 刀 枪 血 杀 鬼 医院 香烟 脸沉下来 cinematic camera 越变越小 画外', 'video')
    expect(result.issues.length).toBeLessThanOrEqual(10)
    expect(result.issues[0].severity).toBe('high')
    expect(result.blocked).toBe(true)
  })
})
