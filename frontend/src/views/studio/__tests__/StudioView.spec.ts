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

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isAuthenticated: false }),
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
    expect(frame.attributes('style')).toContain('aspect-ratio: 1 / 1')
    expect(frame.find('.studio-stage-copy').text()).toBe('studio.canvas.empty')
    const ratios = wrapper.findAll('.studio-ratios button')
    await ratios[2].trigger('click') // 9:16
    expect(frame.attributes('style')).toContain('aspect-ratio: 9 / 16')
    await ratios[1].trigger('click') // 16:9
    expect(frame.attributes('style')).toContain('aspect-ratio: 16 / 9')
  })
})
