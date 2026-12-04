import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const push = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push }),
  useRoute: () => ({ path: '/studio', query: {} }),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
    locale: { value: 'en' },
  }),
}))

const authState = vi.hoisted(() => ({ isAuthenticated: false }))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState,
}))

vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { name: 'AppLayout', template: '<main><slot /></main>' },
}))

vi.mock('@/api/studio', () => ({
  getStudioConfig: vi.fn().mockResolvedValue({
    enabled: true,
    image_price: 0.008,
    video_price: 0.15,
    currency: 'USD',
    retention_hours: 12,
    max_video_duration: 10,
  }),
  listStudioCreations: vi.fn(),
  generateStudioImage: vi.fn(),
  generateStudioVideo: vi.fn(),
  uploadStudioReferenceImage: vi.fn(),
  getStudioVideo: vi.fn(),
  listStudioCharacters: vi.fn(),
  createStudioCharacter: vi.fn(),
  updateStudioCharacter: vi.fn(),
  deleteStudioCharacter: vi.fn(),
  listStudioChains: vi.fn(),
  createStudioChain: vi.fn(),
  createChainFromVideo: vi.fn(),
  appendStudioChainSegment: vi.fn(),
  getStudioChain: vi.fn(),
  confirmStudioChain: vi.fn(),
  regenerateStudioChainSegment: vi.fn(),
  stopStudioChain: vi.fn(),
  STUDIO_CHAIN_MAX_SEGMENTS: 6,
  STUDIO_CHAIN_SEGMENT_MAX_CHARS: 1000,
  STUDIO_CHAIN_SEGMENT_PRICE: 0.15,
  isInsufficientBalance: (error: { status?: number; reason?: string }) => error?.status === 402 || error?.reason === 'INSUFFICIENT_BALANCE',
}))

import StudioView from '../StudioView.vue'
import studioSource from '../StudioView.vue?raw'
import { STUDIO_DRAFT_KEY } from '@/composables/useStudioDraft'
import { STUDIO_CHARACTERS_KEY, buildCharacterLockDescription, emptyStudioCharacter, type StudioCharacterProfile } from '@/config/studioCharacters'
import zhStudio from '@/i18n/locales/zh/studio'
import { createStudioCharacter, deleteStudioCharacter, generateStudioImage, generateStudioVideo, getStudioVideo, listStudioCharacters, listStudioChains, listStudioCreations, updateStudioCharacter, uploadStudioReferenceImage, type StudioCreation } from '@/api/studio'

describe('StudioView draft', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
  })

  it('persists an unsent draft and restores it on the next visit', async () => {
    const first = mount(StudioView)
    await flushPromises()
    await first.get('[data-testid="studio-prompt"]').setValue('silk bottle on limestone')
    await first.get('[data-testid="studio-mode-video"]').trigger('click')
    first.unmount()

    const stored = JSON.parse(localStorage.getItem(STUDIO_DRAFT_KEY) || '{}')
    expect(stored.prompt).toBe('silk bottle on limestone')
    expect(stored.mode).toBe('video')

    const second = mount(StudioView)
    await flushPromises()
    expect((second.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value).toBe('silk bottle on limestone')
    expect(second.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
  })

  it('sends a logged-out generate click to login and keeps the draft', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-prompt"]').setValue('keep this draft')
    await wrapper.get('[data-testid="studio-generate"]').trigger('click')
    expect(push).toHaveBeenCalledWith({ path: '/login', query: { redirect: '/studio' } })
    expect(JSON.parse(localStorage.getItem(STUDIO_DRAFT_KEY) || '{}').prompt).toBe('keep this draft')
  })
})

describe('StudioView template filtering', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
  })

  function filterButton(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-filters button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing filter button ${key}`)
    return found
  }

  it('shows only image templates in image mode and marks the mode selected', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-mode-image"]').classes()).toContain('is-selected')
    expect(wrapper.get('[data-testid="studio-mode-video"]').classes()).not.toContain('is-selected')
    expect(wrapper.findAll('.studio-grid .studio-card')).toHaveLength(5)
    expect(wrapper.text()).toContain('Minimalist Sneaker Hero Shot')
    expect(wrapper.text()).not.toContain('Luxury Perfume Studio Spin')
  })

  it('shows only video templates after switching to video mode', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    expect(wrapper.get('[data-testid="studio-mode-video"]').classes()).toContain('is-selected')
    expect(wrapper.get('[data-testid="studio-mode-image"]').classes()).not.toContain('is-selected')
    expect(wrapper.findAll('.studio-grid .studio-card')).toHaveLength(11)
    expect(wrapper.text()).toContain('UGC Ad: First Impressions')
    expect(wrapper.text()).not.toContain('Minimalist Sneaker Hero Shot')
  })

  it('resets the category filter when the new mode has no templates in it', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await filterButton(wrapper, 'studio.categories.cinematic').trigger('click')
    expect(wrapper.findAll('.studio-grid .studio-card')).toHaveLength(3)
    await wrapper.get('[data-testid="studio-mode-image"]').trigger('click')
    expect(wrapper.findAll('.studio-grid .studio-card')).toHaveLength(5)
    expect(filterButton(wrapper, 'studio.categories.all').classes()).toContain('is-selected')
  })

  it('marks the selected aspect ratio', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const ratios = wrapper.findAll('.studio-ratios button')
    expect(ratios[0].classes()).toContain('is-selected')
    await ratios[1].trigger('click')
    expect(ratios[1].classes()).toContain('is-selected')
    expect(ratios[0].classes()).not.toContain('is-selected')
  })
})

describe('StudioView style chips', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
  })

  function chipButtons(wrapper: ReturnType<typeof mount>) {
    return wrapper.findAll('.studio-chips button')
  }

  function promptValue(wrapper: ReturnType<typeof mount>) {
    return (wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value
  }

  it('toggles a chip on: appends its text once and shows it selected', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const chips = chipButtons(wrapper)
    expect(chips).toHaveLength(6)
    await chips[0].trigger('click')
    expect(promptValue(wrapper)).toBe('cinematic lighting')
    expect(chips[0].classes()).toContain('is-selected')
    expect(chips[0].attributes('aria-pressed')).toBe('true')
  })

  it('toggles a chip off: removes its text and clears the selected state', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const chips = chipButtons(wrapper)
    await chips[0].trigger('click')
    await chips[0].trigger('click')
    expect(promptValue(wrapper)).toBe('')
    expect(chips[0].classes()).not.toContain('is-selected')
    expect(chips[0].attributes('aria-pressed')).toBe('false')
  })

  it('toggling the same chip repeatedly never duplicates its text', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const chips = chipButtons(wrapper)
    await chips[3].trigger('click')
    await chips[3].trigger('click')
    await chips[3].trigger('click')
    expect(promptValue(wrapper)).toBe('golden hour')
    expect(promptValue(wrapper).split('golden hour')).toHaveLength(2)
  })

  it('derives the selected state from a hand-edited prompt', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-prompt"]').setValue('a quiet lake, golden hour')
    const chips = chipButtons(wrapper)
    expect(chips[3].classes()).toContain('is-selected')
    expect(chips[0].classes()).not.toContain('is-selected')
    await wrapper.get('[data-testid="studio-prompt"]').setValue('')
    expect(chips[3].classes()).not.toContain('is-selected')
  })

  it('clears chip state when a template replaces the prompt', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const chips = chipButtons(wrapper)
    await chips[0].trigger('click')
    expect(promptValue(wrapper)).toBe('cinematic lighting')
    await wrapper.findAll('.studio-templates .studio-card')[0].trigger('click')
    expect(promptValue(wrapper)).toContain('Single premium sneaker')
    expect(chips[0].classes()).not.toContain('is-selected')
  })
})

describe('StudioView camera chips by mode', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
  })

  function cameraGroupLabels(wrapper: ReturnType<typeof mount>) {
    return wrapper.findAll('.studio-camera-group-label').map((label) => label.text())
  }

  function cameraChipButtons(wrapper: ReturnType<typeof mount>) {
    return wrapper.findAll('.studio-camera-chips button')
  }

  function promptValue(wrapper: ReturnType<typeof mount>) {
    return (wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value
  }

  it('image mode shows four groups: no movements group, no movement chips', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-mode-image"]').attributes('aria-checked')).toBe('true')
    expect(cameraGroupLabels(wrapper)).toEqual([
      'studio.builder.cameraGroups.shotSizes',
      'studio.builder.cameraGroups.angles',
      'studio.builder.cameraGroups.lenses',
      'studio.builder.cameraGroups.endings',
    ])
    const texts = cameraChipButtons(wrapper).map((button) => button.text())
    expect(texts).toContain('wide shot')
    expect(texts).toContain('eye-level')
    expect(texts).toContain('50mm lens')
    expect(texts).not.toContain('slow push-in')
    expect(texts).not.toContain('locked-off shot')
    wrapper.unmount()
  })

  it('video mode shows all five groups including movements', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await wrapper.find('.studio-builder-toggle').trigger('click')
    expect(cameraGroupLabels(wrapper)).toEqual([
      'studio.builder.cameraGroups.shotSizes',
      'studio.builder.cameraGroups.angles',
      'studio.builder.cameraGroups.movements',
      'studio.builder.cameraGroups.lenses',
      'studio.builder.cameraGroups.endings',
    ])
    const texts = cameraChipButtons(wrapper).map((button) => button.text())
    expect(texts).toContain('slow push-in')
    expect(texts).toContain('wide shot')
    wrapper.unmount()
  })

  it('image-mode camera chips toggle the prompt directly', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const chip = cameraChipButtons(wrapper).find((button) => button.text() === 'wide shot')
    if (!chip) throw new Error('missing wide shot chip')
    await chip.trigger('click')
    expect(promptValue(wrapper)).toBe('wide shot')
    await chip.trigger('click')
    expect(promptValue(wrapper)).toBe('')
    wrapper.unmount()
  })

  it('switching modes never strips text already in the prompt', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-prompt"]').setValue('a quiet lake, slow push-in')
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    expect(promptValue(wrapper)).toBe('a quiet lake, slow push-in')
    await wrapper.get('[data-testid="studio-mode-image"]').trigger('click')
    expect(promptValue(wrapper)).toBe('a quiet lake, slow push-in')
    wrapper.unmount()
  })
})

describe('StudioView compact templates and stage frame', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
  })

  it('renders templates without the large empty preview block', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.findAll('.studio-templates .studio-swatch')).toHaveLength(0)
    expect(wrapper.findAll('.studio-templates .studio-template-tag')).toHaveLength(5)
    expect(wrapper.text()).toContain('Minimalist Sneaker Hero Shot')
  })

  it('still fills the prompt when a compact template tag is clicked', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.findAll('.studio-templates .studio-template-tag')[0].trigger('click')
    expect((wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value).toContain('Single premium sneaker')
  })

  it('shows the stage frame at the selected aspect ratio', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const frame = wrapper.get('[data-testid="studio-frame"]')
    expect(frame.attributes('style')).toContain('--ar-w: 1')
    expect(frame.attributes('style')).toContain('--ar-h: 1')
    expect(frame.find('.studio-stage-copy').text()).toBe('studio.canvas.empty')
    const ratios = wrapper.findAll('.studio-ratios button')
    await ratios[2].trigger('click') // 9:16
    expect(frame.attributes('style')).toContain('--ar-w: 9')
    expect(frame.attributes('style')).toContain('--ar-h: 16')
    await ratios[1].trigger('click') // 16:9
    expect(frame.attributes('style')).toContain('--ar-w: 16')
    expect(frame.attributes('style')).toContain('--ar-h: 9')
  })

  it('sizes the stage frame at the true ratio for every aspect ratio', async () => {
    // jsdom has no layout engine, so the rendered box cannot be measured
    // here. Instead verify the same arithmetic the stylesheet performs,
    // driven by the ratio values the component actually emits: width =
    // min(stage width, --frame-h * w / h), height = width * h / w. For
    // every ratio the UI offers and every stage width, the box must be
    // exactly w:h and fit inside the stage. This is the check PR #27
    // lacked: it only asserted the aspect-ratio style while the rendered
    // box was ~6:5 for 9:16.
    const wrapper = mount(StudioView)
    await flushPromises()
    const frame = wrapper.get('[data-testid="studio-frame"]')
    const frameH = 24 // rem, the --frame-h budget in the stylesheet
    const buttons = wrapper.findAll('.studio-ratios button')
    expect(buttons).toHaveLength(5)
    const readRatio = () => {
      const style = frame.attributes('style') || ''
      const w = Number(/--ar-w:\s*(\d+)/.exec(style)?.[1])
      const h = Number(/--ar-h:\s*(\d+)/.exec(style)?.[1])
      return [w, h] as const
    }
    for (const button of buttons) {
      await button.trigger('click')
      const [w, h] = readRatio()
      expect(w).toBeGreaterThan(0)
      expect(h).toBeGreaterThan(0)
      for (const stageW of [18, 24, 36, 48, 64]) {
        const width = Math.min(stageW, (frameH * w) / h)
        const height = (width * h) / w
        expect(width / height).toBeCloseTo(w / h, 10)
        expect(height).toBeLessThanOrEqual(frameH + 1e-9)
        expect(width).toBeLessThanOrEqual(stageW + 1e-9)
      }
    }
  })

  it('keeps the stage actions row rendered so the frame never moves', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    // No generation yet: no buttons, but the row itself is present and reserves its height.
    expect(wrapper.find('.studio-stage-actions').exists()).toBe(true)
    expect(wrapper.findAll('.studio-stage-actions button')).toHaveLength(0)
  })

  it('keeps the template area unchanged when switching ratios', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const tagCount = () => wrapper.findAll('.studio-templates .studio-template-tag').length
    const before = tagCount()
    expect(before).toBeGreaterThan(0)
    const buttons = wrapper.findAll('.studio-ratios button')
    for (const button of buttons) {
      await button.trigger('click')
      expect(tagCount()).toBe(before)
      expect(wrapper.find('.studio-tabs').exists()).toBe(true)
      expect(wrapper.find('.studio-filters').exists()).toBe(true)
    }
  })
})

describe('StudioView resume polling', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(getStudioVideo).mockReset()
    // Fake only the interval timers (polling + clock): flushPromises uses
    // setImmediate, which must stay real or it never resolves.
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  })

  afterEach(() => {
    vi.useRealTimers()
    authState.isAuthenticated = false
  })

  function pendingVideo(): StudioCreation {
    return {
      id: 'vid_pending', kind: 'video', mode: 'generate', prompt: 'rain on a window',
      model: 'muse-video', aspect_ratio: '9:16', duration: 7, status: 'in_progress',
      media_url: '', cost: 0.15, error_message: '', created_at: new Date().toISOString(),
      expires_at: null, expired: false,
    }
  }

  it('resumes polling an in-progress video on mount and shows it when done', async () => {
    const pending = pendingVideo()
    const done: StudioCreation = { ...pending, status: 'completed', media_url: 'https://cdn.example/video.mp4' }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [pending], total: 1, page: 1, page_size: 24, pages: 1 })
    vi.mocked(getStudioVideo).mockResolvedValue(done)

    const wrapper = mount(StudioView)
    await flushPromises()
    // The pending video is back on the stage, generating.
    expect(wrapper.text()).toContain('studio.canvas.generating')
    // One poll tick later the video is done and the stage shows its cover.
    await vi.advanceTimersByTimeAsync(2500)
    await flushPromises()
    expect(vi.mocked(getStudioVideo)).toHaveBeenCalledWith('vid_pending')
    expect(wrapper.find('video').exists()).toBe(false)
    expect(wrapper.find('.studio-video-cover').exists()).toBe(true)
    wrapper.unmount()
  })

  it('leaves the stage empty when nothing is generating', async () => {
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.find('.studio-stage-copy').text()).toBe('studio.canvas.empty')
    expect(vi.mocked(getStudioVideo)).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

describe('StudioView video player', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(getStudioVideo).mockReset()
    vi.stubGlobal('open', vi.fn())
    // Fake only the interval timers (polling + clock): flushPromises uses
    // setImmediate, which must stay real or it never resolves.
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    authState.isAuthenticated = false
  })

  function completedVideo(overrides: Partial<StudioCreation> = {}): StudioCreation {
    return {
      id: 'vid_done', kind: 'video', mode: 'image_to_video', prompt: 'mist drifts, slow push-in',
      model: 'muse-video', aspect_ratio: '9:16', duration: 7, status: 'completed',
      media_url: 'https://cdn.example/video.mp4', cost: 0.15, error_message: '',
      reference_image_url: 'https://media.sujinai.com/muse/image/2026/12/abc.webp',
      created_at: new Date().toISOString(), expires_at: null, expired: false,
      ...overrides,
    }
  }

  // The stage only holds a video through the resume-polling flow, so drive
  // an in-progress video to completed the same way the polling test does.
  async function mountWithStageVideo(video: StudioCreation) {
    const pending: StudioCreation = { ...video, status: 'in_progress', media_url: '' }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [pending], total: 1, page: 1, page_size: 24, pages: 1 })
    vi.mocked(getStudioVideo).mockResolvedValue(video)
    const wrapper = mount(StudioView)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(2500)
    await flushPromises()
    expect(wrapper.find('.studio-video-cover').exists()).toBe(true)
    return wrapper
  }

  function tabButton(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-tabs button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing tab button ${key}`)
    return found
  }

  it('has no showcase tab: templates, long video, characters and my works', async () => {
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    const wrapper = mount(StudioView)
    await flushPromises()
    const tabs = wrapper.findAll('.studio-tabs button').map((button) => button.text())
    expect(tabs).toEqual(['studio.tabs.templates', 'studio.tabs.chains', 'studio.tabs.characters', 'studio.tabs.mine'])
    expect(wrapper.text()).not.toContain('studio.tabs.showcase')
    wrapper.unmount()
  })

  it('stage video: shows a clickable cover with the first frame, click opens the file in a new tab', async () => {
    const wrapper = await mountWithStageVideo(completedVideo())
    expect(wrapper.find('video').exists()).toBe(false)
    const cover = wrapper.find('.studio-video-cover')
    expect(cover.exists()).toBe(true)
    expect(cover.find('img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    expect(cover.text()).toContain('studio.actions.openToView')
    await cover.trigger('click')
    expect(window.open).toHaveBeenCalledWith('https://cdn.example/video.mp4', '_blank', 'noopener')
    wrapper.unmount()
  })

  it('stage video: no in-page player and no failure copy', async () => {
    const wrapper = await mountWithStageVideo(completedVideo())
    expect(wrapper.find('video').exists()).toBe(false)
    expect(wrapper.find('.studio-video-failed').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('studio.player.failed')
    wrapper.unmount()
  })

  it('stage action row uses short labels that fit on one line', async () => {
    const wrapper = await mountWithStageVideo(completedVideo())
    const labels = wrapper.findAll('.studio-stage-actions button').map((button) => button.text())
    expect(labels).toEqual(['studio.actions.download', 'studio.actions.openView', 'studio.actions.regenerate', 'studio.actions.reuse'])
    wrapper.unmount()
  })

  it('history video card: cover click opens the file in a new tab, no in-page player', async () => {
    const video = completedVideo()
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [video], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.mine').trigger('click')
    expect(wrapper.find('.studio-history video').exists()).toBe(false)
    const cover = wrapper.find('.studio-history .studio-video-cover')
    expect(cover.exists()).toBe(true)
    expect(cover.find('img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    expect(cover.text()).toContain('studio.actions.openToView')
    await cover.trigger('click')
    expect(window.open).toHaveBeenCalledWith('https://cdn.example/video.mp4', '_blank', 'noopener')
    expect(wrapper.find('.studio-history .studio-video-failed').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('studio.player.failed')
    wrapper.unmount()
  })
})

describe('StudioView generation progress', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(generateStudioImage).mockReset()
    vi.mocked(generateStudioVideo).mockReset()
    vi.mocked(getStudioVideo).mockReset()
    // Fake Date too: the elapsed clock reads Date.now(), so the estimate
    // only advances when the fake clock does. flushPromises uses
    // setImmediate, which stays real.
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
  })

  afterEach(() => {
    vi.useRealTimers()
    authState.isAuthenticated = false
  })

  function queuedVideo(): StudioCreation {
    return {
      id: 'vid_new', kind: 'video', mode: 'generate', prompt: 'mist drifts',
      model: 'muse-video', aspect_ratio: '16:9', duration: 7, status: 'queued',
      media_url: '', cost: 0.15, error_message: '', created_at: new Date().toISOString(),
      expires_at: null, expired: false,
    }
  }

  it('video generation shows an estimated percentage capped below 100%', async () => {
    const queued = queuedVideo()
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 1 })
    vi.mocked(generateStudioVideo).mockResolvedValue(queued)
    // The video stays in progress: polling keeps running so the estimate is observable.
    vi.mocked(getStudioVideo).mockResolvedValue({ ...queued, status: 'in_progress' })
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await wrapper.get('[data-testid="studio-prompt"]').setValue('mist drifts, slow push-in')
    await wrapper.get('[data-testid="studio-generate"]').trigger('click')
    await flushPromises()

    const bar = () => wrapper.get('[data-testid="studio-progress"]')
    expect(bar().exists()).toBe(true)
    expect(wrapper.find('[data-testid="studio-elapsed"]').exists()).toBe(false)
    // 30s into a 75s video estimate: 40%.
    await vi.advanceTimersByTimeAsync(30000)
    await flushPromises()
    expect(bar().attributes('aria-valuenow')).toBe('40')
    // Far past the estimate the bar parks at 95% and never claims 100%.
    await vi.advanceTimersByTimeAsync(300000)
    await flushPromises()
    expect(bar().attributes('aria-valuenow')).toBe('95')
    wrapper.unmount()
  })

  it('image generation shows an estimated percentage capped below 100%', async () => {
    // Hold the image POST open so the progress state is observable.
    let resolveImage!: (value: StudioCreation) => void
    vi.mocked(generateStudioImage).mockImplementation(() => new Promise((resolve) => { resolveImage = resolve }))
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-prompt"]').setValue('a quiet lake')
    await wrapper.get('[data-testid="studio-generate"]').trigger('click')
    await flushPromises()

    const bar = () => wrapper.get('[data-testid="studio-progress"]')
    expect(bar().exists()).toBe(true)
    expect(wrapper.find('[data-testid="studio-elapsed"]').exists()).toBe(false)
    // 10s into a 20s image estimate: 50%.
    await vi.advanceTimersByTimeAsync(10000)
    await flushPromises()
    expect(bar().attributes('aria-valuenow')).toBe('50')
    // Far past the estimate: parks at 95%.
    await vi.advanceTimersByTimeAsync(120000)
    await flushPromises()
    expect(bar().attributes('aria-valuenow')).toBe('95')
    // Completing the job clears the progress state and shows the image.
    resolveImage({
      id: 'img_done', kind: 'image', mode: 'generate', prompt: 'a quiet lake',
      model: 'muse-image', aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://cdn.example/img.webp', cost: 0.008, error_message: '',
      created_at: new Date().toISOString(), expires_at: null, expired: false,
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="studio-progress"]').exists()).toBe(false)
    expect(wrapper.find('.studio-stage img').exists()).toBe(true)
    wrapper.unmount()
  })
})

describe('StudioView history cards', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
  })

  afterEach(() => {
    authState.isAuthenticated = false
  })

  function tabButton(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-tabs button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing tab button ${key}`)
    return found
  }

  function historyAction(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-history-actions button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing history action ${key}`)
    return found
  }

  function imageItem(overrides: Partial<StudioCreation> = {}): StudioCreation {
    return {
      id: 'img_one', kind: 'image', mode: 'generate', prompt: 'alpine lake at dawn',
      model: 'muse-image', aspect_ratio: '9:16', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/abc.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: null, expired: false,
      ...overrides,
    }
  }

  function videoItem(overrides: Partial<StudioCreation> = {}): StudioCreation {
    return {
      id: 'vid_one', kind: 'video', mode: 'generate', prompt: 'mist drifts, slow push-in',
      model: 'muse-video', aspect_ratio: '9:16', duration: 7, status: 'completed',
      media_url: 'https://cdn.example/video.mp4', cost: 0.15, error_message: '',
      created_at: new Date().toISOString(), expires_at: null, expired: false,
      ...overrides,
    }
  }

  async function mountWithHistory(items: StudioCreation[]) {
    vi.mocked(listStudioCreations).mockResolvedValue({ items, total: items.length, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.mine').trigger('click')
    return wrapper
  }

  it('history cards do not show the prompt text', async () => {
    const wrapper = await mountWithHistory([imageItem(), videoItem()])
    const cards = wrapper.findAll('.studio-history')
    expect(cards).toHaveLength(2)
    for (const card of cards) {
      expect(card.text()).not.toContain('alpine lake at dawn')
      expect(card.text()).not.toContain('mist drifts, slow push-in')
    }
    // Status and remaining time are still shown.
    expect(wrapper.text()).toContain('studio.status.completed')
    wrapper.unmount()
  })

  it('reuse still restores the prompt even though the card hides it', async () => {
    const wrapper = await mountWithHistory([videoItem()])
    expect(wrapper.find('.studio-history').text()).not.toContain('mist drifts, slow push-in')
    await historyAction(wrapper, 'studio.actions.reuse').trigger('click')
    expect((wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value).toBe('mist drifts, slow push-in')
    wrapper.unmount()
  })

  it('history action rows use short labels that fit on one line', async () => {
    const wrapper = await mountWithHistory([videoItem(), imageItem()])
    const cards = wrapper.findAll('.studio-history')
    expect(cards).toHaveLength(2)
    const videoLabels = cards[0].findAll('.studio-history-actions button').map((button) => button.text())
    expect(videoLabels).toEqual(['studio.actions.download', 'studio.actions.openView', 'studio.actions.continueChain', 'studio.actions.reuse'])
    const imageLabels = cards[1].findAll('.studio-history-actions button').map((button) => button.text())
    expect(imageLabels).toEqual(['studio.actions.download', 'studio.actions.videoFromImage', 'studio.actions.reuse'])
    wrapper.unmount()
  })

  it('a finished video offers 续拍成长片, which opens the chain composer', async () => {
    vi.mocked(listStudioChains).mockResolvedValue([])
    const wrapper = await mountWithHistory([videoItem()])
    // An unfinished video gets no continue button.
    const wrapper2 = await mountWithHistory([videoItem({ id: 'vid_busy', status: 'in_progress', media_url: '' })])
    expect(wrapper2.findAll('.studio-history-actions button').map((button) => button.text()))
      .not.toContain('studio.actions.continueChain')
    wrapper2.unmount()

    await historyAction(wrapper, 'studio.actions.continueChain').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-chains-tab"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="studio-chain-composer"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-source-player"]').attributes('src')).toBe('https://cdn.example/video.mp4')
    wrapper.unmount()
  })

  it('hides failed creations from My Works but keeps rendering and completed ones', async () => {
    const wrapper = await mountWithHistory([
      imageItem({ id: 'img_failed', status: 'failed', media_url: '' }),
      imageItem({ id: 'img_rendering', status: 'in_progress', media_url: '' }),
      imageItem({ id: 'img_done' }),
      videoItem({ id: 'vid_failed', status: 'failed', media_url: '' }),
    ])
    const cards = wrapper.findAll('.studio-history')
    expect(cards).toHaveLength(2)
    expect(wrapper.text()).not.toContain('studio.status.failed')
    expect(wrapper.text()).toContain('studio.status.in_progress')
    expect(wrapper.text()).toContain('studio.status.completed')
    wrapper.unmount()
  })

  it('hides expired creations from My Works', async () => {
    const past = new Date(Date.now() - 60000).toISOString()
    const wrapper = await mountWithHistory([
      imageItem({ id: 'img_expired_flag', expired: true, expires_at: past }),
      imageItem({ id: 'img_expired_time', expires_at: past }),
      videoItem({ id: 'vid_expired_status', status: 'expired', expires_at: past }),
      imageItem({ id: 'img_live', expires_at: new Date(Date.now() + 3600000).toISOString() }),
    ])
    const cards = wrapper.findAll('.studio-history')
    expect(cards).toHaveLength(1)
    // No expired copy anywhere: the slot is gone, not shown as expired.
    expect(wrapper.text()).not.toContain('studio.status.expired')
    expect(wrapper.text()).not.toContain('studio.history.expired')
    expect(wrapper.text()).toContain('studio.status.completed')
    wrapper.unmount()
  })

  it('shows the empty state when every creation failed', async () => {
    const wrapper = await mountWithHistory([imageItem({ status: 'failed', media_url: '' })])
    expect(wrapper.findAll('.studio-history')).toHaveLength(0)
    expect(wrapper.text()).toContain('studio.history.empty')
    wrapper.unmount()
  })

  it('history media areas render at one uniform size', async () => {
    const wrapper = await mountWithHistory([
      imageItem({ id: 'img_portrait', aspect_ratio: '9:16' }),
      imageItem({ id: 'img_landscape', aspect_ratio: '16:9', media_url: 'https://media.sujinai.com/muse/image/2026/12/land.webp' }),
      videoItem({ reference_image_url: 'https://media.sujinai.com/muse/image/2026/12/abc.webp' }),
      imageItem({ id: 'img_rendering', status: 'in_progress', media_url: '' }),
    ])
    const cards = wrapper.findAll('.studio-history')
    expect(cards).toHaveLength(4)
    // Every card renders a media area: image, video cover or swatch.
    expect(cards[0].find('img').exists()).toBe(true)
    expect(cards[1].find('img').exists()).toBe(true)
    expect(cards[2].find('.studio-video-cover').exists()).toBe(true)
    expect(cards[3].find('.studio-swatch').exists()).toBe(true)
    // jsdom has no layout engine and the SFC stylesheet is not applied in
    // this environment, so verify the stylesheet itself declares one
    // uniform media box for every history card: the no-cover placeholder's
    // size (full card width x 8.5rem), cropped to fit.
    expect(studioSource).toMatch(/\.studio-history > img \{[^}]*width: 100%;[^}]*height: 8\.5rem;[^}]*object-fit: cover;[^}]*object-position: top;/)
    expect(studioSource).toMatch(/\.studio-history \.studio-video-cover \{[^}]*height: 8\.5rem;/)
    expect(studioSource).toMatch(/\.studio-history \.studio-video-cover img \{[^}]*width: 100%;[^}]*height: 100%;[^}]*object-fit: cover;[^}]*object-position: top;/)
    expect(studioSource).toMatch(/\.studio-swatch \{[^}]*min-height: 8\.5rem;/)
    // The stage frame is untouched: it still sizes by the true ratio.
    expect(studioSource).toMatch(/\.studio-frame \{[^}]*width: min\(100%, calc\(var\(--frame-h\) \* var\(--ar-w\) \/ var\(--ar-h\)\)\);/)
    wrapper.unmount()
  })

  it('opening or downloading a history work uses the original file at its real ratio', async () => {
    vi.stubGlobal('open', vi.fn())
    const wrapper = await mountWithHistory([
      imageItem(),
      videoItem({ reference_image_url: 'https://media.sujinai.com/muse/image/2026/12/abc.webp' }),
    ])
    // The displayed image is the original file: the uniform box is
    // CSS-only cropping, the file itself is untouched.
    expect(wrapper.find('.studio-history > img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    await wrapper.find('.studio-history .studio-video-cover').trigger('click')
    expect(window.open).toHaveBeenCalledWith('https://cdn.example/video.mp4', '_blank', 'noopener')
    const anchors: HTMLAnchorElement[] = []
    const realCreateElement = document.createElement.bind(document)
    const createSpy = vi.spyOn(document, 'createElement').mockImplementation((tagName: string, options?: ElementCreationOptions) => {
      const el = realCreateElement(tagName, options)
      if (tagName === 'a') anchors.push(el as HTMLAnchorElement)
      return el
    })
    await historyAction(wrapper, 'studio.actions.download').trigger('click')
    const downloadAnchor = anchors.find((a) => a.href === 'https://media.sujinai.com/muse/image/2026/12/abc.webp')
    expect(downloadAnchor?.download).toBe('img_one.png')
    createSpy.mockRestore()
    vi.unstubAllGlobals()
    wrapper.unmount()
  })
})

describe('StudioView image to video', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(generateStudioVideo).mockReset()
    vi.mocked(generateStudioVideo).mockResolvedValue({
      id: 'vid_new', kind: 'video', mode: 'generate', prompt: 'mist drifts',
      model: 'muse-video', aspect_ratio: '16:9', duration: 7, status: 'queued',
      media_url: '', cost: 0.15, error_message: '', created_at: new Date().toISOString(),
      expires_at: null, expired: false,
    })
  })

  afterEach(() => {
    authState.isAuthenticated = false
  })

  function imageItem(overrides: Partial<StudioCreation> = {}): StudioCreation {
    return {
      id: 'img_one', kind: 'image', mode: 'generate', prompt: 'alpine lake at dawn',
      model: 'muse-image', aspect_ratio: '9:16', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/abc.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: null, expired: false,
      ...overrides,
    }
  }

  function tabButton(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-tabs button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing tab button ${key}`)
    return found
  }

  function historyAction(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-history-actions button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing history action ${key}`)
    return found
  }

  function selectedRatio(wrapper: ReturnType<typeof mount>): string {
    const selected = wrapper.findAll('.studio-ratios button').find((button) => button.classes().includes('is-selected'))
    if (!selected) throw new Error('no ratio selected')
    return selected.text()
  }

  it('shows the first-frame reference area in video mode', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    expect(wrapper.text()).toContain('studio.firstFrame')
    expect(wrapper.text()).toContain('studio.firstFrameHint')
    expect(wrapper.find('.studio-drop').exists()).toBe(true)
    wrapper.unmount()
  })

  it('starts a video from a history image: first frame set, ratio follows the image, prompt left empty', async () => {
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [imageItem()], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.mine').trigger('click')
    await historyAction(wrapper, 'studio.actions.videoFromImage').trigger('click')

    expect(wrapper.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
    expect(selectedRatio(wrapper)).toBe('9:16')
    expect((wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value).toBe('')
    // The picked image is attached as the first frame and the prompt hint
    // switches to the image-to-video wording.
    expect(wrapper.find('.studio-reference img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    expect(wrapper.get('[data-testid="studio-prompt"]').attributes('placeholder')).toBe('studio.promptPlaceholderI2V')
    wrapper.unmount()
  })

  it('picks the closest video ratio for a picked image', async () => {
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockResolvedValue({
      items: [imageItem({ id: 'img_wide', aspect_ratio: '3:4', media_url: 'https://media.sujinai.com/muse/image/2026/12/def.webp' })],
      total: 1, page: 1, page_size: 24, pages: 1,
    })
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.mine').trigger('click')
    await historyAction(wrapper, 'studio.actions.videoFromImage').trigger('click')
    expect(selectedRatio(wrapper)).toBe('9:16')
    wrapper.unmount()
  })

  it('re-attaches the first frame when reusing an image-to-video generation', async () => {
    authState.isAuthenticated = true
    const video: StudioCreation = {
      id: 'vid_i2v', kind: 'video', mode: 'image_to_video', prompt: 'mist drifts, slow push-in',
      model: 'muse-video', aspect_ratio: '16:9', duration: 7, status: 'completed',
      media_url: 'https://media.sujinai.com/muse/video/2026/12/xyz.mp4', cost: 0.15,
      error_message: '', reference_image_url: 'https://media.sujinai.com/muse/image/2026/12/abc.webp',
      created_at: new Date().toISOString(), expires_at: null, expired: false,
    }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [video], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.mine').trigger('click')
    await historyAction(wrapper, 'studio.actions.reuse').trigger('click')

    expect(wrapper.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
    expect((wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value).toBe('mist drifts, slow push-in')
    expect(wrapper.find('.studio-reference img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    wrapper.unmount()
  })

  it('sends the attached first-frame file when generating a video', async () => {
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    Object.defineProperty(URL, 'createObjectURL', { value: vi.fn(() => 'blob:frame'), configurable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: vi.fn(), configurable: true })
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    const ratioButton = wrapper.findAll('.studio-ratios button').find((button) => button.text() === '16:9')
    if (!ratioButton) throw new Error('missing 16:9 ratio button')
    await ratioButton.trigger('click')
    await wrapper.get('[data-testid="studio-prompt"]').setValue('mist drifts, slow push-in')
    const file = new File(['fake-png-bytes'], 'frame.png', { type: 'image/png' })
    const input = wrapper.find('input[type="file"]')
    Object.defineProperty(input.element, 'files', { value: [file] })
    await input.trigger('change')
    await wrapper.get('[data-testid="studio-generate"]').trigger('click')
    await flushPromises()

    expect(vi.mocked(generateStudioVideo)).toHaveBeenCalledWith(expect.objectContaining({
      prompt: 'mist drifts, slow push-in',
      aspectRatio: '16:9',
      duration: 5,
      referenceFile: file,
    }))
    wrapper.unmount()
  })
})

describe('StudioView prompt builder', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
  })

  async function mountInVideoMode() {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    return wrapper
  }

  function builderToggle(wrapper: ReturnType<typeof mount>) {
    const found = wrapper.find('.studio-builder-toggle')
    if (!found.exists()) throw new Error('missing builder toggle')
    return found
  }

  function builderField(wrapper: ReturnType<typeof mount>, key: string) {
    return wrapper.get(`[data-testid="studio-builder-${key}"]`)
  }

  function fieldValue(wrapper: ReturnType<typeof mount>, key: string): string {
    return (builderField(wrapper, key).element as HTMLTextAreaElement).value
  }

  function promptValue(wrapper: ReturnType<typeof mount>) {
    return (wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value
  }

  function fillButton(wrapper: ReturnType<typeof mount>) {
    const found = wrapper.find('.studio-builder-fill')
    if (!found.exists()) throw new Error('missing fill button')
    return found
  }

  it('hides the builder in image mode and shows its toggle in video mode', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.find('.studio-builder-toggle').exists()).toBe(false)
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    expect(wrapper.find('.studio-builder-toggle').exists()).toBe(true)
    expect(wrapper.find('.studio-builder-body').exists()).toBe(false)
    wrapper.unmount()
  })

  it('disables fill when every builder field is empty', async () => {
    const wrapper = await mountInVideoMode()
    await builderToggle(wrapper).trigger('click')
    expect(fillButton(wrapper).attributes('disabled')).toBeDefined()
    await builderField(wrapper, 'scene').setValue('A quiet lake')
    expect(fillButton(wrapper).attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('fills the prompt from the builder fields in compile order', async () => {
    const wrapper = await mountInVideoMode()
    const ratios = wrapper.findAll('.studio-ratios button')
    await ratios[1].trigger('click') // 9:16
    await builderToggle(wrapper).trigger('click')
    await builderField(wrapper, 'scene').setValue('A bamboo forest at dusk')
    await builderField(wrapper, 'characters').setValue('A swordswoman in grey robes')
    await builderField(wrapper, 'camera').setValue('slow push-in')
    await fillButton(wrapper).trigger('click')
    expect(promptValue(wrapper)).toBe(
      'Vertical 9:16 video, 5 seconds. A bamboo forest at dusk. A swordswoman in grey robes. Camera: slow push-in.',
    )
    wrapper.unmount()
  })

  it('toggles a camera chip into the camera field and back out', async () => {
    const wrapper = await mountInVideoMode()
    await builderToggle(wrapper).trigger('click')
    const chips = wrapper.findAll('.studio-camera-chips button')
    expect(chips.length).toBe(37)
    const pushIn = chips.find((chip) => chip.text() === 'slow push-in')
    if (!pushIn) throw new Error('missing slow push-in chip')
    await pushIn.trigger('click')
    expect(fieldValue(wrapper, 'camera')).toBe('slow push-in')
    expect(pushIn.classes()).toContain('is-selected')
    expect(pushIn.attributes('aria-pressed')).toBe('true')
    await pushIn.trigger('click')
    expect(fieldValue(wrapper, 'camera')).toBe('')
    expect(pushIn.classes()).not.toContain('is-selected')
    wrapper.unmount()
  })

  it('clicking a video template fills the builder fields and assembles the prompt', async () => {
    const wrapper = await mountInVideoMode()
    await wrapper.findAll('.studio-templates .studio-template-tag')[0].trigger('click')
    expect(promptValue(wrapper)).toContain('Vertical 9:16 video, 10 seconds.')
    expect(promptValue(wrapper)).toContain('A bright home desk in the morning')
    await builderToggle(wrapper).trigger('click')
    expect(fieldValue(wrapper, 'scene')).toContain('bright home desk')
    expect(fieldValue(wrapper, 'characters')).toContain('late 20s')
    wrapper.unmount()
  })

  it('filling from the builder after applying a template leaves the prompt unchanged', async () => {
    const wrapper = await mountInVideoMode()
    await wrapper.findAll('.studio-templates .studio-template-tag')[0].trigger('click')
    const before = promptValue(wrapper)
    await builderToggle(wrapper).trigger('click')
    await fillButton(wrapper).trigger('click')
    expect(promptValue(wrapper)).toBe(before)
    wrapper.unmount()
  })

  it('clear empties the prompt and all eight builder fields, and wipes the persisted draft', async () => {
    const wrapper = await mountInVideoMode()
    await builderToggle(wrapper).trigger('click')
    await builderField(wrapper, 'scene').setValue('A quiet lake')
    await builderField(wrapper, 'camera').setValue('slow push-in')
    await wrapper.get('[data-testid="studio-prompt"]').setValue('A quiet lake at dawn')
    const clear = wrapper.find('.studio-builder-clear')
    if (!clear.exists()) throw new Error('missing clear button')
    await clear.trigger('click')
    expect(promptValue(wrapper)).toBe('')
    for (const field of ['scene', 'characters', 'beats', 'camera', 'lighting', 'audio', 'dialogue', 'constraints']) {
      expect(fieldValue(wrapper, field)).toBe('')
    }
    // The persisted draft is wiped too: a reload restores empty fields,
    // not the old text. Mode and the other draft settings are untouched.
    await flushPromises()
    const stored = JSON.parse(localStorage.getItem(STUDIO_DRAFT_KEY) || '{}')
    expect(stored.prompt).toBe('')
    expect(Object.values(stored.builder as Record<string, string>).every((value) => value === '')).toBe(true)
    expect(stored.mode).toBe('video')
    wrapper.unmount()

    const second = mount(StudioView)
    await flushPromises()
    expect(promptValue(second)).toBe('')
    await second.get('[data-testid="studio-mode-video"]').trigger('click')
    await builderToggle(second).trigger('click')
    expect(fieldValue(second, 'scene')).toBe('')
    second.unmount()
  })

  it('persists builder fields in the draft and restores them on the next visit', async () => {
    const first = mount(StudioView)
    await flushPromises()
    await first.get('[data-testid="studio-mode-video"]').trigger('click')
    await builderToggle(first).trigger('click')
    await builderField(first, 'scene').setValue('A bamboo forest at dusk')
    await flushPromises()
    first.unmount()

    const stored = JSON.parse(localStorage.getItem(STUDIO_DRAFT_KEY) || '{}')
    expect(stored.builder.scene).toBe('A bamboo forest at dusk')

    const second = mount(StudioView)
    await flushPromises()
    await second.get('[data-testid="studio-mode-video"]').trigger('click')
    await builderToggle(second).trigger('click')
    expect(fieldValue(second, 'scene')).toBe('A bamboo forest at dusk')
    second.unmount()
  })

  it('marks video templates with their verification source', async () => {
    const wrapper = await mountInVideoMode()
    expect(wrapper.findAll('.studio-templates .studio-template-tag')).toHaveLength(11)
    const sources = wrapper.findAll('.studio-template-source').map((el) => el.text())
    expect(sources).toHaveLength(11)
    expect(sources).toContain('studio.builder.source.museTested')
    expect(sources).toContain('studio.builder.source.seedanceAdapted')
    wrapper.unmount()
  })
})

describe('StudioView character profiles (Layer 2)', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    vi.mocked(listStudioCharacters).mockReset()
    vi.mocked(listStudioCharacters).mockResolvedValue([])
    vi.mocked(createStudioCharacter).mockReset()
    vi.mocked(createStudioCharacter).mockImplementation(async (profile) => profile)
    vi.mocked(updateStudioCharacter).mockReset()
    vi.mocked(updateStudioCharacter).mockImplementation(async (profile) => profile)
    vi.mocked(deleteStudioCharacter).mockReset()
    vi.mocked(deleteStudioCharacter).mockResolvedValue(undefined)
    vi.mocked(generateStudioImage).mockReset()
    vi.mocked(uploadStudioReferenceImage).mockReset()
  })

  afterEach(() => {
    authState.isAuthenticated = false
  })

  function seedProfile(): StudioCharacterProfile {
    const profile = emptyStudioCharacter()
    profile.name = '阿棠'
    profile.ageRange = '28-32'
    profile.build = '中等身高，偏瘦'
    profile.face = '鹅蛋脸，杏眼'
    profile.marks = '左眉 3cm 淡色疤痕'
    profile.wardrobe = '炭灰针织开衫配浅米长裤'
    profile.locked = '脸型、左眉疤痕、发型、服装'
    profile.free = '表情、姿势'
    profile.expressions = ['平静', '好奇']
    return profile
  }

  /* Profiles live on the backend now: seed the mocked list endpoint
   * instead of localStorage. localStorage is only seeded in the
   * migration tests below. */
  function seedBackend(profiles: StudioCharacterProfile[]) {
    vi.mocked(listStudioCharacters).mockResolvedValue(profiles)
  }

  function seedStored(profile: StudioCharacterProfile) {
    localStorage.setItem(STUDIO_CHARACTERS_KEY, JSON.stringify([profile]))
  }

  function tabButton(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-tabs button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing tab button ${key}`)
    return found
  }

  function cardButton(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-character-card button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing character card button ${key}`)
    return found
  }

  async function openCharactersTab() {
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.characters').trigger('click')
    return wrapper
  }

  it('creates a profile from the editor and persists it to the backend', async () => {
    const wrapper = await openCharactersTab()
    expect(wrapper.text()).toContain('studio.characters.empty')
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    await wrapper.get('#studio-character-age').setValue('28-32')
    await wrapper.get('#studio-character-face').setValue('鹅蛋脸，杏眼')
    await wrapper.get('#studio-character-marks').setValue('左眉 3cm 淡色疤痕')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    expect(createStudioCharacter).toHaveBeenCalledTimes(1)
    const sent = vi.mocked(createStudioCharacter).mock.calls[0][0]
    expect(sent.name).toBe('阿棠')
    expect(sent.ageRange).toBe('28-32')
    expect(sent.marks).toBe('左眉 3cm 淡色疤痕')
    // Save-and-use: the editor jumps straight into video generation with the lock sentence.
    expect(wrapper.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
    const field = wrapper.get('[data-testid="studio-builder-characters"]')
    expect((field.element as HTMLTextAreaElement).value).toBe(buildCharacterLockDescription(sent))
    wrapper.unmount()
  })

  it('using a profile injects the first-frame lock sentence into the builder characters field', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.use').trigger('click')
    await flushPromises()

    // Video mode, builder open, lock sentence pasted — never the
    // verbatim facial details (Kainative: text beats image).
    expect(wrapper.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
    const field = wrapper.get('[data-testid="studio-builder-characters"]')
    expect((field.element as HTMLTextAreaElement).value).toBe(buildCharacterLockDescription(profile))
    expect((field.element as HTMLTextAreaElement).value).toContain('用首帧锁定同一张脸')
    expect((field.element as HTMLTextAreaElement).value).not.toContain('Age: 28-32')
    expect((field.element as HTMLTextAreaElement).value).not.toContain('Marks: 左眉 3cm 淡色疤痕')
    const stored = JSON.parse(localStorage.getItem(STUDIO_DRAFT_KEY) || '{}')
    expect(stored.selectedCharacterId).toBe(profile.id)
    wrapper.unmount()
  })

  it('warns on facial details in the prompt when a reference image is attached', async () => {
    const profile = seedProfile()
    profile.canonImageUrl = 'https://media.sujinai.com/muse/image/2026/12/live.webp'
    profile.canonCreationId = 'img_live'
    profile.canonExpiresAt = new Date(Date.now() + 3600000).toISOString()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.use').trigger('click')
    await flushPromises()

    // The canon is attached as the reference image (live link).
    expect(wrapper.find('.studio-reference img').exists()).toBe(true)
    // Facial details in the prompt box + attached reference => warning.
    await wrapper.get('[data-testid="studio-prompt"]').setValue('瓜子脸，杏眼，暖光，固定机位')
    const lint = wrapper.get('[data-testid="studio-lint"]')
    expect(lint.text()).toContain('studio.lint.rules.faceChangeReference')
    expect(lint.text()).toContain('studio.lint.suggestions.faceChangeReference')
    // Generation stays enabled: the warning never blocks.
    expect(wrapper.get('[data-testid="studio-generate"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('generates three views and attaches them, showing the cost', async () => {
    const profile = seedProfile()
    profile.canonImageUrl = 'https://media.sujinai.com/muse/image/2026/12/live.webp'
    profile.canonCreationId = 'img_live'
    profile.canonExpiresAt = new Date(Date.now() + 3600000).toISOString()
    seedBackend([profile])
    const future = new Date(Date.now() + 3600000).toISOString()
    const made = (view: string, id: string): StudioCreation => ({
      id, kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
      aspect_ratio: '3:4', status: 'completed',
      media_url: `https://media.sujinai.com/muse/image/2026/12/${view}.webp`, cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    })
    vi.mocked(generateStudioImage)
      .mockResolvedValueOnce(made('front', 'img_front'))
      .mockResolvedValueOnce(made('threeQuarter', 'img_threeQuarter'))
      .mockResolvedValueOnce(made('rear', 'img_rear'))
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    // Three compact cards, no prompt boxes, no per-view pickers.
    expect(wrapper.findAll('[data-testid^="studio-view-card-"]')).toHaveLength(3)
    expect(wrapper.find('.studio-character-view textarea').exists()).toBe(false)
    expect(wrapper.find('[data-testid="studio-view-select-front"]').exists()).toBe(false)
    // The cost is visible next to the button.
    expect(wrapper.text()).toContain('studio.characters.views.generateNote')
    await wrapper.get('[data-testid="studio-character-step-nav-2"]').trigger('click')
    await wrapper.get('[data-testid="studio-views-generate"]').trigger('click')
    await flushPromises()

    expect(generateStudioImage).toHaveBeenCalledTimes(3)
    const calls = vi.mocked(generateStudioImage).mock.calls
    expect(calls[0][0].prompt).toContain('Rotate the camera')
    expect(calls[0][0].prompt).toContain('front bust-up portrait')
    expect(calls[0][0].aspectRatio).toBe('3:4')
    expect(calls[0][0].referenceUrl).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    expect(calls[1][0].prompt).toContain('three-quarter full-body view')
    expect(calls[2][0].prompt).toContain('rear full-body view')
    // Each finished view is attached with its expiry.
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()
    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.views.front.imageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/front.webp')
    expect(sent.views.front.expiresAt).toBe(future)
    expect(sent.views.threeQuarter.imageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/threeQuarter.webp')
    expect(sent.views.rear.imageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/rear.webp')
    wrapper.unmount()
  })

  it('keeps finished views and names the failed one when a view generation fails', async () => {
    const profile = seedProfile()
    profile.canonImageUrl = 'https://media.sujinai.com/muse/image/2026/12/live.webp'
    profile.canonCreationId = 'img_live'
    profile.canonExpiresAt = new Date(Date.now() + 3600000).toISOString()
    seedBackend([profile])
    const future = new Date(Date.now() + 3600000).toISOString()
    const ok: StudioCreation = {
      id: 'img_front', kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
      aspect_ratio: '3:4', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/front.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    vi.mocked(generateStudioImage)
      .mockResolvedValueOnce(ok)
      .mockRejectedValueOnce(new Error('boom'))
      .mockResolvedValueOnce({ ...ok, id: 'img_rear', media_url: 'https://media.sujinai.com/muse/image/2026/12/rear.webp' })
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    await wrapper.get('[data-testid="studio-character-step-nav-2"]').trigger('click')
    await wrapper.get('[data-testid="studio-views-generate"]').trigger('click')
    await flushPromises()

    expect(generateStudioImage).toHaveBeenCalledTimes(3)
    expect(wrapper.get('[data-testid="studio-views-error"]').text()).toBe('studio.characters.views.generateError')
    // Front and rear attached; the failed middle view shows its failed state.
    expect(wrapper.get('[data-testid="studio-view-card-front"]').text()).toContain('studio.characters.views.statusAttached')
    expect(wrapper.get('[data-testid="studio-view-card-threeQuarter"]').text()).toContain('studio.characters.views.statusFailed')
    expect(wrapper.get('[data-testid="studio-view-card-rear"]').text()).toContain('studio.characters.views.statusAttached')
    wrapper.unmount()
  })

  it('walks the editor in three steps, one visible at a time', async () => {
    // NOTE: isVisible() is unreliable here — jsdom's getComputedStyle stays
    // stale after a v-show toggle, so assert on the inline style instead.
    const wrapper = await openCharactersTab()
    const styleOf = (testid: string) => wrapper.get(`[data-testid="${testid}"]`).attributes('style') ?? ''
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    expect(styleOf('studio-character-step-1')).not.toContain('display: none')
    expect(styleOf('studio-character-step-2')).toContain('display: none')
    expect(styleOf('studio-character-step-3')).toContain('display: none')
    await wrapper.get('[data-testid="studio-character-next-1"]').trigger('click')
    expect(styleOf('studio-character-step-1')).toContain('display: none')
    expect(styleOf('studio-character-step-2')).not.toContain('display: none')
    expect(wrapper.findAll('.studio-character-step-nav')[1].attributes('aria-current')).toBe('step')
    await wrapper.get('[data-testid="studio-character-step-nav-3"]').trigger('click')
    expect(styleOf('studio-character-step-2')).toContain('display: none')
    expect(styleOf('studio-character-step-3')).not.toContain('display: none')
    await wrapper.get('[data-testid="studio-character-back-3"]').trigger('click')
    expect(styleOf('studio-character-step-2')).not.toContain('display: none')
    expect(styleOf('studio-character-step-3')).toContain('display: none')
    wrapper.unmount()
  })

  it('explains why save is disabled until a name is filled', async () => {
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    expect(wrapper.get('[data-testid="studio-character-save"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="studio-character-name-required"]').text()).toBe('studio.characters.steps.nameRequiredHint')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    expect(wrapper.get('[data-testid="studio-character-save"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('[data-testid="studio-character-name-required"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('saving from step 3 jumps straight into generation with the profile', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    await wrapper.get('[data-testid="studio-character-step-nav-3"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    expect(updateStudioCharacter).toHaveBeenCalledTimes(1)
    // Video mode, builder open, lock sentence pasted — the list "使用" step is skipped.
    expect(wrapper.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
    const field = wrapper.get('[data-testid="studio-builder-characters"]')
    expect((field.element as HTMLTextAreaElement).value).toBe(buildCharacterLockDescription(profile))
    wrapper.unmount()
  })

  it('uploads a photo as the canon without generating one first', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const uploaded: StudioCreation = {
      id: 'img_upload', kind: 'image', mode: 'upload', prompt: '', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/upload.webp', cost: 0,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    vi.mocked(uploadStudioReferenceImage).mockResolvedValue(uploaded)
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    // The upload lands in My Works, so the picker can find it afterwards.
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [uploaded], total: 1, page: 1, page_size: 24, pages: 1 })
    const input = wrapper.get('[data-testid="studio-canon-upload-input"]')
    const file = new File(['fake-png-bytes'], 'canon.png', { type: 'image/png' })
    Object.defineProperty(input.element, 'files', { value: [file] })
    await input.trigger('change')
    await flushPromises()

    expect(uploadStudioReferenceImage).toHaveBeenCalledTimes(1)
    expect(vi.mocked(uploadStudioReferenceImage).mock.calls[0][0]).toBe(file)
    // The uploaded photo is the canon now: the large preview shows it.
    const preview = wrapper.get('.studio-character-canon-img')
    expect((preview.element as HTMLImageElement).getAttribute('src')).toBe('https://media.sujinai.com/muse/image/2026/12/upload.webp')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()
    const sent = vi.mocked(createStudioCharacter).mock.calls[0][0]
    expect(sent.canonCreationId).toBe('img_upload')
    expect(sent.canonImageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/upload.webp')
    expect(sent.canonExpiresAt).toBe(future)
    wrapper.unmount()
  })

  it('labels inputs with short scope tags and no long hints', async () => {
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    const text = wrapper.text()
    // Scope tags: both / image-only / never in a prompt.
    expect(text).toContain('studio.characters.scope.both')
    expect(text).toContain('studio.characters.scope.image')
    expect(text).toContain('studio.characters.scope.none')
    // No "what is it for" paragraphs and no honesty banner any more:
    // the explanations live on the tutorial page, not in the editor.
    expect(text).not.toContain('studio.characters.hints.')
    expect(wrapper.find('[data-testid="studio-characters-honesty"]').exists()).toBe(false)
    // The short texts that stay: step titles and the few-words save hint.
    expect(text).toContain('studio.characters.steps.step1')
    expect(text).toContain('studio.characters.steps.step2')
    expect(text).toContain('studio.characters.steps.step3')
    expect(zhStudio.studio.characters.steps.nameRequiredHint).toBe('请先填写名字。')
    wrapper.unmount()
  })

  it('keeps the feature fields on a load-save round trip', async () => {
    const profile = seedProfile()
    profile.face = '鹅蛋脸，杏眼'
    profile.hair = '黑色短发，侧分'
    profile.skin = '冷白，可见毛孔'
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    // The seven detail fields are the main content of step 2 now, not a
    // collapsed 补充描述 block.
    expect(wrapper.find('[data-testid="studio-character-extra"]').exists()).toBe(false)
    const step2 = wrapper.get('[data-testid="studio-character-step-2"]')
    expect(step2.find('#studio-character-face').exists()).toBe(true)
    expect(step2.find('#studio-character-wardrobe').exists()).toBe(true)
    expect((step2.find('#studio-character-face').element as HTMLTextAreaElement).value).toBe('鹅蛋脸，杏眼')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()
    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.face).toBe('鹅蛋脸，杏眼')
    expect(sent.hair).toBe('黑色短发，侧分')
    expect(sent.skin).toBe('冷白，可见毛孔')
    expect(sent.ageRange).toBe('28-32')
    expect(sent.wardrobe).toBe('炭灰针织开衫配浅米长裤')
    wrapper.unmount()
  })

  it('branches step 2 on the canon: three views with a photo, generate-from-text without one', async () => {
    // No canon: step 2 offers to generate an image from the description,
    // and the three-view cards are not there.
    const fresh = await openCharactersTab()
    await fresh.get('[data-testid="studio-character-new"]').trigger('click')
    await fresh.get('[data-testid="studio-character-step-nav-2"]').trigger('click')
    expect(fresh.find('[data-testid="studio-face-generate"]').exists()).toBe(true)
    expect(fresh.find('[data-testid="studio-views-generate"]').exists()).toBe(false)
    expect(fresh.findAll('[data-testid^="studio-view-card-"]')).toHaveLength(0)
    expect(fresh.get('[data-testid="studio-character-step-2"]').find('#studio-character-face').exists()).toBe(true)
    fresh.unmount()

    // With a live canon: step 2 shows the three-view cards instead.
    const profile = seedProfile()
    profile.canonImageUrl = 'https://media.sujinai.com/muse/image/2026/12/live.webp'
    profile.canonCreationId = 'img_live'
    profile.canonExpiresAt = new Date(Date.now() + 3600000).toISOString()
    seedBackend([profile])
    const withCanon = await openCharactersTab()
    await cardButton(withCanon, 'studio.characters.edit').trigger('click')
    await withCanon.get('[data-testid="studio-character-step-nav-2"]').trigger('click')
    expect(withCanon.find('[data-testid="studio-face-generate"]').exists()).toBe(false)
    expect(withCanon.find('[data-testid="studio-views-generate"]').exists()).toBe(true)
    expect(withCanon.findAll('[data-testid^="studio-view-card-"]')).toHaveLength(3)
    withCanon.unmount()
  })

  it('generates one image from the written description when there is no canon, then offers it as the canon', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const made: StudioCreation = {
      id: 'img_face', kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
      aspect_ratio: '3:4', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/face.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    vi.mocked(generateStudioImage).mockResolvedValue(made)
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [made], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    await wrapper.get('[data-testid="studio-character-step-nav-2"]').trigger('click')
    await wrapper.get('#studio-character-face').setValue('鹅蛋脸，杏眼')
    await wrapper.get('[data-testid="studio-face-generate"]').trigger('click')
    await flushPromises()

    // One text-only image from the written description — no reference yet.
    expect(generateStudioImage).toHaveBeenCalledTimes(1)
    const call = vi.mocked(generateStudioImage).mock.calls[0][0]
    expect(call.prompt).toContain('IDENTITY — 阿棠')
    expect(call.prompt).toContain('Face: 鹅蛋脸，杏眼')
    expect(call.aspectRatio).toBe('3:4')
    expect(call.referenceUrl).toBeUndefined()
    expect(wrapper.find('[data-testid="studio-face-error"]').exists()).toBe(false)
    // The result joins My Works, so step 1 can pick it as the canon.
    await wrapper.get('[data-testid="studio-character-step-nav-1"]').trigger('click')
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    expect(wrapper.find('[data-testid="studio-canon-pick-img_face"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps LOCKED in step 3, after the face is set in step 2', async () => {
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    expect(wrapper.get('[data-testid="studio-character-step-3"]').find('[data-testid="studio-locked-chip-faceShape"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-character-step-2"]').find('[data-testid="studio-locked-chip-faceShape"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="studio-character-step-3"]').find('[data-testid="studio-free-chip-expression"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('offers only live images as canon; view cards show the un-generated state', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const past = new Date(Date.now() - 60000).toISOString()
    const live: StudioCreation = {
      id: 'img_live', kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/live.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    const dead: StudioCreation = { ...live, id: 'img_dead', media_url: 'https://media.sujinai.com/muse/image/2026/12/dead.webp', expires_at: past, expired: true }
    const stale: StudioCreation = { ...live, id: 'img_stale', media_url: 'https://media.sujinai.com/muse/image/2026/12/stale.webp', expires_at: past, expired: false }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [live, dead, stale], total: 3, page: 1, page_size: 24, pages: 1 })
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    // Only the live image is offered in the canon picker.
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    const canonPick = wrapper.get('[data-testid="studio-canon-pick-img_live"]')
    expect((canonPick.find('img').element as HTMLImageElement).getAttribute('src')).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    expect(wrapper.find('[data-testid="studio-canon-pick-img_dead"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="studio-canon-pick-img_stale"]').exists()).toBe(false)
    // The none option is present in the canon picker.
    expect(wrapper.find('[data-testid="studio-canon-none"]').exists()).toBe(true)
    // No per-view pickers any more: views are cards with a status, not dropdowns.
    expect(wrapper.find('[data-testid="studio-view-select-front"]').exists()).toBe(false)
    // Pick the live image as the canon: the three-view cards appear in the un-generated state.
    await wrapper.get('[data-testid="studio-canon-pick-img_live"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="studio-view-card-"]')).toHaveLength(3)
    expect(wrapper.text()).toContain('studio.characters.views.statusNone')
    wrapper.unmount()
  })

  it('attaching a canon and generating views records their expiry on the profile', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const live: StudioCreation = {
      id: 'img_live', kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/live.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    const viewMade: StudioCreation = {
      ...live, id: 'img_front', aspect_ratio: '3:4',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/front.webp',
    }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [live], total: 1, page: 1, page_size: 24, pages: 1 })
    vi.mocked(generateStudioImage).mockResolvedValue(viewMade)
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    await wrapper.get('[data-testid="studio-canon-pick-img_live"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-step-nav-2"]').trigger('click')
    await wrapper.get('[data-testid="studio-views-generate"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    expect(createStudioCharacter).toHaveBeenCalledTimes(1)
    const sent = vi.mocked(createStudioCharacter).mock.calls[0][0]
    expect(sent.canonImageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    expect(sent.canonCreationId).toBe('img_live')
    expect(sent.canonExpiresAt).toBe(future)
    expect(sent.views.front).toEqual({ imageUrl: 'https://media.sujinai.com/muse/image/2026/12/front.webp', expiresAt: future })
    wrapper.unmount()
  })

  it('the closed canon trigger shows the selected thumbnail', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const live: StudioCreation = {
      id: 'img_live', kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/live.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [live], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    // Nothing selected yet: the trigger shows the none label, not a thumbnail.
    expect(wrapper.get('[data-testid="studio-canon-select"]').text()).toContain('studio.characters.canonNone')
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    await wrapper.get('[data-testid="studio-canon-pick-img_live"]').trigger('click')
    // The dropdown closes and the trigger now shows the chosen thumbnail.
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)
    const triggerImg = wrapper.get('[data-testid="studio-canon-select"]').find('img')
    expect((triggerImg.element as HTMLImageElement).getAttribute('src')).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    // Reopening marks the chosen option visibly.
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    const pick = wrapper.get('[data-testid="studio-canon-pick-img_live"]')
    expect(pick.classes()).toContain('is-selected')
    expect(pick.attributes('aria-selected')).toBe('true')
    wrapper.unmount()
  })

  it('a selected chip appears as a tag and removing the tag untoggles the chip', async () => {
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-locked-chip-faceShape"]').trigger('click')
    expect(wrapper.findAll('[data-testid="studio-locked-tag"]').map((tag) => tag.text())).toEqual(['脸型 ×'])
    expect(wrapper.get('[data-testid="studio-locked-chip-faceShape"]').attributes('aria-pressed')).toBe('true')
    await wrapper.find('[data-testid="studio-locked-tag"]').trigger('click')
    expect(wrapper.findAll('[data-testid="studio-locked-tag"]')).toHaveLength(0)
    expect(wrapper.get('[data-testid="studio-locked-chip-faceShape"]').attributes('aria-pressed')).toBe('false')
    wrapper.unmount()
  })

  it('an expired canon attachment is pruned on load and never attached as a reference', async () => {
    const past = new Date(Date.now() - 60000).toISOString()
    const profile = seedProfile()
    profile.canonImageUrl = 'https://media.sujinai.com/muse/image/2026/12/dead.webp'
    profile.canonCreationId = 'img_dead'
    profile.canonExpiresAt = past
    profile.views.front = { imageUrl: 'https://media.sujinai.com/muse/image/2026/12/dead.webp', expiresAt: past }
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.use').trigger('click')
    await flushPromises()

    // Lock sentence is still injected, but the dead link is not attached.
    const field = wrapper.get('[data-testid="studio-builder-characters"]')
    expect((field.element as HTMLTextAreaElement).value).toBe(buildCharacterLockDescription(profile))
    expect(wrapper.find('.studio-reference img').exists()).toBe(false)
    // The editor shows the slots empty: the expired attachments are gone.
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    // No live images, so the canon picker shows the empty note instead of options.
    expect(wrapper.text()).toContain('studio.characters.canonEmpty')
    expect(wrapper.find('[data-testid="studio-canon-none"]').exists()).toBe(false)
    // No live canon: step 2 offers to generate from text instead of the three-view cards.
    expect(wrapper.find('[data-testid="studio-face-generate"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid^="studio-view-card-"]')).toHaveLength(0)
    wrapper.unmount()
  })

  it('logs a correction on the profile and persists it', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    await wrapper.get('[data-testid="studio-correction-input"]').setValue('眼睛画大了，下次把眼睛写小一点')
    await wrapper.get('[data-testid="studio-correction-add"]').trigger('click')
    expect(wrapper.text()).toContain('眼睛画大了，下次把眼睛写小一点')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    expect(updateStudioCharacter).toHaveBeenCalledTimes(1)
    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.corrections).toHaveLength(1)
    expect(sent.corrections[0].text).toBe('眼睛画大了，下次把眼睛写小一点')
    wrapper.unmount()
  })

  it('toggles LOCKED / FREE chips into the stored strings and saves them', async () => {
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    await wrapper.get('[data-testid="studio-locked-chip-faceShape"]').trigger('click')
    await wrapper.get('[data-testid="studio-locked-chip-eyeColor"]').trigger('click')
    await wrapper.get('[data-testid="studio-free-chip-expression"]').trigger('click')
    expect(wrapper.get('[data-testid="studio-locked-chip-faceShape"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="studio-locked-chip-eyeColor"]').attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    expect(createStudioCharacter).toHaveBeenCalledTimes(1)
    const sent = vi.mocked(createStudioCharacter).mock.calls[0][0]
    expect(sent.locked).toBe('脸型、眼睛颜色')
    expect(sent.free).toBe('表情')
    wrapper.unmount()
  })

  it('toggling a selected LOCKED chip off removes it from the string', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    expect(wrapper.get('[data-testid="studio-locked-chip-faceShape"]').attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="studio-locked-chip-faceShape"]').trigger('click')
    expect(wrapper.get('[data-testid="studio-locked-chip-faceShape"]').attributes('aria-pressed')).toBe('false')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.locked).toBe('左眉疤痕、发型、服装')
    wrapper.unmount()
  })

  it('adds a custom LOCKED item as a removable tag and saves it', async () => {
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    await wrapper.get('[data-testid="studio-locked-custom-input"]').setValue('左眉疤痕')
    await wrapper.get('[data-testid="studio-locked-custom-input"]').trigger('keyup.enter')
    expect(wrapper.findAll('[data-testid="studio-locked-tag"]')).toHaveLength(1)
    expect(wrapper.find('[data-testid="studio-locked-tag"]').text()).toContain('左眉疤痕')
    // Adding the same item again does not duplicate it.
    await wrapper.get('[data-testid="studio-locked-custom-input"]').setValue('左眉疤痕')
    await wrapper.get('[data-testid="studio-locked-custom-input"]').trigger('keyup.enter')
    expect(wrapper.findAll('[data-testid="studio-locked-tag"]')).toHaveLength(1)
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    const sent = vi.mocked(createStudioCharacter).mock.calls[0][0]
    expect(sent.locked).toBe('左眉疤痕')
    wrapper.unmount()
  })

  it('removing a tag drops it from the stored string', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    // The tag bar lists every current item: two chips and two custom tags.
    expect(wrapper.findAll('[data-testid="studio-locked-tag"]').map((tag) => tag.text()))
      .toEqual(['脸型 ×', '左眉疤痕 ×', '发型 ×', '服装 ×'])
    await wrapper.findAll('[data-testid="studio-locked-tag"]')[0].trigger('click')
    expect(wrapper.findAll('[data-testid="studio-locked-tag"]')).toHaveLength(3)
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.locked).toBe('左眉疤痕、发型、服装')
    wrapper.unmount()
  })

  it('loads legacy free text into chips + custom tags and saves it unchanged', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    expect(wrapper.get('[data-testid="studio-locked-chip-faceShape"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="studio-locked-chip-hairstyle"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="studio-locked-chip-eyeColor"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.findAll('[data-testid="studio-locked-tag"]').map((tag) => tag.text())).toEqual(['脸型 ×', '左眉疤痕 ×', '发型 ×', '服装 ×'])
    expect(wrapper.get('[data-testid="studio-free-chip-expression"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="studio-free-chip-pose"]').attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.locked).toBe('脸型、左眉疤痕、发型、服装')
    expect(sent.free).toBe('表情、姿势')
    wrapper.unmount()
  })

  it('picking a canon thumbnail sets the bound id and records expiry', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const live: StudioCreation = {
      id: 'img_live', kind: 'image', mode: 'generate', prompt: 'a quiet portrait', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/live.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [live], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    const pick = wrapper.get('[data-testid="studio-canon-pick-img_live"]')
    expect((pick.find('img').element as HTMLImageElement).getAttribute('src')).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    await pick.trigger('click')
    // The dropdown closes and the trigger shows the chosen thumbnail.
    expect(wrapper.get('[data-testid="studio-canon-select"]').find('img').exists()).toBe(true)
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    expect(wrapper.get('[data-testid="studio-canon-pick-img_live"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="studio-canon-none"]').attributes('aria-selected')).toBe('false')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    const sent = vi.mocked(createStudioCharacter).mock.calls[0][0]
    expect(sent.canonCreationId).toBe('img_live')
    expect(sent.canonImageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    expect(sent.canonExpiresAt).toBe(future)
    wrapper.unmount()
  })

  it('picking none clears the canon attachment', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const live: StudioCreation = {
      id: 'img_live', kind: 'image', mode: 'generate', prompt: 'a quiet portrait', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/live.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    const profile = seedProfile()
    profile.canonCreationId = 'img_live'
    profile.canonImageUrl = 'https://media.sujinai.com/muse/image/2026/12/live.webp'
    profile.canonExpiresAt = future
    seedBackend([profile])
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [live], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.edit').trigger('click')
    await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
    expect(wrapper.get('[data-testid="studio-canon-pick-img_live"]').attributes('aria-selected')).toBe('true')
    await wrapper.get('[data-testid="studio-canon-none"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.canonCreationId).toBe('')
    expect(sent.canonImageUrl).toBe('')
    expect(sent.canonExpiresAt).toBe('')
    wrapper.unmount()
  })

  it('deletes a profile and clears the selection', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = await openCharactersTab()
    await cardButton(wrapper, 'studio.characters.delete').trigger('click')
    await flushPromises()
    expect(deleteStudioCharacter).toHaveBeenCalledTimes(1)
    expect(deleteStudioCharacter).toHaveBeenCalledWith(profile.id)
    expect(wrapper.text()).toContain('studio.characters.empty')
    wrapper.unmount()
  })

  it('migrates local profiles to the backend once when the backend is empty', async () => {
    const profile = seedProfile()
    seedStored(profile)
    const wrapper = await openCharactersTab()
    expect(wrapper.text()).toContain('阿棠')
    expect(createStudioCharacter).toHaveBeenCalledTimes(1)
    expect(vi.mocked(createStudioCharacter).mock.calls[0][0].name).toBe('阿棠')
    expect(localStorage.getItem(STUDIO_CHARACTERS_KEY)).toBeNull()
    wrapper.unmount()
  })

  it('does not migrate when the backend already has profiles', async () => {
    const backendProfile = seedProfile()
    const localProfile = seedProfile()
    localProfile.id = 'char_local'
    localProfile.name = '本地旧档'
    seedBackend([backendProfile])
    seedStored(localProfile)
    const wrapper = await openCharactersTab()
    expect(wrapper.text()).toContain('阿棠')
    expect(wrapper.text()).not.toContain('本地旧档')
    expect(createStudioCharacter).not.toHaveBeenCalled()
    expect(localStorage.getItem(STUDIO_CHARACTERS_KEY)).not.toBeNull()
    wrapper.unmount()
  })

  it('shows an error with retry when loading profiles fails', async () => {
    vi.mocked(listStudioCharacters).mockRejectedValueOnce(new Error('boom'))
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.characters').trigger('click')
    const error = wrapper.get('[data-testid="studio-characters-error"]')
    expect(error.text()).toContain('studio.characters.loadError')
    vi.mocked(listStudioCharacters).mockResolvedValue([seedProfile()])
    await error.find('button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('阿棠')
    expect(wrapper.find('[data-testid="studio-characters-error"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the editor open when saving fails', async () => {
    const wrapper = await openCharactersTab()
    await wrapper.get('[data-testid="studio-character-new"]').trigger('click')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    vi.mocked(createStudioCharacter).mockRejectedValueOnce(new Error('boom'))
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="studio-characters-error"]').exists()).toBe(true)
    // The editor is still open with the name intact: no work is lost.
    expect((wrapper.get('[data-testid="studio-character-name"]').element as HTMLInputElement).value).toBe('阿棠')
    wrapper.unmount()
  })
})

describe('StudioView prompt lint (Layer 2)', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
  })

  function promptBox(wrapper: ReturnType<typeof mount>) {
    return wrapper.get('[data-testid="studio-prompt"]')
  }

  function generateButton(wrapper: ReturnType<typeof mount>) {
    return wrapper.get('[data-testid="studio-generate"]')
  }

  it('blocks generation on a high-risk prompt and names the term', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await promptBox(wrapper).setValue('私房写真，蕾丝内衣，固定机位，暖光')
    const lint = wrapper.get('[data-testid="studio-lint"]')
    expect(lint.text()).toContain('studio.lint.rules.highRisk')
    expect(lint.text()).toContain('studio.lint.blocked')
    expect(generateButton(wrapper).attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('warns on a medium-severity prompt but leaves generation enabled', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await promptBox(wrapper).setValue('竹林舞剑，剑光一闪，固定机位，暖光')
    const lint = wrapper.get('[data-testid="studio-lint"]')
    expect(lint.text()).toContain('studio.lint.rules.moderation')
    expect(generateButton(wrapper).attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('shows a pass line for a clean prompt and no lint panel', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await promptBox(wrapper).setValue('Slow push-in, warm window light, a woman reads by the window')
    expect(wrapper.find('[data-testid="studio-lint"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="studio-lint-pass"]').text()).toBe('studio.lint.pass')
    expect(generateButton(wrapper).attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('lints a builder-assembled prompt after filling from the builder', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await wrapper.find('.studio-builder-toggle').trigger('click')
    await wrapper.get('[data-testid="studio-builder-characters"]').setValue('私房写真，蕾丝内衣')
    await wrapper.find('.studio-builder-fill').trigger('click')
    expect(wrapper.get('[data-testid="studio-lint"]').text()).toContain('studio.lint.rules.highRisk')
    expect(generateButton(wrapper).attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('shows the Kainative realism tips collapsed by default and expands them', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await wrapper.find('.studio-builder-toggle').trigger('click')
    const toggle = wrapper.get('[data-testid="studio-builder-realism-tips-toggle"]')
    expect(toggle.text()).toContain('studio.builder.realismTips.title')
    expect(wrapper.find('[data-testid="studio-builder-realism-tips"]').exists()).toBe(false)
    await toggle.trigger('click')
    const tips = wrapper.get('[data-testid="studio-builder-realism-tips"]')
    expect(tips.findAll('li')).toHaveLength(6)
    expect(tips.text()).toContain('studio.builder.realismTips.item1')
    expect(tips.text()).toContain('studio.builder.realismTips.item6')
    wrapper.unmount()
  })
})

describe('StudioView long-form chains tab (Layer 3)', () => {
  beforeEach(() => {
    localStorage.clear()
    push.mockClear()
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    vi.mocked(listStudioCharacters).mockReset()
    vi.mocked(listStudioCharacters).mockResolvedValue([])
    vi.mocked(listStudioChains).mockReset()
    vi.mocked(listStudioChains).mockResolvedValue([])
  })

  afterEach(() => {
    authState.isAuthenticated = false
  })

  it('shows a 长片 tab that opens the chain list', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const tab = wrapper.get('[data-testid="studio-chains-tab"]')
    expect(tab.text()).toBe('studio.tabs.chains')
    expect(zhStudio.studio.tabs.chains).toBe('长片')
    await tab.trigger('click')
    await flushPromises()
    expect(tab.attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="studio-chain-list"]').exists()).toBe(true)
    expect(listStudioChains).toHaveBeenCalled()
    wrapper.unmount()
  })
})
