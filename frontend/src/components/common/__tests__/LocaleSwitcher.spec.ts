import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import LocaleSwitcher from '../LocaleSwitcher.vue'

const { setLocale, routePath } = vi.hoisted(() => ({
  setLocale: vi.fn(),
  routePath: { value: '/login' }
}))

vi.mock('@/i18n', () => ({
  setLocale,
  isLocaleCode: (value: string) => value === 'en' || value === 'zh' || value === 'zh-Hant',
  availableLocales: [
    { code: 'zh', name: '简体中文' },
    { code: 'zh-Hant', name: '繁體中文' },
    { code: 'en', name: 'English' }
  ]
}))

vi.mock('@/i18n/preference', () => ({
  localeSwitchHref: (path: string, code: string) => {
    if (path !== '/' && path !== '/zh' && path !== '/zh-hant' && path !== '/en') return null
    const target = code === 'zh-Hant' ? '/zh-hant/' : code === 'en' ? '/en/' : '/'
    return path.replace(/\/$/, '') === target.replace(/\/$/, '') ? null : target
  }
}))

vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' } }) }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: routePath.value })
}))

const reload = vi.fn()
const assign = vi.fn()

const mountSwitcher = () =>
  mount(LocaleSwitcher, {
    global: {
      stubs: {
        Icon: true,
        // Render the slot immediately so jsdom does not wait for a CSS transition to end.
        Transition: { template: '<div><slot /></div>' }
      }
    }
  })

const choose = async (wrapper: ReturnType<typeof mountSwitcher>, name: string) => {
  await wrapper.get('button').trigger('click')
  const option = wrapper.findAll('button').find((button) => button.text().includes(name))
  await option!.trigger('click')
  await flushPromises()
}

describe('LocaleSwitcher', () => {
  beforeEach(() => {
    routePath.value = '/login'
    setLocale.mockReset().mockResolvedValue(undefined)
    reload.mockReset()
    assign.mockReset()
    vi.stubGlobal('location', { ...window.location, reload, assign, origin: 'https://sujinai.com', search: '', hash: '' })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('shows a compact globe button and full names only in the menu', async () => {
    const wrapper = mountSwitcher()
    const trigger = wrapper.get('button')
    const shortLabel = wrapper.get('[data-testid="locale-short-label"]')

    expect(trigger.attributes('aria-label')).toBe('简体中文')
    expect(shortLabel.text()).toBe('简')
    expect(shortLabel.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:inline']))
    expect(wrapper.findAll('[role="option"]')).toHaveLength(0)
    expect(wrapper.text()).not.toMatch(/🇺🇸|🇨🇳|🇹🇼|🇭🇰/)

    await trigger.trigger('click')
    const options = wrapper.findAll('[role="option"]')
    expect(options.map((option) => option.text())).toEqual(
      expect.arrayContaining([expect.stringContaining('简体中文'), expect.stringContaining('繁體中文'), expect.stringContaining('English')])
    )
    expect(options.find((option) => option.attributes('aria-selected') === 'true')?.text()).toContain(
      '简体中文'
    )
  })

  it('closes the menu on Escape and on an outside click', async () => {
    const wrapper = mountSwitcher()
    await wrapper.get('button').trigger('click')
    expect(wrapper.find('[role="listbox"]').exists()).toBe(true)

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)

    await wrapper.get('button').trigger('click')
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)
  })

  // 分组名称等内容由后端按请求语言返回，已加载的数据要靠整页刷新换成新语言
  it('reloads an unprefixed app page after switching language', async () => {
    const wrapper = mountSwitcher()

    await choose(wrapper, 'English')

    expect(setLocale).toHaveBeenCalledWith('en')
    expect(reload).toHaveBeenCalledTimes(1)
    expect(assign).not.toHaveBeenCalled()
    expect(setLocale.mock.invocationCallOrder[0]).toBeLessThan(reload.mock.invocationCallOrder[0])
  })

  it('does nothing when the current language is chosen again', async () => {
    const wrapper = mountSwitcher()

    await choose(wrapper, '简体中文')

    expect(setLocale).not.toHaveBeenCalled()
    expect(reload).not.toHaveBeenCalled()
  })

  it('moves a public language page to the canonical path instead of keeping the prefix', async () => {
    routePath.value = '/zh-hant'
    const wrapper = mountSwitcher()

    await choose(wrapper, 'English')

    expect(setLocale).toHaveBeenCalledWith('en')
    expect(assign).toHaveBeenCalledWith('https://sujinai.com/en/')
    expect(reload).not.toHaveBeenCalled()
  })
})
