<template>
  <div class="card">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.muse.title') }}</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.settings.muse.description') }}</p>
    </div>
    <div class="space-y-6 p-6">
      <section class="space-y-3">
        <h3 class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.settings.muse.engineTitle') }}</h3>
        <label class="input-label">{{ t('admin.settings.muse.baseUrl') }}</label>
        <input v-model="form.base_url" class="input" placeholder="http://127.0.0.1:18610" />
        <label class="input-label">{{ t('admin.settings.muse.apiKey') }}</label>
        <input v-model="form.api_key" type="password" class="input" :placeholder="form.api_key_configured ? t('admin.settings.muse.secretConfigured') : ''" />
        <button type="button" class="btn btn-secondary" :disabled="testingEngine" @click="testEngine">{{ t('admin.settings.muse.testConnection') }}</button>
      </section>
      <section class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-700">
        <h3 class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.settings.muse.storageTitle') }}</h3>
        <label class="input-label">{{ t('admin.settings.muse.endpoint') }}</label>
        <input v-model="form.r2_endpoint" class="input" placeholder="https://example.r2.cloudflarestorage.com" />
        <label class="input-label">{{ t('admin.settings.muse.bucket') }}</label>
        <input v-model="form.r2_bucket" class="input" placeholder="sujinai-media" />
        <label class="input-label">{{ t('admin.settings.muse.publicBaseUrl') }}</label>
        <input v-model="form.r2_public_base_url" class="input" placeholder="https://media.sujinai.com" />
        <label class="input-label">{{ t('admin.settings.muse.accessKeyId') }}</label>
        <input v-model="form.r2_access_key_id" class="input" />
        <label class="input-label">{{ t('admin.settings.muse.secretAccessKey') }}</label>
        <input v-model="form.r2_secret_access_key" type="password" class="input" :placeholder="form.r2_secret_configured ? t('admin.settings.muse.secretConfigured') : ''" />
        <label class="input-label">{{ t('admin.settings.muse.retentionHours') }}</label>
        <input v-model.number="form.r2_retention_hours" type="number" min="1" class="input w-40" />
        <div class="flex gap-2">
          <button type="button" class="btn btn-secondary" :disabled="testingStorage" @click="testStorage">{{ t('admin.settings.muse.testConnection') }}</button>
          <button type="button" class="btn btn-primary" :disabled="saving" @click="save">{{ t('common.save') }}</button>
        </div>
        <p v-if="message" class="text-sm text-gray-600 dark:text-gray-300">{{ message }}</p>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'

const { t } = useI18n()
const saving = ref(false)
const testingEngine = ref(false)
const testingStorage = ref(false)
const message = ref('')
const form = reactive({
  base_url: 'http://127.0.0.1:18610',
  api_key: '',
  api_key_configured: false,
  r2_endpoint: '',
  r2_bucket: 'sujinai-media',
  r2_public_base_url: '',
  r2_access_key_id: '',
  r2_secret_access_key: '',
  r2_secret_configured: false,
  r2_retention_hours: 12,
  r2_region: 'auto',
  r2_force_path_style: false,
})

onMounted(async () => {
  try {
    const { data } = await apiClient.get('/admin/muse/settings')
    Object.assign(form, data, { api_key: '', r2_secret_access_key: '' })
  } catch {
    // Leave the defaults in place so the tab stays usable when the load fails.
  }
})

async function save() {
  saving.value = true
  message.value = ''
  try {
    const { data } = await apiClient.put('/admin/muse/settings', { ...form })
    Object.assign(form, data, { api_key: '', r2_secret_access_key: '' })
    message.value = t('admin.settings.muse.saved')
  } catch {
    message.value = t('admin.settings.muse.connectionFailed')
  } finally {
    saving.value = false
  }
}

async function testEngine() {
  testingEngine.value = true
  message.value = ''
  try {
    await apiClient.post('/admin/muse/settings/test-engine', { ...form })
    message.value = t('admin.settings.muse.connectionOk')
  } catch {
    message.value = t('admin.settings.muse.connectionFailed')
  } finally {
    testingEngine.value = false
  }
}

async function testStorage() {
  testingStorage.value = true
  message.value = ''
  try {
    await apiClient.post('/admin/muse/settings/test-storage', { ...form })
    message.value = t('admin.settings.muse.connectionOk')
  } catch {
    message.value = t('admin.settings.muse.connectionFailed')
  } finally {
    testingStorage.value = false
  }
}
</script>
