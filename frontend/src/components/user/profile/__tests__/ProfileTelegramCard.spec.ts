import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { getTelegramBindingMock, createTelegramBindCodeMock, showErrorMock } = vi.hoisted(() => ({
  getTelegramBindingMock: vi.fn(),
  createTelegramBindCodeMock: vi.fn(),
  showErrorMock: vi.fn()
}))

vi.mock('@/api/user', () => ({
  userAPI: {
    getTelegramBinding: getTelegramBindingMock,
    createTelegramBindCode: createTelegramBindCodeMock
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: showErrorMock
  })
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params?.time ? `${key} ${params.time}` : params?.username ? `${key} ${params.username}` : params?.id ? `${key} ${params.id}` : key
    })
  }
})

import ProfileTelegramCard from '@/components/user/profile/ProfileTelegramCard.vue'

const code = 'ab'.repeat(16)
const deepLink = `https://t.me/sujinai_bot?start=${code}`

describe('ProfileTelegramCard', () => {
  beforeEach(() => {
    getTelegramBindingMock.mockReset()
    createTelegramBindCodeMock.mockReset()
    showErrorMock.mockReset()
  })

  it('shows a link code, its expiry, and the Telegram start link when the account is not linked', async () => {
    getTelegramBindingMock.mockResolvedValue({
      bound: false,
      telegram_user_id: 0,
      telegram_username: ''
    })
    createTelegramBindCodeMock.mockResolvedValue({
      code,
      expires_at: '2026-11-29T22:20:00Z',
      deep_link: deepLink,
      bot_username: 'sujinai_bot'
    })

    const wrapper = mount(ProfileTelegramCard)
    await flushPromises()

    expect(wrapper.get('[data-testid="profile-telegram-status"]').text()).toContain('profile.telegram.notLinked')
    expect(wrapper.text()).not.toContain('unbind')
    expect(wrapper.find('[data-testid="profile-telegram-ticket"]').exists()).toBe(false)

    await wrapper.get('[data-testid="profile-telegram-create"]').trigger('click')
    await flushPromises()

    expect(createTelegramBindCodeMock).toHaveBeenCalledOnce()
    expect(wrapper.get('[data-testid="profile-telegram-code"]').text()).toBe(code)
    expect(wrapper.text()).toContain('profile.telegram.expires')
    const link = wrapper.get('[data-testid="profile-telegram-link"]')
    expect(link.attributes('href')).toBe(deepLink)
    expect(link.text()).toBe(deepLink)
    expect(wrapper.find('button').text()).not.toMatch(/unlink|unbind/i)
  })

  it('shows an existing Telegram link and does not offer a code or an unlink action', async () => {
    getTelegramBindingMock.mockResolvedValue({
      bound: true,
      telegram_user_id: 42,
      telegram_username: 'alice'
    })

    const wrapper = mount(ProfileTelegramCard)
    await flushPromises()

    expect(wrapper.get('[data-testid="profile-telegram-status"]').text()).toContain('profile.telegram.linked')
    expect(wrapper.text()).toContain('profile.telegram.linkedAs alice')
    expect(wrapper.find('[data-testid="profile-telegram-create"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="profile-telegram-ticket"]').exists()).toBe(false)
    expect(wrapper.text().toLowerCase()).not.toContain('unlink')
    expect(createTelegramBindCodeMock).not.toHaveBeenCalled()
  })
})
