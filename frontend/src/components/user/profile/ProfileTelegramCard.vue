<template>
  <div class="card" data-testid="profile-telegram-card">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-medium text-gray-900 dark:text-white">
        {{ t('profile.telegram.title') }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('profile.telegram.description') }}
      </p>
    </div>

    <div class="px-6 py-6">
      <div v-if="loading" class="flex items-center justify-center py-8">
        <div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-500"></div>
      </div>

      <p v-else-if="unavailable" class="text-sm text-gray-600 dark:text-gray-300">
        {{ t('profile.telegram.unavailable') }}
      </p>

      <div v-else-if="binding?.bound" class="space-y-2">
        <span class="badge badge-success" data-testid="profile-telegram-status">
          {{ t('profile.telegram.linked') }}
        </span>
        <p class="text-sm text-gray-700 dark:text-gray-200">
          {{ linkedLabel }}
        </p>
      </div>

      <div v-else class="space-y-4">
        <span class="badge badge-gray" data-testid="profile-telegram-status">
          {{ t('profile.telegram.notLinked') }}
        </span>
        <p class="text-sm text-gray-600 dark:text-gray-300">
          {{ t('profile.telegram.hint') }}
        </p>
        <button
          type="button"
          class="btn btn-primary"
          data-testid="profile-telegram-create"
          :disabled="creating"
          @click="createCode"
        >
          {{ creating ? t('profile.telegram.creating') : t('profile.telegram.createCode') }}
        </button>

        <div
          v-if="ticket"
          class="space-y-3 rounded-lg bg-gray-50 p-4 dark:bg-dark-700"
          data-testid="profile-telegram-ticket"
        >
          <div>
            <p class="text-xs font-medium uppercase tracking-wide text-gray-500 dark:text-gray-400">
              {{ t('profile.telegram.codeLabel') }}
            </p>
            <p
              class="mt-1 break-all font-mono text-sm text-gray-900 dark:text-white"
              data-testid="profile-telegram-code"
            >
              {{ ticket.code }}
            </p>
          </div>
          <p class="text-sm text-gray-600 dark:text-gray-300">
            <time :datetime="ticket.expires_at">{{ expiryLabel }}</time>
          </p>
          <a
            class="break-all text-sm font-medium text-primary-600 hover:text-primary-700 dark:text-primary-400"
            data-testid="profile-telegram-link"
            :href="ticket.deep_link"
            target="_blank"
            rel="noopener noreferrer"
          >
            {{ ticket.deep_link }}
          </a>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { userAPI, type TelegramBindCode, type TelegramBindingStatus } from '@/api/user'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(true)
const creating = ref(false)
const unavailable = ref(false)
const binding = ref<TelegramBindingStatus | null>(null)
const ticket = ref<TelegramBindCode | null>(null)

const linkedLabel = computed(() => {
  const status = binding.value
  if (!status?.bound) {
    return ''
  }
  const username = status.telegram_username.trim().replace(/^@/, '')
  if (username) {
    return t('profile.telegram.linkedAs', { username })
  }
  if (status.telegram_user_id > 0) {
    return t('profile.telegram.linkedId', { id: String(status.telegram_user_id) })
  }
  return t('profile.telegram.linked')
})

const expiryLabel = computed(() => {
  if (!ticket.value) {
    return ''
  }
  return t('profile.telegram.expires', { time: formatExpiry(ticket.value.expires_at) })
})

function statusOf(error: unknown): number | undefined {
  if (typeof error !== 'object' || error === null) {
    return undefined
  }
  const record = error as { status?: number; response?: { status?: number } }
  return record.status ?? record.response?.status
}

function formatExpiry(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleString()
}

async function loadBinding() {
  loading.value = true
  unavailable.value = false
  try {
    binding.value = await userAPI.getTelegramBinding()
    if (binding.value.bound) {
      ticket.value = null
    }
  } catch (error: unknown) {
    binding.value = null
    if (statusOf(error) === 503) {
      unavailable.value = true
      return
    }
    appStore.showError(extractApiErrorMessage(error, t('profile.telegram.loadFailed')))
  } finally {
    loading.value = false
  }
}

async function createCode() {
  if (creating.value || binding.value?.bound) {
    return
  }
  creating.value = true
  try {
    ticket.value = await userAPI.createTelegramBindCode()
  } catch (error: unknown) {
    if (statusOf(error) === 409) {
      ticket.value = null
      await loadBinding()
      return
    }
    appStore.showError(extractApiErrorMessage(error, t('profile.telegram.createFailed')))
  } finally {
    creating.value = false
  }
}

onMounted(() => {
  void loadBinding()
})
</script>
