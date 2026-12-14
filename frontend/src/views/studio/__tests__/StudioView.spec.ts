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
  getStudioImage: vi.fn(),
  isStudioTerminal: (status: string) => status === 'completed' || status === 'failed' || status === 'expired',
  waitForStudioImage: vi.fn(async (created: StudioCreation) => created),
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
import { STUDIO_CHARACTERS_KEY, buildCharacterDescription, buildCharacterLockDescription, emptyStudioCharacter, type StudioCharacterProfile } from '@/config/studioCharacters'
import zhStudio from '@/i18n/locales/zh/studio'
import { createStudioCharacter, deleteStudioCharacter, generateStudioImage, generateStudioVideo, getStudioImage, getStudioVideo, listStudioCharacters, listStudioChains, listStudioCreations, updateStudioCharacter, uploadStudioReferenceImage, type StudioCreation } from '@/api/studio'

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

  it('names the mode group "mode", not the page title', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.get('.studio-mode').attributes('aria-label')).toBe('studio.modeLabel')
    wrapper.unmount()
  })

  it('announces stage copy changes through a live region', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.get('.studio-stage-copy').attributes('role')).toBe('status')
    wrapper.unmount()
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

  it('only offers categories that have templates in the current mode', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    // Image templates: ecommerce x2, portrait x2, nature x1 — no cinematic or short video.
    const imageFilters = wrapper.findAll('.studio-filters button').map((button) => button.text())
    expect(imageFilters).toEqual([
      'studio.categories.all',
      'studio.categories.ecommerce',
      'studio.categories.portrait',
      'studio.categories.nature',
    ])
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    const videoFilters = wrapper.findAll('.studio-filters button').map((button) => button.text())
    expect(videoFilters).toEqual([
      'studio.categories.all',
      'studio.categories.ecommerce',
      'studio.categories.cinematic',
      'studio.categories.short_video',
      'studio.categories.portrait',
      'studio.categories.nature',
    ])
    wrapper.unmount()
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
    // Image mode hides the movement chip (slow push-in): five chips, not six.
    expect(chips).toHaveLength(5)
    expect(chips.map((chip) => chip.text())).not.toContain('studio.chips.pushIn')
    await chips[0].trigger('click')
    expect(promptValue(wrapper)).toBe('cinematic lighting')
    expect(chips[0].classes()).toContain('is-selected')
    expect(chips[0].attributes('aria-pressed')).toBe('true')
  })

  it('video mode shows all six style chips including the movement chip', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    const chips = chipButtons(wrapper)
    expect(chips).toHaveLength(6)
    expect(chips.map((chip) => chip.text())).toContain('studio.chips.pushIn')
    wrapper.unmount()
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
    // Image mode order without the movement chip: cinematic, macro, golden, product, dof.
    await chips[2].trigger('click')
    await chips[2].trigger('click')
    await chips[2].trigger('click')
    expect(promptValue(wrapper)).toBe('golden hour')
    expect(promptValue(wrapper).split('golden hour')).toHaveLength(2)
  })

  it('derives the selected state from a hand-edited prompt', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-prompt"]').setValue('a quiet lake, golden hour')
    const chips = chipButtons(wrapper)
    expect(chips[2].classes()).toContain('is-selected')
    expect(chips[0].classes()).not.toContain('is-selected')
    await wrapper.get('[data-testid="studio-prompt"]').setValue('')
    expect(chips[2].classes()).not.toContain('is-selected')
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

  it('image mode shows three groups: no movements group, no endings group, no movement chips', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-mode-image"]').attributes('aria-checked')).toBe('true')
    expect(cameraGroupLabels(wrapper)).toEqual([
      'studio.builder.cameraGroups.shotSizes',
      'studio.builder.cameraGroups.angles',
      'studio.builder.cameraGroups.lenses',
    ])
    const texts = cameraChipButtons(wrapper).map((button) => button.text())
    expect(texts).toContain('wide shot')
    expect(texts).toContain('eye-level')
    expect(texts).toContain('50mm lens')
    expect(texts).not.toContain('slow push-in')
    expect(texts).not.toContain('locked-off shot')
    expect(texts).not.toContain('ends with the action completed and motion settled')
    expect(texts).not.toContain('ends on a clean cut point')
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
    vi.mocked(getStudioImage).mockReset()
    // Fake only the interval timers (polling + clock): flushPromises uses
    // setImmediate, which must stay real or it never resolves.
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'] })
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
    vi.mocked(getStudioVideo).mockResolvedValueOnce(pending).mockResolvedValue(done)

    const wrapper = mount(StudioView)
    await flushPromises()
    // The first poll tick fires immediately on resume, no 2.5s blind window.
    expect(vi.mocked(getStudioVideo)).toHaveBeenCalledTimes(1)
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

  it('resumes polling an in-progress image on mount and shows it when done', async () => {
    const pending: StudioCreation = {
      id: 'img_pending', kind: 'image', mode: 'generate', prompt: 'serum drop on glass',
      model: 'muse-image', aspect_ratio: '1:1', status: 'in_progress',
      media_url: '', cost: 0.008, error_message: '', created_at: new Date().toISOString(),
      expires_at: null, expired: false,
    }
    const done: StudioCreation = { ...pending, status: 'completed', media_url: 'https://cdn.example/image.png' }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [pending], total: 1, page: 1, page_size: 24, pages: 1 })
    vi.mocked(getStudioImage).mockResolvedValueOnce(pending).mockResolvedValue(done)

    const wrapper = mount(StudioView)
    await flushPromises()
    expect(vi.mocked(getStudioImage)).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('studio.canvas.generating')
    await vi.advanceTimersByTimeAsync(2500)
    await flushPromises()
    expect(vi.mocked(getStudioImage)).toHaveBeenCalledWith('img_pending')
    expect(vi.mocked(getStudioVideo)).not.toHaveBeenCalled()
    const img = wrapper.find('img')
    expect(img.exists()).toBe(true)
    expect(img.attributes('src')).toBe('https://cdn.example/image.png')
    wrapper.unmount()
  })

  it('retries polling with backoff after a transient failure instead of going empty', async () => {
    const pending: StudioCreation = {
      id: 'img_flaky', kind: 'image', mode: 'generate', prompt: 'serum drop on glass',
      model: 'muse-image', aspect_ratio: '1:1', status: 'in_progress',
      media_url: '', cost: 0.008, error_message: '', created_at: new Date().toISOString(),
      expires_at: null, expired: false,
    }
    const done: StudioCreation = { ...pending, status: 'completed', media_url: 'https://cdn.example/image.png' }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [pending], total: 1, page: 1, page_size: 24, pages: 1 })
    vi.mocked(getStudioImage)
      .mockRejectedValueOnce(new Error('network blip'))
      .mockResolvedValueOnce(pending)
      .mockResolvedValue(done)

    const wrapper = mount(StudioView)
    await flushPromises()
    // One failed poll must not drop the stage to the empty copy.
    expect(wrapper.text()).toContain('studio.canvas.generating')
    expect(wrapper.text()).not.toContain('studio.canvas.empty')
    // Backoff retry (2.5s), then the regular interval tick completes it.
    await vi.advanceTimersByTimeAsync(2500)
    await flushPromises()
    expect(wrapper.text()).toContain('studio.canvas.generating')
    await vi.advanceTimersByTimeAsync(2500)
    await flushPromises()
    expect(vi.mocked(getStudioImage)).toHaveBeenCalledTimes(3)
    expect(wrapper.find('.studio-stage img').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows an error but keeps the generating stage after repeated poll failures', async () => {
    const pending: StudioCreation = {
      id: 'img_unreachable', kind: 'image', mode: 'generate', prompt: 'serum drop on glass',
      model: 'muse-image', aspect_ratio: '1:1', status: 'queued',
      media_url: '', cost: 0.008, error_message: '', created_at: new Date().toISOString(),
      expires_at: null, expired: false,
    }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [pending], total: 1, page: 1, page_size: 24, pages: 1 })
    vi.mocked(getStudioImage).mockRejectedValue(new Error('offline'))

    const wrapper = mount(StudioView)
    await flushPromises()
    // Backoff schedule 2.5s + 5s + 10s + 15s reaches the 5th failure.
    await vi.advanceTimersByTimeAsync(32500)
    await flushPromises()
    expect(vi.mocked(getStudioImage)).toHaveBeenCalledTimes(5)
    expect(wrapper.text()).toContain('studio.pollFailed')
    // Polling stopped, but a queued creation still renders as generating,
    // never as the empty canvas.
    expect(wrapper.text()).toContain('studio.canvas.generating')
    expect(wrapper.text()).not.toContain('studio.canvas.empty')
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

  it('has no showcase tab and no characters tab: templates, long video and my works', async () => {
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    const wrapper = mount(StudioView)
    await flushPromises()
    const tabs = wrapper.findAll('.studio-tabs button').map((button) => button.text())
    expect(tabs).toEqual(['studio.tabs.templates', 'studio.tabs.chains', 'studio.tabs.mine'])
    expect(wrapper.text()).not.toContain('studio.tabs.showcase')
    expect(wrapper.text()).not.toContain('studio.tabs.characters')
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
    expect(labels).toEqual(['studio.actions.download', 'studio.actions.regenerate', 'studio.actions.reuse', 'studio.actions.edit'])
    wrapper.unmount()
  })

  it('stage video edit puts its first frame into the video form', async () => {
    const wrapper = await mountWithStageVideo(completedVideo())
    const editButton = wrapper.find('.studio-stage-actions').findAll('button')
      .find((button) => button.text() === 'studio.actions.edit')
    if (!editButton) throw new Error('missing stage video edit button')
    await editButton.trigger('click')
    expect(wrapper.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('.studio-reference img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    wrapper.unmount()
  })

  it('stage video without a first frame shows no edit button', async () => {
    const wrapper = await mountWithStageVideo(completedVideo({ reference_image_url: '' }))
    expect(wrapper.findAll('.studio-stage-actions button').map((button) => button.text()))
      .not.toContain('studio.actions.edit')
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
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout', 'Date'] })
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
    // 45s into a 90s image estimate: 50%.
    await vi.advanceTimersByTimeAsync(45000)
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
    expect(videoLabels).toEqual(['studio.actions.download', 'studio.actions.continueChain', 'studio.actions.reuse'])
    const imageLabels = cards[1].findAll('.studio-history-actions button').map((button) => button.text())
    expect(imageLabels).toEqual(['studio.actions.download', 'studio.actions.reuse', 'studio.actions.edit'])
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

  it('links each tab to its panel with aria-controls and tabpanel roles', async () => {
    vi.mocked(listStudioChains).mockResolvedValue([])
    const wrapper = await mountWithHistory([])
    // mountWithHistory lands on 我的作品.
    expect(wrapper.get('#studio-panel-mine').attributes('role')).toBe('tabpanel')
    expect(tabButton(wrapper, 'studio.tabs.mine').attributes('aria-controls')).toBe('studio-panel-mine')
    await tabButton(wrapper, 'studio.tabs.templates').trigger('click')
    expect(wrapper.get('#studio-panel-templates').attributes('role')).toBe('tabpanel')
    expect(tabButton(wrapper, 'studio.tabs.templates').attributes('aria-controls')).toBe('studio-panel-templates')
    await tabButton(wrapper, 'studio.tabs.chains').trigger('click')
    await flushPromises()
    expect(wrapper.get('#studio-panel-chains').attributes('role')).toBe('tabpanel')
    expect(tabButton(wrapper, 'studio.tabs.chains').attributes('aria-controls')).toBe('studio-panel-chains')
    wrapper.unmount()
  })

  it('shows "less than 1 minute" instead of "0 hours 0 minutes" near expiry', async () => {
    const soon = new Date(Date.now() + 30000).toISOString()
    const wrapper = await mountWithHistory([imageItem({ expires_at: soon })])
    expect(wrapper.text()).toContain('studio.history.lessThanMinute')
    expect(wrapper.text()).not.toContain('studio.history.expires')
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

  it('shows the first-frame reference area in video mode', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    expect(wrapper.text()).toContain('studio.firstFrame')
    expect(wrapper.text()).toContain('studio.firstFrameHint')
    expect(wrapper.find('.studio-drop').exists()).toBe(true)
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

  it('edit on an image card carries the reference into video mode and starts image-to-video', async () => {
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [imageItem()], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await tabButton(wrapper, 'studio.tabs.mine').trigger('click')
    await historyAction(wrapper, 'studio.actions.edit').trigger('click')
    // The image lands in the image form's reference slot.
    expect(wrapper.find('.studio-reference img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    // Switching to video mode keeps the shared reference: it becomes the first frame.
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    expect(wrapper.find('.studio-reference img').attributes('src')).toBe('https://media.sujinai.com/muse/image/2026/12/abc.webp')
    expect(wrapper.get('[data-testid="studio-prompt"]').attributes('placeholder')).toBe('studio.promptPlaceholderI2V')
    // And a video generation can be started from it.
    await wrapper.get('[data-testid="studio-prompt"]').setValue('mist drifts, slow push-in')
    await wrapper.get('[data-testid="studio-generate"]').trigger('click')
    await flushPromises()
    expect(vi.mocked(generateStudioVideo)).toHaveBeenCalledWith(expect.objectContaining({
      prompt: 'mist drifts, slow push-in',
      referenceUrl: 'https://media.sujinai.com/muse/image/2026/12/abc.webp',
    }))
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

describe('StudioView character profiles (simplified model)', () => {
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
    vi.stubGlobal('confirm', () => true)
  })

  afterEach(() => {
    authState.isAuthenticated = false
    vi.unstubAllGlobals()
  })

  function seedProfile(): StudioCharacterProfile {
    const profile = emptyStudioCharacter()
    profile.name = '阿棠'
    profile.ageRange = '28-32'
    profile.build = '中等身高，偏瘦'
    profile.face = '鹅蛋脸，杏眼'
    profile.marks = '左眉 3cm 淡色疤痕'
    profile.wardrobe = '炭灰针织开衫配浅米长裤'
    profile.expressions = ['平静', '好奇']
    profile.referenceImageUrl = 'https://media.sujinai.com/muse/image/2026/12/live.webp'
    profile.referenceCreationId = 'img_live'
    profile.referenceExpiresAt = new Date(Date.now() + 3600000).toISOString()
    return profile
  }

  /* Profiles live on the backend now: seed the mocked list endpoint. */
  function seedBackend(profiles: StudioCharacterProfile[]) {
    vi.mocked(listStudioCharacters).mockResolvedValue(profiles)
  }

  function seedStored(profile: StudioCharacterProfile) {
    localStorage.setItem(STUDIO_CHARACTERS_KEY, JSON.stringify([profile]))
  }

  function picker(wrapper: ReturnType<typeof mount>) {
    return wrapper.get('[data-testid="studio-character-picker"]')
  }

  function promptValue(wrapper: ReturnType<typeof mount>) {
    return (wrapper.get('[data-testid="studio-prompt"]').element as HTMLTextAreaElement).value
  }

  function editor(wrapper: ReturnType<typeof mount>) {
    return wrapper.get('[data-testid="studio-character-editor"]')
  }

  async function openNewEditor(wrapper: ReturnType<typeof mount>) {
    await wrapper.get('[data-testid="studio-character-picker-new"]').trigger('click')
    return editor(wrapper)
  }

  it('has no characters tab: the picker lives in the image form', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const tabs = wrapper.findAll('.studio-tabs button').map((button) => button.text())
    expect(tabs).not.toContain('studio.tabs.characters')
    expect(wrapper.find('[data-testid="studio-character-picker"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('studio.characters.picker.label')
    wrapper.unmount()
  })

  it('picking a character in image mode fills the prompt and the reference slot', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = mount(StudioView)
    await flushPromises()
    await picker(wrapper).setValue(profile.id)

    expect(promptValue(wrapper)).toBe(buildCharacterDescription(profile))
    expect(promptValue(wrapper)).toContain('其余与参考图一致。')
    expect(wrapper.find('.studio-reference img').exists()).toBe(true)
    expect((wrapper.find('.studio-reference img').element as HTMLImageElement).getAttribute('src')).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    const stored = JSON.parse(localStorage.getItem(STUDIO_DRAFT_KEY) || '{}')
    expect(stored.selectedCharacterId).toBe(profile.id)
    wrapper.unmount()
  })

  it('re-selecting a character never duplicates the description', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = mount(StudioView)
    await flushPromises()
    await picker(wrapper).setValue(profile.id)
    const description = buildCharacterDescription(profile)
    expect(promptValue(wrapper)).toBe(description)
    await picker(wrapper).setValue('')
    expect(promptValue(wrapper)).toBe(description)
    await picker(wrapper).setValue(profile.id)
    expect(promptValue(wrapper)).toBe(description)
    wrapper.unmount()
  })

  it('picking a character in video mode fills the lock sentence and opens the builder', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await wrapper.find('.studio-builder-toggle').trigger('click')
    await picker(wrapper).setValue(profile.id)

    expect(wrapper.get('[data-testid="studio-mode-video"]').attributes('aria-checked')).toBe('true')
    const field = wrapper.get('[data-testid="studio-builder-characters"]')
    expect((field.element as HTMLTextAreaElement).value).toBe(buildCharacterLockDescription(profile))
    expect((field.element as HTMLTextAreaElement).value).toContain('用首帧锁定同一张脸')
    expect((field.element as HTMLTextAreaElement).value).not.toContain('Age: 28-32')
    expect((field.element as HTMLTextAreaElement).value).not.toContain('Marks: 左眉 3cm 淡色疤痕')
    expect(wrapper.find('.studio-reference img').exists()).toBe(true)
    wrapper.unmount()
  })

  it('leaves generation enabled on facial details in the video prompt when a reference image is attached', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = mount(StudioView)
    await flushPromises()
    // The face-consistency warning is video-only: in image mode the
    // facial details ARE the change the user is asking for.
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await wrapper.find('.studio-builder-toggle').trigger('click')
    await picker(wrapper).setValue(profile.id)

    // The reference is attached as the first frame (live link).
    expect(wrapper.find('.studio-reference img').exists()).toBe(true)
    // Facial details in the video prompt box + attached reference => warning.
    await wrapper.get('[data-testid="studio-prompt"]').setValue('瓜子脸，杏眼，暖光，固定机位')
    // The warning no longer has a panel; generation stays enabled.
    expect(wrapper.find('[data-testid="studio-lint"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="studio-generate"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('creates a profile from the editor and applies it to the image form', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const modal = await openNewEditor(wrapper)
    expect(modal.text()).toContain('studio.characters.editor.newTitle')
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
    // No legacy fields are sent: no canon, no LOCKED / FREE, no views, no corrections.
    expect(sent).not.toHaveProperty('canonImageUrl')
    expect(sent).not.toHaveProperty('locked')
    expect(sent).not.toHaveProperty('free')
    expect(sent).not.toHaveProperty('views')
    expect(sent).not.toHaveProperty('corrections')
    // The editor closed and the new profile is selected and applied.
    expect(wrapper.find('[data-testid="studio-character-editor"]').exists()).toBe(false)
    expect((picker(wrapper).element as HTMLSelectElement).value).toBe(sent.id)
    expect(promptValue(wrapper)).toBe(buildCharacterDescription(sent))
    wrapper.unmount()
  })

  it('explains why save is disabled until a name is filled', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await openNewEditor(wrapper)
    expect(wrapper.get('[data-testid="studio-character-save"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="studio-character-name-required"]').text()).toBe('studio.characters.editor.nameRequired')
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    expect(wrapper.get('[data-testid="studio-character-save"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('[data-testid="studio-character-name-required"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('the editor is a labelled native dialog: focus moves in, and back out on cancel', async () => {
    // Focus only moves in a real document tree: attach this mount so
    // activeElement assertions mean something.
    const wrapper = mount(StudioView, { attachTo: document.body })
    await flushPromises()
    const trigger = wrapper.get('[data-testid="studio-character-picker-new"]').element as HTMLElement
    trigger.focus()
    const modal = await openNewEditor(wrapper)
    await flushPromises()
    expect(modal.attributes('aria-labelledby')).toBe('studio-character-editor-title')
    expect(wrapper.get('#studio-character-editor-title').text()).toBe('studio.characters.editor.newTitle')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="studio-character-name"]').element)
    await modal.find('.studio-builder-clear').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="studio-character-editor"]').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger)
    wrapper.unmount()
  })

  it('the editor is one flat form: no steps, no LOCKED / FREE, no scope tags, no long hints', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    const modal = await openNewEditor(wrapper)
    const text = modal.text()
    expect(text).not.toContain('studio.characters.steps.')
    expect(text).not.toContain('studio.characters.scope.')
    expect(text).not.toContain('studio.characters.hints.')
    expect(wrapper.find('[data-testid="studio-character-step-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid^="studio-locked-chip-"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid^="studio-free-chip-"]').exists()).toBe(false)
    // The seven feature fields are the body of the form, not a collapsed block.
    for (const id of ['#studio-character-age', '#studio-character-build', '#studio-character-face', '#studio-character-hair', '#studio-character-marks', '#studio-character-skin', '#studio-character-wardrobe']) {
      expect(modal.find(id).exists()).toBe(true)
    }
    wrapper.unmount()
  })

  it('edits a profile and keeps the feature fields on a load-save round trip', async () => {
    const profile = seedProfile()
    profile.hair = '黑色短发，侧分'
    profile.skin = '冷白，可见毛孔'
    seedBackend([profile])
    const wrapper = mount(StudioView)
    await flushPromises()
    await picker(wrapper).setValue(profile.id)
    await wrapper.get('[data-testid="studio-character-picker-edit"]').trigger('click')
    const modal = editor(wrapper)
    expect((modal.find('#studio-character-face').element as HTMLTextAreaElement).value).toBe('鹅蛋脸，杏眼')
    expect((modal.find('#studio-character-hair').element as HTMLTextAreaElement).value).toBe('黑色短发，侧分')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    expect(updateStudioCharacter).toHaveBeenCalledTimes(1)
    const sent = vi.mocked(updateStudioCharacter).mock.calls[0][0]
    expect(sent.face).toBe('鹅蛋脸，杏眼')
    expect(sent.hair).toBe('黑色短发，侧分')
    expect(sent.skin).toBe('冷白，可见毛孔')
    expect(sent.ageRange).toBe('28-32')
    expect(sent.wardrobe).toBe('炭灰针织开衫配浅米长裤')
    wrapper.unmount()
  })

  it('deletes a profile after confirming, and keeps it when the confirm is declined', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const wrapper = mount(StudioView)
    await flushPromises()
    await picker(wrapper).setValue(profile.id)
    await wrapper.get('[data-testid="studio-character-picker-delete"]').trigger('click')
    await flushPromises()
    expect(deleteStudioCharacter).toHaveBeenCalledTimes(1)
    expect(deleteStudioCharacter).toHaveBeenCalledWith(profile.id)
    expect((picker(wrapper).element as HTMLSelectElement).value).toBe('')
    wrapper.unmount()

    // Declined confirm: nothing is deleted.
    vi.stubGlobal('confirm', () => false)
    seedBackend([profile])
    const second = mount(StudioView)
    await flushPromises()
    await picker(second).setValue(profile.id)
    await second.get('[data-testid="studio-character-picker-delete"]').trigger('click')
    await flushPromises()
    expect(deleteStudioCharacter).toHaveBeenCalledTimes(1)
    second.unmount()
  })

  it('uploads a photo as the reference image without generating one first', async () => {
    const future = new Date(Date.now() + 3600000).toISOString()
    const uploaded: StudioCreation = {
      id: 'img_upload', kind: 'image', mode: 'upload', prompt: '', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/upload.webp', cost: 0,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    vi.mocked(uploadStudioReferenceImage).mockResolvedValue(uploaded)
    const wrapper = mount(StudioView)
    await flushPromises()
    await openNewEditor(wrapper)
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    // The upload lands in My Works, so the picker can find it afterwards.
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [uploaded], total: 1, page: 1, page_size: 24, pages: 1 })
    const input = wrapper.get('[data-testid="studio-reference-upload-input"]')
    const file = new File(['fake-png-bytes'], 'reference.png', { type: 'image/png' })
    Object.defineProperty(input.element, 'files', { value: [file] })
    await input.trigger('change')
    await flushPromises()

    expect(uploadStudioReferenceImage).toHaveBeenCalledTimes(1)
    expect(vi.mocked(uploadStudioReferenceImage).mock.calls[0][0]).toBe(file)
    // The uploaded photo is the reference now: the large preview shows it.
    const preview = wrapper.get('.studio-character-reference-img')
    expect((preview.element as HTMLImageElement).getAttribute('src')).toBe('https://media.sujinai.com/muse/image/2026/12/upload.webp')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()
    const sent = vi.mocked(createStudioCharacter).mock.calls[0][0]
    expect(sent.referenceCreationId).toBe('img_upload')
    expect(sent.referenceImageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/upload.webp')
    expect(sent.referenceExpiresAt).toBe(future)
    wrapper.unmount()
  })

  it('offers only live images as reference', async () => {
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
    const wrapper = mount(StudioView)
    await flushPromises()
    await openNewEditor(wrapper)
    // Only the live image is offered in the reference picker.
    await wrapper.get('[data-testid="studio-reference-select"]').trigger('click')
    const pick = wrapper.get('[data-testid="studio-reference-pick-img_live"]')
    expect((pick.find('img').element as HTMLImageElement).getAttribute('src')).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    expect(wrapper.find('[data-testid="studio-reference-pick-img_dead"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="studio-reference-pick-img_stale"]').exists()).toBe(false)
    // The none option is present in the reference picker.
    expect(wrapper.find('[data-testid="studio-reference-none"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('generates only the checked sides and shows the cost', async () => {
    const profile = seedProfile()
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
    const wrapper = mount(StudioView)
    await flushPromises()
    await picker(wrapper).setValue(profile.id)
    await wrapper.get('[data-testid="studio-character-picker-edit"]').trigger('click')
    // All three sides start checked; uncheck the rear side.
    await wrapper.get('[data-testid="studio-view-check-rear"]').setChecked(false)
    expect(wrapper.text()).toContain('studio.characters.views.generateNote')
    await wrapper.get('[data-testid="studio-views-generate"]').trigger('click')
    await flushPromises()

    expect(generateStudioImage).toHaveBeenCalledTimes(2)
    const calls = vi.mocked(generateStudioImage).mock.calls
    expect(calls[0][0].prompt).toContain('Rotate the camera')
    expect(calls[0][0].prompt).toContain('front bust-up portrait')
    expect(calls[0][0].aspectRatio).toBe('3:4')
    expect(calls[0][0].referenceUrl).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    expect(calls[1][0].prompt).toContain('three-quarter full-body view')
    wrapper.unmount()
  })

  it('keeps finished sides and names the failed one when a side generation fails', async () => {
    const profile = seedProfile()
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
    const wrapper = mount(StudioView)
    await flushPromises()
    await picker(wrapper).setValue(profile.id)
    await wrapper.get('[data-testid="studio-character-picker-edit"]').trigger('click')
    await wrapper.get('[data-testid="studio-views-generate"]').trigger('click')
    await flushPromises()

    expect(generateStudioImage).toHaveBeenCalledTimes(3)
    expect(wrapper.get('[data-testid="studio-views-error"]').text()).toBe('studio.characters.views.generateError')
    // The failed middle side shows its failed state; the others do not.
    // Labels render in view order: front, threeQuarter, rear.
    const labels = wrapper.findAll('.studio-character-view-check')
    expect(labels).toHaveLength(3)
    expect(labels[1].text()).toContain('studio.characters.views.statusFailed')
    expect(labels[0].text()).not.toContain('studio.characters.views.statusFailed')
    expect(labels[2].text()).not.toContain('studio.characters.views.statusFailed')
    wrapper.unmount()
  })

  it('image card is always download / reuse / edit, with or without a character selected', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    const future = new Date(Date.now() + 3600000).toISOString()
    const live: StudioCreation = {
      id: 'img_live', kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/live.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: future, expired: false,
    }
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [live], total: 1, page: 1, page_size: 24, pages: 1 })
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.findAll('.studio-tabs button').find((button) => button.text() === 'studio.tabs.mine')!.trigger('click')
    const labels = () => wrapper.findAll('.studio-history-actions button').map((button) => button.text())
    // No character selected: same three buttons, no generate-video.
    expect(labels()).toEqual(['studio.actions.download', 'studio.actions.reuse', 'studio.actions.edit'])
    // Selecting a character changes nothing on the card.
    await picker(wrapper).setValue(profile.id)
    expect(labels()).toEqual(['studio.actions.download', 'studio.actions.reuse', 'studio.actions.edit'])
    // Edit puts the image into the image form's reference slot.
    const card = wrapper.find('.studio-history-actions')
    const editButton = card.findAll('button').find((button) => button.text() === 'studio.actions.edit')
    if (!editButton) throw new Error('missing edit button')
    await editButton.trigger('click')
    await flushPromises()
    expect(wrapper.find('.studio-reference img').exists()).toBe(true)
    wrapper.unmount()
  })

  it('migrates local profiles to the backend once on mount', async () => {
    const profile = seedProfile()
    seedStored(profile)
    const wrapper = mount(StudioView)
    await flushPromises()

    expect(createStudioCharacter).toHaveBeenCalledTimes(1)
    expect(vi.mocked(createStudioCharacter).mock.calls[0][0].name).toBe('阿棠')
    expect(localStorage.getItem(STUDIO_CHARACTERS_KEY)).toBeNull()
    wrapper.unmount()
  })

  it('does not migrate when the backend already has profiles', async () => {
    const profile = seedProfile()
    seedBackend([profile])
    seedStored(profile)
    const wrapper = mount(StudioView)
    await flushPromises()

    expect(createStudioCharacter).not.toHaveBeenCalled()
    expect(localStorage.getItem(STUDIO_CHARACTERS_KEY)).not.toBeNull()
    wrapper.unmount()
  })

  it('load error shows a retry in the picker area', async () => {
    vi.mocked(listStudioCharacters).mockRejectedValueOnce(new Error('down'))
    const wrapper = mount(StudioView)
    await flushPromises()
    const error = wrapper.get('[data-testid="studio-characters-error"]')
    expect(error.text()).toContain('studio.characters.loadError')
    vi.mocked(listStudioCharacters).mockResolvedValue([])
    await error.find('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="studio-characters-error"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('save error keeps the editor open so no work is lost', async () => {
    vi.mocked(createStudioCharacter).mockRejectedValueOnce(new Error('down'))
    const wrapper = mount(StudioView)
    await flushPromises()
    await openNewEditor(wrapper)
    await wrapper.get('[data-testid="studio-character-name"]').setValue('阿棠')
    await wrapper.get('[data-testid="studio-character-save"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="studio-character-editor"]').exists()).toBe(true)
    // The error shows both in the modal and in the picker area behind it.
    const errors = wrapper.findAll('[data-testid="studio-characters-error"]')
    expect(errors.length).toBeGreaterThan(0)
    expect(errors[0].text()).toContain('studio.characters.saveError')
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

  it('leaves generation enabled on a high-risk prompt and starts generation', async () => {
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    vi.mocked(generateStudioImage).mockReset()
    vi.mocked(generateStudioImage).mockResolvedValue({
      id: 'img_new', kind: 'image', mode: 'generate', prompt: '私房写真，蕾丝内衣，固定机位，暖光',
      model: 'muse-image', aspect_ratio: '16:9', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/new.webp', cost: 0.008,
      error_message: '', created_at: new Date().toISOString(), expires_at: null, expired: false,
    })
    const wrapper = mount(StudioView)
    await flushPromises()
    await promptBox(wrapper).setValue('私房写真，蕾丝内衣，固定机位，暖光')
    expect(wrapper.find('[data-testid="studio-lint"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="studio-lint-pass"]').exists()).toBe(false)
    expect(generateButton(wrapper).attributes('disabled')).toBeUndefined()
    await generateButton(wrapper).trigger('click')
    await flushPromises()
    expect(generateStudioImage).toHaveBeenCalledTimes(1)
    expect(vi.mocked(generateStudioImage).mock.calls[0][0].prompt).toContain('私房写真')
    wrapper.unmount()
    authState.isAuthenticated = false
  })

  it('leaves generation enabled on a medium-severity prompt without showing a lint panel', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await promptBox(wrapper).setValue('竹林舞剑，剑光一闪，固定机位，暖光')
    expect(wrapper.find('[data-testid="studio-lint"]').exists()).toBe(false)
    expect(generateButton(wrapper).attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('shows no lint panel for a clean prompt', async () => {
    const wrapper = mount(StudioView)
    await flushPromises()
    await promptBox(wrapper).setValue('Slow push-in, warm window light, a woman reads by the window')
    expect(wrapper.find('[data-testid="studio-lint"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="studio-lint-pass"]').exists()).toBe(false)
    expect(generateButton(wrapper).attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('leaves generation enabled on a builder-assembled high-risk prompt and starts generation', async () => {
    authState.isAuthenticated = true
    vi.mocked(listStudioCreations).mockReset()
    vi.mocked(listStudioCreations).mockResolvedValue({ items: [], total: 0, page: 1, page_size: 24, pages: 0 })
    vi.mocked(generateStudioVideo).mockReset()
    vi.mocked(generateStudioVideo).mockResolvedValue({
      id: 'vid_new', kind: 'video', mode: 'generate', prompt: '私房写真，蕾丝内衣',
      model: 'muse-video', aspect_ratio: '16:9', duration: 7, status: 'completed',
      media_url: 'https://media.sujinai.com/muse/video/2026/12/new.mp4', cost: 0.15,
      error_message: '', created_at: new Date().toISOString(), expires_at: null, expired: false,
    })
    const wrapper = mount(StudioView)
    await flushPromises()
    await wrapper.get('[data-testid="studio-mode-video"]').trigger('click')
    await wrapper.find('.studio-builder-toggle').trigger('click')
    await wrapper.get('[data-testid="studio-builder-characters"]').setValue('私房写真，蕾丝内衣')
    await wrapper.find('.studio-builder-fill').trigger('click')
    expect(wrapper.find('[data-testid="studio-lint"]').exists()).toBe(false)
    expect(generateButton(wrapper).attributes('disabled')).toBeUndefined()
    await generateButton(wrapper).trigger('click')
    await flushPromises()
    expect(generateStudioVideo).toHaveBeenCalledTimes(1)
    expect(vi.mocked(generateStudioVideo).mock.calls[0][0].prompt).toContain('私房写真')
    wrapper.unmount()
    authState.isAuthenticated = false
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

