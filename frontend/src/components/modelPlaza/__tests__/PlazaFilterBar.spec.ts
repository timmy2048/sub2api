import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PlazaFilterBar from '../PlazaFilterBar.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

function mountBar(overrides: { rate?: number | 'all'; search?: string } = {}) {
  return mount(PlazaFilterBar, {
    props: {
      platforms: ['anthropic', 'openai'],
      groups: [
        { id: 1, name: '全模型', platform: 'openai', rate: 1 },
        { id: 2, name: '半价', platform: 'anthropic', rate: 0.5 }
      ],
      rates: [0.5, 1],
      platform: 'all',
      groupId: 'all',
      rate: overrides.rate ?? 'all',
      search: overrides.search ?? ''
    }
  })
}

describe('PlazaFilterBar', () => {
  it('隐藏倍率筛选行,平台、分组和搜索仍对齐', () => {
    const wrapper = mountBar({ rate: 1 })
    const rows = wrapper.element.children
    expect(rows).toHaveLength(3)
    expect(wrapper.text()).not.toContain('modelPlaza.filters.rateLabel')
    expect(wrapper.text()).not.toContain('1x')
    expect(wrapper.text()).not.toContain('0.5x')

    const labels = [...rows].map((row) => row.querySelector('span')?.className ?? '')
    expect(labels.every((className) => className.includes('w-10'))).toBe(true)
    expect(wrapper.text()).toContain('modelPlaza.filters.platformLabel')
    expect(wrapper.text()).toContain('modelPlaza.filters.groupLabel')
    expect(wrapper.text()).toContain('modelPlaza.filters.modelLabel')
    expect(wrapper.text()).toContain('全模型')
    expect(wrapper.text()).toContain('半价')
    wrapper.unmount()
  })

  it('平台、分组和搜索仍可操作', async () => {
    const wrapper = mountBar({ search: 'claude' })
    const buttons = wrapper.findAll('button')
    await buttons.find((button) => button.text() === 'openai')!.trigger('click')
    await buttons.find((button) => button.text() === '全模型')!.trigger('click')
    await wrapper.get('input').setValue('gpt')

    expect(wrapper.emitted('update:platform')).toEqual([['openai']])
    expect(wrapper.emitted('update:groupId')).toEqual([[1]])
    expect(wrapper.emitted('update:search')).toEqual([['gpt']])
    expect(wrapper.emitted('update:rate')).toBeUndefined()

    await wrapper.get('.relative button').trigger('click')
    expect(wrapper.emitted('update:search')?.at(-1)).toEqual([''])
    wrapper.unmount()
  })
})
