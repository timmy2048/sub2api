import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ModelPlazaContent from '../ModelPlazaContent.vue'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isAuthenticated: false })
}))

function plazaGroup(overrides: Partial<ModelPlazaGroup>): ModelPlazaGroup {
  return {
    id: 1,
    name: '全模型',
    description: '',
    platform: 'openai',
    subscription_type: 'standard',
    rate_multiplier: 1,
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    long_context_pricing_enabled: true,
    models: [
      {
        name: 'gpt-5.6',
        platform: 'openai',
        pricing: null,
        official_pricing: null
      }
    ],
    ...overrides
  }
}

function response(): ModelPlazaResponse {
  return {
    description: '',
    groups: [
      plazaGroup({ id: 1, name: '全模型', platform: 'openai', rate_multiplier: 1 }),
      plazaGroup({
        id: 2,
        name: '半价',
        platform: 'anthropic',
        rate_multiplier: 0.5,
        models: [
          {
            name: 'claude-sonnet',
            platform: 'anthropic',
            pricing: null,
            official_pricing: null
          }
        ]
      })
    ]
  }
}

describe('ModelPlazaContent', () => {
  function mountContent() {
    return mount(ModelPlazaContent, {
      props: { response: response(), loading: false },
      global: {
        stubs: {
          PlazaGroupSection: {
            props: ['group'],
            template: '<section class="plaza-group">{{ group.name }}</section>'
          }
        }
      }
    })
  }

  it('不同倍率的分组都展示,页面上没有倍率筛选', () => {
    const wrapper = mountContent()
    const names = wrapper.findAll('.plaza-group').map((node) => node.text())
    expect(names).toEqual(['半价', '全模型'])
    expect(wrapper.text()).not.toContain('modelPlaza.filters.rateLabel')
    expect(wrapper.text()).not.toContain('1x')
    expect(wrapper.text()).not.toContain('0.5x')
    wrapper.unmount()
  })

  it('模型搜索仍能筛掉未命中的分组', async () => {
    const wrapper = mountContent()
    await wrapper.get('input').setValue('claude')
    expect(wrapper.findAll('.plaza-group').map((node) => node.text())).toEqual(['半价'])
    wrapper.unmount()
  })
})
