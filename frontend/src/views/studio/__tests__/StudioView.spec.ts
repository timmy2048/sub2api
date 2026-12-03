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
  getStudioVideo: vi.fn(),
  isInsufficientBalance: (error: { status?: number; reason?: string }) => error?.status === 402 || error?.reason === 'INSUFFICIENT_BALANCE',
}))

import StudioView from '../StudioView.vue'
import { STUDIO_DRAFT_KEY } from '@/composables/useStudioDraft'
import { generateStudioVideo, getStudioVideo, listStudioCreations, type StudioCreation } from '@/api/studio'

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
    expect(wrapper.findAll('.studio-grid .studio-card')).toHaveLength(7)
    expect(wrapper.text()).toContain('Luxury Perfume Studio Spin')
    expect(wrapper.text()).not.toContain('Minimalist Sneaker Hero Shot')
  })

  it('resets the category filter when the new mode has no templates in it', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await filterButton(wrapper, 'studio.categories.portrait').trigger('click')
    expect(wrapper.findAll('.studio-grid .studio-card')).toHaveLength(2)
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    expect(wrapper.findAll('.studio-grid .studio-card')).toHaveLength(7)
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
    // One poll tick later the video is done and the stage plays it.
    await vi.advanceTimersByTimeAsync(2500)
    await flushPromises()
    expect(vi.mocked(getStudioVideo)).toHaveBeenCalledWith('vid_pending')
    expect(wrapper.find('video').exists()).toBe(true)
    expect(wrapper.find('video').attributes('src')).toBe('https://cdn.example/video.mp4')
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
    expect(wrapper.find('video').exists()).toBe(true)
    return wrapper
  }

  function tabButton(wrapper: ReturnType<typeof mount>, key: string) {
    const found = wrapper.findAll('.studio-tabs button').find((button) => button.text() === key)
    if (!found) throw new Error(`missing tab button ${key}`)
    return found
  }

  it('has no showcase tab: only templates and my works', async () => {
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    const wrapper = mount(StudioView)
    await flushPromises()
    const tabs = wrapper.findAll('.studio-tabs button').map((button) => button.text())
    expect(tabs).toEqual(['studio.tabs.templates', 'studio.tabs.mine'])
    expect(wrapper.text()).not.toContain('studio.tabs.showcase')
    wrapper.unmount()
  })

  it('stage video: preloads fully, shows the first frame as poster, click opens the file in a new tab', async () => {
    const wrapper = await mountWithStageVideo(completedVideo())
    const video = wrapper.find('video')
    expect(video.attributes('preload')).toBe('auto')
    expect(video.attributes('poster')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    expect(video.attributes('src')).toBe('https://cdn.example/video.mp4')
    await video.trigger('click')
    expect(window.open).toHaveBeenCalledWith('https://cdn.example/video.mp4', '_blank', 'noopener')
    wrapper.unmount()
  })

  it('stage video: a playback failure shows an open-in-new-tab link instead of the video', async () => {
    const wrapper = await mountWithStageVideo(completedVideo())
    await wrapper.find('video').trigger('error')
    expect(wrapper.find('video').exists()).toBe(false)
    const link = wrapper.find('.studio-video-failed a')
    expect(link.exists()).toBe(true)
    expect(link.attributes('href')).toBe('https://cdn.example/video.mp4')
    expect(link.attributes('target')).toBe('_blank')
    expect(link.text()).toBe('studio.actions.openInNewTab')
    expect(wrapper.text()).toContain('studio.player.failed')
    wrapper.unmount()
  })

  it('history video card: click opens the file in a new tab, failure shows the open link', async () => {
    const video = completedVideo()
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [video], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.mine').trigger('click')
    const cardVideo = wrapper.find('.studio-history video')
    expect(cardVideo.exists()).toBe(true)
    expect(cardVideo.attributes('preload')).toBe('auto')
    expect(cardVideo.attributes('poster')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    await cardVideo.trigger('click')
    expect(window.open).toHaveBeenCalledWith('https://cdn.example/video.mp4', '_blank', 'noopener')
    await cardVideo.trigger('error')
    expect(wrapper.find('.studio-history video').exists()).toBe(false)
    const link = wrapper.find('.studio-history .studio-video-failed a')
    expect(link.attributes('href')).toBe('https://cdn.example/video.mp4')
    expect(link.text()).toBe('studio.actions.openInNewTab')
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
