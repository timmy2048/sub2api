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
