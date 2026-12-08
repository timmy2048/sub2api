import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { createPinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AvailableChannelsTable from '../AvailableChannelsTable.vue'
import type { UserAvailableChannel } from '@/api/channels'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

const componentPath = resolve(dirname(fileURLToPath(import.meta.url)), '../AvailableChannelsTable.vue')
const componentSource = readFileSync(componentPath, 'utf8')

describe('AvailableChannelsTable scroll integration', () => {
  // #4555：根元素必须是 TablePageLayout 滚动链约定的 .table-wrapper，
  // 否则内容超出视口高度时被外层 overflow-hidden 裁剪且没有滚动条。
  it('mounts the table on the .table-wrapper scroll hook', () => {
    expect(componentSource).toMatch(/<div class="table-wrapper">\s*<table/)
  })

  it('does not clip content with its own overflow-hidden card wrapper', () => {
    expect(componentSource).not.toMatch(/<div class="card overflow-hidden">/)
  })
})

const rows: UserAvailableChannel[] = [
  {
    name: 'Primary channel',
    description: 'Fast and reliable access',
    platforms: [
      {
        platform: 'anthropic',
        available: true,
        groups: [
          {
            id: 1,
            name: 'Exclusive Pro',
            platform: 'anthropic',
            subscription_type: 'standard',
            rate_multiplier: 1.2,
            peak_rate_enabled: true,
            peak_start: '08:00',
            peak_end: '10:00',
            peak_rate_multiplier: 1.5,
            is_exclusive: true,
          },
          {
            id: 2,
            name: 'Public',
            platform: 'anthropic',
            subscription_type: 'standard',
            rate_multiplier: 1,
            peak_rate_enabled: false,
            peak_start: '',
            peak_end: '',
            peak_rate_multiplier: 1,
            is_exclusive: false,
          },
        ],
        supported_models: [{ name: 'claude-test', platform: 'anthropic', pricing: null }],
      },
    ],
  },
]

const baseProps = {
  columns: {
    name: 'Model Group',
    description: 'Description',
    platform: 'Platform',
    status: 'Status',
    supportedModels: 'Models and pricing',
  },
  rows,
  loading: false,
  pricingKeyPrefix: 'availableChannels.pricing',
  noPricingLabel: 'No pricing',
  noModelsLabel: 'No models',
  emptyLabel: 'No channels',
}

function mountTable(props = {}) {
  return mount(AvailableChannelsTable, {
    props: { ...baseProps, ...props },
    global: {
      plugins: [createPinia()],
      stubs: {
        Icon: { props: ['name'], template: '<i :data-icon="name" />' },
        PlatformIcon: { template: '<i data-platform-icon />' },
        GroupBadge: {
          props: ['name', 'rateMultiplier', 'userRateMultiplier'],
          template:
            '<span data-group-badge>{{ name }}:{{ rateMultiplier }}:{{ userRateMultiplier }}</span>',
        },
        SupportedModelChip: {
          props: ['model', 'noPricingLabel'],
          template: '<span data-model-chip>{{ model.name }}:{{ noPricingLabel }}</span>',
        },
      },
    },
  })
}

describe('AvailableChannelsTable responsive surfaces', () => {
  it('keeps the five-column table as the desktop-only surface', () => {
    const wrapper = mountTable()
    const desktop = wrapper.get('[data-testid="desktop-channels"]')

    // TablePageLayout has a more-specific `display: table` rule for descendants,
    // so these display utilities must remain important at both breakpoints.
    expect(desktop.classes()).toContain('!hidden')
    expect(desktop.classes()).toContain('lg:!table')
    // 列顺序：模型组、描述、平台、状态、支持的模型；分组列已整个拿掉。
    expect(desktop.findAll('thead th')).toHaveLength(5)
    const headers = desktop.findAll('thead th').map((th) => th.text())
    expect(headers).toEqual(['Model Group', 'Description', 'Platform', 'Status', 'Models and pricing'])
    // 表头全部在各自列内水平居中，与正文中心对齐。
    expect(desktop.findAll('thead th').every((th) => th.classes().includes('!text-center'))).toBe(true)
    expect(desktop.text()).toContain('Primary channel')
    expect(desktop.text()).toContain('Fast and reliable access')
    expect(desktop.findAll('[data-group-badge]')).toHaveLength(0)
    // 分组列表头与徽章都已拿掉。
    expect(desktop.text()).not.toContain('Groups and rates')
    expect(desktop.text()).not.toContain('availableChannels.public')
    expect(desktop.get('[data-model-chip]').text()).toContain('claude-test:No pricing')
    // 状态单独成列：可用标记在状态列，不再跟平台徽章同行。
    expect(desktop.text()).toContain('availableChannels.status.available')
  })

  it('hides the description column when no displayed channel has a description', () => {
    const wrapper = mountTable({
      rows: [
        {
          name: 'Plain channel',
          description: '',
          platforms: [
            { platform: 'openai', available: false, groups: [], supported_models: [] },
            { platform: 'meta', available: true, groups: [], supported_models: [] },
          ],
        },
      ],
    })
    const desktop = wrapper.get('[data-testid="desktop-channels"]')

    // 列顺序：模型组、平台、状态、支持的模型。
    expect(desktop.findAll('thead th')).toHaveLength(4)
    const headers = desktop.findAll('thead th').map((th) => th.text())
    expect(headers).toEqual(['Model Group', 'Platform', 'Status', 'Models and pricing'])
    // 无描述列时四个表头同样全部居中。
    expect(desktop.findAll('thead th').every((th) => th.classes().includes('!text-center'))).toBe(true)
    expect(desktop.text()).not.toContain('Description')
    expect(desktop.text()).toContain('Plain channel')
    // 状态列同时展示可用与不可用两种值。
    expect(desktop.text()).toContain('availableChannels.status.available')
    expect(desktop.text()).toContain('availableChannels.status.unavailable')
  })

  it('renders a mobile-only readable surface with status and model pricing chips', () => {
    const wrapper = mountTable()
    const mobile = wrapper.get('[data-testid="mobile-channels"]')

    expect(mobile.classes()).toContain('lg:hidden')
    expect(mobile.classes()).toContain('overflow-x-hidden')
    expect(mobile.text()).toContain('Primary channel')
    expect(mobile.text()).toContain('Fast and reliable access')
    // 分组列已整个拿掉：没有分组徽章、没有「专属」/「公开」标签。
    expect(mobile.findAll('[data-group-badge]')).toHaveLength(0)
    expect(mobile.text()).not.toContain('Groups and rates')
    expect(mobile.text()).not.toContain('availableChannels.exclusive')
    expect(mobile.text()).not.toContain('availableChannels.public')
    expect(mobile.text()).toContain('Models and pricing')
    // 状态单独一项，值与桌面端一致。
    expect(mobile.text()).toContain('Status')
    expect(mobile.text()).toContain('availableChannels.status.available')
    expect(mobile.get('[data-model-chip]').text()).toBe('claude-test:No pricing')
    expect(mobile.findAll('.max-w-full')).not.toHaveLength(0)
  })

  it('keeps the mobile placeholders when a platform has no groups or models', () => {
    const wrapper = mountTable({
      rows: [
        {
          name: 'Fallback channel',
          description: '',
          platforms: [{ platform: 'openai', available: false, groups: [], supported_models: [] }],
        },
      ],
    })
    const mobile = wrapper.get('[data-testid="mobile-channels"]')

    expect(mobile.text()).toContain('Fallback channel')
    expect(mobile.text()).toContain('openai')
    expect(mobile.text()).toContain('No models')
    // 描述为空时不显示描述段落；状态单独一项，显示不可用标记。
    expect(mobile.find('header p').exists()).toBe(false)
    expect(mobile.findAll('dd')[0].text()).toContain('availableChannels.status.unavailable')
  })

  it('provides loading and empty states on both responsive surfaces', async () => {
    const wrapper = mountTable({ loading: true, rows: [] })

    expect(wrapper.get('[data-testid="desktop-channels"] [data-icon="refresh"]')).toBeTruthy()
    expect(wrapper.get('[data-testid="mobile-loading"] [data-icon="refresh"]')).toBeTruthy()

    await wrapper.setProps({ loading: false })

    expect(wrapper.get('[data-testid="desktop-channels"]').text()).toContain('No channels')
    expect(wrapper.get('[data-testid="mobile-empty"]').text()).toContain('No channels')
  })
})
