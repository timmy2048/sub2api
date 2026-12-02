import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showWarning: vi.fn(),
    showInfo: vi.fn(),
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    isSimpleMode: true,
  }),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      create: vi.fn(),
      update: vi.fn(),
      probeUpstreamBilling: vi.fn(),
      previewUpstreamGroup: vi.fn(),
      syncUpstreamModels: vi.fn(),
      checkMixedChannelRisk: vi.fn().mockResolvedValue({ has_risk: false }),
      importCodexSession: vi.fn(),
      createOpenAICodexPAT: vi.fn(),
      getOpenCodeGoUsage: vi.fn().mockResolvedValue(null),
    },
    settings: {
      getWebSearchEmulationConfig: vi.fn().mockResolvedValue({ enabled: false, providers: [] }),
      getSettings: vi.fn().mockResolvedValue({}),
    },
    tlsFingerprintProfiles: {
      list: vi.fn().mockResolvedValue([]),
    },
    proxies: {
      testProxy: vi.fn(),
    },
  },
}))

vi.mock('@/api/admin/accounts', () => ({
  getAntigravityDefaultModelMapping: vi.fn().mockResolvedValue([]),
}))

import CreateAccountModal from '../CreateAccountModal.vue'
import EditAccountModal from '../EditAccountModal.vue'
import ProxySelector from '@/components/common/ProxySelector.vue'

const i18n = createI18n({
  legacy: false,
  locale: 'zh',
  fallbackLocale: 'en',
  messages: { zh, en },
})

const BaseDialogStub = defineComponent({
  name: 'BaseDialog',
  props: { show: { type: Boolean, default: false } },
  emits: ['close'],
  template: '<div v-if="show" data-testid="account-dialog"><slot /><slot name="footer" /></div>',
})

const IconStub = defineComponent({
  name: 'Icon',
  props: { name: String, size: String },
  template: '<span class="icon-stub" />',
})

const GroupSelectorStub = defineComponent({
  name: 'GroupSelector',
  props: { modelValue: { type: Array, default: () => [] }, platform: String },
  template: '<div data-testid="group-selector" />',
})

const ModelWhitelistSelectorStub = defineComponent({
  name: 'ModelWhitelistSelector',
  template: '<div data-testid="model-whitelist-selector" />',
})

const stubs = {
  BaseDialog: BaseDialogStub,
  OAuthAuthorizationFlow: true,
  ConfirmDialog: true,
  Select: true,
  Icon: IconStub,
  GroupSelector: GroupSelectorStub,
  QuotaLimitCard: true,
  ModelWhitelistSelector: ModelWhitelistSelectorStub,
}

function mountCreate() {
  const errors: unknown[] = []
  const wrapper = mount(CreateAccountModal, {
    props: { show: true, proxies: [], groups: [] },
    global: {
      plugins: [i18n],
      config: {
        errorHandler: (err) => {
          errors.push(err)
        },
      },
      stubs,
    },
  })
  return { wrapper, errors }
}

describe('CreateAccountModal Meta Muse', () => {
  it('stays open, selects muse, and shows the cookie and proxy fields', async () => {
    const { wrapper, errors } = mountCreate()
    expect(wrapper.find('form#create-account-form').exists()).toBe(true)

    await wrapper.get('[data-testid="platform-button-meta"]').trigger('click')
    await flushPromises()

    const renderedErrors = errors.map((err) => (err instanceof Error ? err.message : String(err)))
    expect(renderedErrors).toEqual([])
    expect(wrapper.emitted('close')).toBeFalsy()
    expect(wrapper.find('[data-testid="account-dialog"]').exists()).toBe(true)
    expect(wrapper.find('form#create-account-form').exists()).toBe(true)

    const state = wrapper.vm as unknown as { form: { platform: string; type: string } }
    expect(state.form.platform).toBe('meta')
    expect(state.form.type).toBe('muse')

    const session = wrapper.get('[data-testid="muse-session-input"]')
    expect(session.attributes('placeholder')).toContain('{cookies, expires}')
    expect(session.attributes('placeholder')).toContain('Cookie-Editor')
    expect(session.attributes('placeholder')).toContain('hatch_sess')
    const cookieEditor = '[{"name":"hatch_sess","value":"abc","expirationDate":1809095377.456}]'
    await session.setValue(cookieEditor)
    expect((session.element as HTMLTextAreaElement).value).toBe(cookieEditor)
    expect(wrapper.text()).toContain('Muse Cookie / 会话')
    expect(wrapper.findComponent(ProxySelector).exists()).toBe(true)
    expect(wrapper.text()).toContain('代理')
    expect(wrapper.find('input[type="password"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('API Key *')
    expect(wrapper.find('[data-testid="model-whitelist-selector"]').exists()).toBe(false)
  })
})

describe('EditAccountModal Meta Muse', () => {
  it('keeps the dialog open and renders the Muse cookie field', async () => {
    const errors: unknown[] = []
    const wrapper = mount(EditAccountModal, {
      props: {
        show: true,
        proxies: [],
        groups: [],
        account: {
          id: 9,
          name: 'Muse cookie',
          notes: '',
          platform: 'meta',
          type: 'muse',
          credentials: {},
          extra: { muse_weekly_used_percent: 12 },
          proxy_id: null,
          concurrency: 1,
          priority: 1,
          rate_multiplier: 1,
          status: 'active',
          group_ids: [],
          expires_at: null,
          auto_pause_on_expired: false,
        },
      },
      global: {
        plugins: [i18n],
        config: {
          errorHandler: (err) => {
            errors.push(err)
          },
        },
        stubs,
      },
    })
    await flushPromises()

    const renderedErrors = errors.map((err) => (err instanceof Error ? err.message : String(err)))
    expect(renderedErrors).toEqual([])
    expect(wrapper.emitted('close')).toBeFalsy()
    expect(wrapper.find('[data-testid="account-dialog"]').exists()).toBe(true)
    const session = wrapper.get('[data-testid="muse-session-input"]')
    expect(session.attributes('placeholder')).toContain('{cookies, expires}')
    expect(session.attributes('placeholder')).toContain('Cookie-Editor')
    const cookieEditor = '[{"name":"hatch_sess","value":"abc"}]'
    await session.setValue(cookieEditor)
    expect((session.element as HTMLTextAreaElement).value).toBe(cookieEditor)
    expect(wrapper.text()).toContain('每周额度')
    expect(wrapper.findComponent(ProxySelector).exists()).toBe(true)
  })
})
