import { createI18n } from 'vue-i18n'
import {
  type LocaleCode,
  htmlLang,
  isLocaleCode,
  persistLocalePreference,
  readLanguageEnvironment,
  resolveNavigationLocale
} from './preference'

export type { LocaleCode } from './preference'
export {
  LEGACY_LOCALE_COOKIE_NAME,
  LOCALE_COOKIE_NAME,
  LOCALE_STORAGE_KEY,
  canonicalLocale,
  detectLocale,
  explicitPublicLocale,
  htmlLang,
  intlDateLocale,
  isChineseLocale,
  isLocaleCode,
  isMarketingPath,
  localeSwitchHref,
  persistLocalePreference,
  publicPathForLocale,
  readLanguageEnvironment,
  resolveNavigationLocale
} from './preference'

type LocaleMessages = Record<string, any>

const DEFAULT_LOCALE: LocaleCode = 'en'

const localeLoaders: Record<LocaleCode, () => Promise<{ default: LocaleMessages }>> = {
  en: () => import('./locales/en'),
  zh: () => import('./locales/zh'),
  'zh-Hant': () => import('./locales/zh-Hant')
}

function initialLocale(): LocaleCode {
  if (typeof window === 'undefined') return DEFAULT_LOCALE
  return resolveNavigationLocale(window.location.pathname, readLanguageEnvironment()).locale
}

export const i18n = createI18n({
  legacy: false,
  locale: initialLocale(),
  fallbackLocale: DEFAULT_LOCALE,
  messages: {},
  // 禁用 HTML 消息警告 - 引导步骤使用富文本内容（driver.js 支持 HTML）
  // 这些内容是内部定义的，不存在 XSS 风险
  warnHtmlMessage: false
})

const loadedLocales = new Set<LocaleCode>()

export async function loadLocaleMessages(locale: LocaleCode): Promise<void> {
  if (loadedLocales.has(locale)) {
    return
  }

  const loader = localeLoaders[locale]
  const module = await loader()
  i18n.global.setLocaleMessage(locale, module.default)
  loadedLocales.add(locale)
}

export async function applyLocale(
  locale: string,
  options?: { persist?: boolean }
): Promise<void> {
  if (!isLocaleCode(locale)) {
    return
  }

  await loadLocaleMessages(locale)
  i18n.global.locale.value = locale
  document.documentElement.setAttribute('lang', htmlLang(locale))
  if (options?.persist) {
    persistLocalePreference(locale)
  }
}

export async function initI18n(): Promise<void> {
  const decision = resolveNavigationLocale(window.location.pathname, readLanguageEnvironment())
  if (decision.redirectTo) {
    const target = new URL(decision.redirectTo, window.location.origin)
    target.search = window.location.search
    target.hash = window.location.hash
    window.location.replace(target.toString())
    return new Promise(() => {})
  }
  await applyLocale(decision.locale, { persist: decision.persist })
}

export async function setLocale(locale: string): Promise<void> {
  await applyLocale(locale, { persist: true })

  // 同步更新浏览器页签标题，使其跟随语言切换
  const { resolveRouteDocumentTitle } = await import('@/router/title')
  const { default: router } = await import('@/router')
  const { useAppStore } = await import('@/stores/app')
  const { useAuthStore } = await import('@/stores/auth')
  const { useAdminSettingsStore } = await import('@/stores/adminSettings')
  const route = router.currentRoute.value
  const appStore = useAppStore()
  const authStore = useAuthStore()
  const adminSettingsStore = useAdminSettingsStore()
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : [])
  ]
  document.title = resolveRouteDocumentTitle(route, appStore.siteName, customMenuItems)
}

export function getLocale(): LocaleCode {
  const current = i18n.global.locale.value
  return isLocaleCode(current) ? current : DEFAULT_LOCALE
}

export const availableLocales = [
  { code: 'zh', name: '简体中文' },
  { code: 'zh-Hant', name: '繁體中文' },
  { code: 'en', name: 'English' }
] as const

export default i18n
