import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import ProfileBalanceNotifyCard from '../ProfileBalanceNotifyCard.vue'

const { updateProfile, showError } = vi.hoisted(() => ({
  updateProfile: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api', () => ({
  userAPI: { updateProfile }
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: null }) }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess: vi.fn(), showError })
}))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) => (
      params?.email ? `${key}:${String(params.email)}` : key
    )
  })
}))

enableAutoUnmount(afterEach)

const button = (wrapper: ReturnType<typeof mount>, text: string) =>
  wrapper.findAll('button').find(item => item.text() === text)!

describe('ProfileBalanceNotifyCard', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    updateProfile.mockResolvedValue({})
    showError.mockReset()
  })

  it('shows only the registered account email and does not offer extra addresses', () => {
    const wrapper = mount(ProfileBalanceNotifyCard, {
      props: { enabled: true, threshold: 5, userEmail: 'owner@example.com' }
    })

    expect(wrapper.find('input[type="email"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('profile.balanceNotify.accountEmail:owner@example.com')
    expect(wrapper.text()).not.toContain('profile.balanceNotify.extraEmails')
    expect(wrapper.text()).not.toContain('common.add')
    expect(wrapper.text()).not.toContain('profile.balanceNotify.verify')
    expect(wrapper.text()).not.toContain('profile.balanceNotify.removeEmail')
  })

  it('keeps reminders off until the user turns them on', async () => {
    const wrapper = mount(ProfileBalanceNotifyCard, {
      props: { enabled: false, threshold: null, userEmail: 'owner@example.com' }
    })

    expect((wrapper.get('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
    expect(updateProfile).not.toHaveBeenCalled()

    await wrapper.get('input[type="checkbox"]').setValue(true)
    await flushPromises()
    expect(updateProfile).toHaveBeenCalledWith({
      balance_notify_enabled: true,
      balance_notify_threshold: 1
    })
    expect(showError).not.toHaveBeenCalled()
  })

  it('suggests $1 and saves that threshold when enabling with an empty amount', async () => {
    const wrapper = mount(ProfileBalanceNotifyCard, {
      props: { enabled: false, threshold: null, userEmail: 'owner@example.com' }
    })
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await flushPromises()
    expect(updateProfile).toHaveBeenCalledWith({
      balance_notify_enabled: true,
      balance_notify_threshold: 1
    })
    expect(showError).not.toHaveBeenCalled()
  })

  it('does not save a zero threshold', async () => {
    const wrapper = mount(ProfileBalanceNotifyCard, {
      props: { enabled: true, threshold: 0, userEmail: 'owner@example.com' }
    })
    await button(wrapper, 'common.save').trigger('click')
    await flushPromises()
    expect(updateProfile).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('profile.balanceNotify.thresholdRequired')
  })
})
