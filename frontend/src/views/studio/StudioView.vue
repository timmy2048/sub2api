<template>
  <component :is="frame" :class="authenticated ? undefined : 'studio-public'">
    <div class="studio-page">
      <header v-if="!authenticated" class="studio-public-bar">
        <div>
          <p class="studio-kicker">{{ t('studio.kicker') }}</p>
          <h1 class="studio-title">{{ t('studio.title') }}</h1>
          <p class="studio-subtitle">{{ t('studio.subtitle') }}</p>
        </div>
        <div class="studio-public-actions">
          <p class="studio-prices">
            <span>{{ t('studio.priceImage', { price: formatUSD(config.image_price) }) }}</span>
            <span>{{ t('studio.priceVideo', { price: formatUSD(config.video_price) }) }}</span>
          </p>
          <a class="studio-login" href="/login?redirect=/studio">{{ t('studio.login') }}</a>
        </div>
      </header>

      <div class="studio-workspace">
        <aside class="studio-panel">
          <div class="studio-mode" role="radiogroup" :aria-label="t('studio.title')">
            <button type="button" role="radio" data-testid="studio-mode-image" :aria-checked="draft.mode === 'image'" :class="{ 'is-selected': draft.mode === 'image' }" @click="draft.mode = 'image'">
              <span>{{ t('studio.modeImage') }}</span>
              <small>{{ t('studio.modelImage') }}</small>
            </button>
            <button type="button" role="radio" data-testid="studio-mode-video" :aria-checked="draft.mode === 'video'" :class="{ 'is-selected': draft.mode === 'video' }" @click="draft.mode = 'video'">
              <span>{{ t('studio.modeVideo') }}</span>
              <small>{{ t('studio.modelVideo') }}</small>
            </button>
          </div>

          <label class="studio-field" for="studio-prompt">{{ t('studio.prompt') }}</label>
          <textarea
            id="studio-prompt"
            data-testid="studio-prompt"
            v-model="draft.prompt"
            rows="7"
            :placeholder="promptPlaceholder"
          />

          <p class="studio-field">{{ t('studio.chipsLabel') }}</p>
          <div class="studio-chips">
            <button
              v-for="chip in chips"
              :key="chip.id"
              type="button"
              :aria-pressed="isChipActive(chip)"
              :class="{ 'is-selected': isChipActive(chip) }"
              @click="toggleChip(chip)"
            >{{ t(chip.label) }}</button>
          </div>

          <template v-if="draft.mode === 'video'">
            <div class="studio-builder">
              <button type="button" class="studio-builder-toggle" :aria-expanded="builderOpen" @click="builderOpen = !builderOpen">
                <span>{{ t('studio.builder.title') }}</span>
                <span aria-hidden="true">{{ builderOpen ? '▾' : '▸' }}</span>
              </button>
              <div v-if="builderOpen" class="studio-builder-body">
                <p class="studio-note">{{ t('studio.builder.guidance') }}</p>
                <div v-for="key in builderFieldKeys" :key="key" class="studio-builder-field">
                  <label class="studio-field" :for="`studio-builder-${key}`">{{ builderFieldLabel(key) }}</label>
                  <textarea
                    :id="`studio-builder-${key}`"
                    :data-testid="`studio-builder-${key}`"
                    v-model="draft.builder[key]"
                    rows="2"
                    :placeholder="builderFieldPlaceholder(key)"
                  />
                  <template v-if="key === 'camera'">
                    <div v-for="group in studioCameraVocabulary" :key="group.id" class="studio-camera-group">
                      <p class="studio-camera-group-label">{{ cameraGroupLabel(group.id) }}</p>
                      <div class="studio-camera-chips">
                        <button
                          v-for="item in group.items"
                          :key="item.en"
                          type="button"
                          :title="item.note"
                          :aria-pressed="isCameraChipActive(item)"
                          :class="{ 'is-selected': isCameraChipActive(item) }"
                          @click="toggleCameraChip(item)"
                        >{{ cameraChipLabel(item) }}</button>
                      </div>
                    </div>
                  </template>
                </div>
                <div class="studio-builder-actions">
                  <button type="button" class="studio-builder-fill" :disabled="!hasBuilderContent(draft.builder)" @click="fillPromptFromBuilder">{{ t('studio.builder.fillPrompt') }}</button>
                  <button type="button" class="studio-builder-clear" @click="clearBuilder">{{ t('studio.builder.clear') }}</button>
                </div>
              </div>
            </div>
          </template>

          <template v-if="draft.mode === 'image' || draft.mode === 'video'">
            <p class="studio-field">{{ draft.mode === 'video' ? t('studio.firstFrame') : t('studio.reference') }}</p>
            <div
              class="studio-drop"
              @dragover.prevent
              @drop.prevent="onDrop"
            >
              <input ref="fileInput" class="sr-only" type="file" accept="image/png,image/jpeg,image/webp,image/gif" @change="onFile" />
              <button v-if="!referencePreview" type="button" class="studio-drop-button" @click="fileInput?.click()">{{ draft.mode === 'video' ? t('studio.firstFrameHint') : t('studio.referenceHint') }}</button>
              <div v-else class="studio-reference">
                <img :src="referencePreview" alt="" />
                <button type="button" @click="clearReference">{{ t('studio.referenceRemove') }}</button>
              </div>
            </div>
            <p v-if="referencePreview" class="studio-note">{{ draft.mode === 'video' ? t('studio.firstFrameNote') : t('studio.editing') }}</p>
          </template>

          <p class="studio-field">{{ t('studio.aspect') }}</p>
          <div class="studio-ratios" role="radiogroup" :aria-label="t('studio.aspect')">
            <button
              v-for="ratio in ratios"
              :key="ratio"
              type="button"
              role="radio"
              :aria-checked="draft.aspectRatio === ratio"
              :class="{ 'is-selected': draft.aspectRatio === ratio }"
              @click="draft.aspectRatio = ratio"
            >
              <span class="studio-ratio-shape" :style="{ aspectRatio: ratio.replace(':', ' / ') }" />
              <span>{{ ratio }}</span>
            </button>
          </div>

          <template v-if="draft.mode === 'video'">
            <div class="studio-duration-head">
              <label for="studio-duration">{{ t('studio.duration') }}</label>
              <span>{{ t('studio.durationValue', { seconds: draft.duration }) }}</span>
            </div>
            <input
              id="studio-duration"
              v-model.number="draft.duration"
              type="range"
              min="1"
              :max="maxDuration"
              step="1"
            />
          </template>

          <button type="button" class="studio-generate" data-testid="studio-generate" :disabled="busy" @click="generate">
            {{ generateLabel }}
          </button>
          <p class="studio-note">{{ authenticated ? t('studio.refundNote') : t('studio.signInGenerate') }}</p>
          <div v-if="balanceShort" class="studio-alert" role="alert">
            <p>{{ t('studio.insufficient') }}</p>
            <a href="/purchase">{{ t('studio.recharge') }}</a>
          </div>
          <p v-else-if="errorText" class="studio-alert" role="alert">{{ errorText }}</p>
        </aside>

        <div class="studio-main">
          <section class="studio-stage" :aria-busy="busy">
            <div class="studio-frame" :style="{ '--ar-w': frameRatioParts[0], '--ar-h': frameRatioParts[1] }" data-testid="studio-frame">
              <div v-if="busy" class="studio-progress">
                <p>{{ t('studio.canvas.generating') }}</p>
                <div class="studio-progress-bar" role="progressbar" :aria-valuenow="progressPercent" aria-valuemin="0" aria-valuemax="100" data-testid="studio-progress">
                  <span :style="{ width: `${progressPercent}%` }" />
                </div>
                <p data-testid="studio-progress-label">{{ t('studio.canvas.progress', { percent: progressPercent }) }}</p>
              </div>
              <img v-else-if="stageImage" :src="stageMediaUrl" alt="" fetchpriority="high" />
              <button v-else-if="stageVideo" type="button" class="studio-video-cover" :aria-label="t('studio.actions.openToView')" @click="openMedia(stage)">
                <img v-if="stagePoster" :src="stagePoster" alt="" />
                <span v-else class="studio-video-cover-icon" aria-hidden="true">▶</span>
                <span class="studio-video-cover-label">{{ t('studio.actions.openToView') }}</span>
              </button>
              <p v-else-if="stage && stage.status === 'failed'" class="studio-stage-copy">{{ stage.error_message || t('studio.errorGeneric') }}</p>
              <p v-else class="studio-stage-copy">{{ t('studio.canvas.empty') }}</p>
            </div>
            <div class="studio-stage-actions">
              <template v-if="stage && !busy">
                <button v-if="stage.media_url && !stage.expired" type="button" @click="download(stage)">{{ t('studio.actions.download') }}</button>
                <button v-if="stage.kind === 'video' && stage.media_url && !stage.expired" type="button" @click="openMedia(stage)">{{ t('studio.actions.openView') }}</button>
                <button type="button" @click="regenerate">{{ t('studio.actions.regenerate') }}</button>
                <button type="button" @click="reuse(stage)">{{ t('studio.actions.reuse') }}</button>
                <button v-if="stage.kind === 'image' && stage.media_url && !stage.expired" type="button" @click="editImage(stage)">{{ t('studio.actions.edit') }}</button>
              </template>
            </div>
          </section>

          <div class="studio-tabs" role="tablist">
            <button type="button" role="tab" :aria-selected="tab === 'templates'" :class="{ 'is-selected': tab === 'templates' }" @click="tab = 'templates'">{{ t('studio.tabs.templates') }}</button>
            <button v-if="authenticated" type="button" role="tab" :aria-selected="tab === 'mine'" :class="{ 'is-selected': tab === 'mine' }" @click="tab = 'mine'">{{ t('studio.tabs.mine') }}</button>
          </div>

          <div v-if="tab !== 'mine'" class="studio-filters">
            <button type="button" :class="{ 'is-selected': category === 'all' }" @click="category = 'all'">{{ t('studio.categories.all') }}</button>
            <button type="button" :class="{ 'is-selected': category === 'ecommerce' }" @click="category = 'ecommerce'">{{ t('studio.categories.ecommerce') }}</button>
            <button type="button" :class="{ 'is-selected': category === 'cinematic' }" @click="category = 'cinematic'">{{ t('studio.categories.cinematic') }}</button>
            <button type="button" :class="{ 'is-selected': category === 'short_video' }" @click="category = 'short_video'">{{ t('studio.categories.short_video') }}</button>
            <button type="button" :class="{ 'is-selected': category === 'portrait' }" @click="category = 'portrait'">{{ t('studio.categories.portrait') }}</button>
            <button type="button" :class="{ 'is-selected': category === 'nature' }" @click="category = 'nature'">{{ t('studio.categories.nature') }}</button>
          </div>

          <div v-if="tab !== 'mine'" class="studio-grid studio-templates">
            <button
              v-for="item in visibleTemplates"
              :key="item.id"
              type="button"
              class="studio-card studio-template-tag"
              :class="{ 'is-selected': draft.selectedTemplateId === item.id }"
              @click="applyTemplate(item)"
            >
              <span class="studio-card-copy">
                <small>{{ categoryLabel(item.category) }}</small>
                <strong>{{ studioTemplateText(item, localeCode, 'title') }}</strong>
                <em>{{ studioTemplateText(item, localeCode, 'subtitle') }}</em>
                <small v-if="item.source" class="studio-template-source">{{ sourceLabel(item.source) }}</small>
              </span>
            </button>
          </div>

          <div v-else class="studio-grid">
            <p v-if="visibleCreations.length === 0" class="studio-stage-copy">{{ t('studio.history.empty') }}</p>
            <article v-for="item in visibleCreations" :key="item.id" class="studio-card studio-history" :class="{ 'is-expired': item.expired || isPast(item) }">
              <img v-if="item.kind === 'image' && item.media_url && !item.expired" :src="item.media_url" alt="" />
              <button v-else-if="item.kind === 'video' && item.media_url && !item.expired" type="button" class="studio-video-cover" :aria-label="t('studio.actions.openToView')" @click="openMedia(item)">
                <img v-if="item.reference_image_url" :src="item.reference_image_url" alt="" />
                <span v-else class="studio-video-cover-icon" aria-hidden="true">▶</span>
                <span class="studio-video-cover-label">{{ t('studio.actions.openToView') }}</span>
              </button>
              <div v-else class="studio-swatch" data-category="ecommerce">
                <span>{{ statusLabel(item.expired || isPast(item) ? 'expired' : item.status) }}</span>
              </div>
              <span class="studio-card-copy">
                <small>{{ statusLabel(item.expired || isPast(item) ? 'expired' : item.status) }}</small>
                <em>{{ item.expired || isPast(item) ? t('studio.history.expired') : countdown(item.expires_at) }}</em>
              </span>
              <span class="studio-history-actions">
                <button v-if="item.media_url && !item.expired && !isPast(item)" type="button" @click="download(item)">{{ t('studio.actions.download') }}</button>
                <button v-if="item.kind === 'video' && item.media_url && !item.expired && !isPast(item)" type="button" @click="openMedia(item)">{{ t('studio.actions.openView') }}</button>
                <button v-if="item.kind === 'image' && item.media_url && !item.expired && !isPast(item)" type="button" @click="videoFromImage(item)">{{ t('studio.actions.videoFromImage') }}</button>
                <button type="button" @click="reuse(item)">{{ t('studio.actions.reuse') }}</button>
              </span>
            </article>
          </div>
        </div>
      </div>
    </div>
  </component>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import {
  generateStudioImage,
  generateStudioVideo,
  getStudioConfig,
  getStudioVideo,
  isInsufficientBalance,
  listStudioCreations,
  type StudioConfig,
  type StudioCreation,
} from '@/api/studio'
import { loadStudioTemplates, studioTemplateFieldKeys, studioTemplateText, type StudioCategory, type StudioTemplate, type StudioTemplateSource } from '@/config/studioTemplates'
import { studioCameraVocabulary, type StudioCameraVocabItem } from '@/config/studioCameraVocabulary'
import { assembleVideoPrompt, emptyBuilderFields, hasBuilderContent, hasSegment, toggleSegment } from '@/config/studioPromptBuilder'
import { loadStudioDraft, saveStudioDraft, type StudioDraft } from '@/composables/useStudioDraft'
import { useAuthStore } from '@/stores/auth'

const { t, locale } = useI18n()
const router = useRouter()
const authStore = useAuthStore()

const authenticated = computed(() => authStore.isAuthenticated)
const frame = computed(() => (authenticated.value ? AppLayout : 'div'))
const draft = reactive<StudioDraft>(loadStudioDraft())
const config = ref<StudioConfig>({
  enabled: true,
  image_price: 0,
  video_price: 0,
  currency: 'USD',
  retention_hours: 12,
  max_video_duration: 10,
})
const tab = ref<'templates' | 'mine'>('templates')
const category = ref<'all' | StudioCategory>('all')
const builderOpen = ref(false)
const stage = ref<StudioCreation | null>(null)
const creations = ref<StudioCreation[]>([])
const submitting = ref(false)
const polling = ref(false)
const elapsed = ref(0)
const balanceShort = ref(false)
const errorText = ref('')
const referenceFile = ref<File | null>(null)
const referenceUrl = ref('')
const objectUrl = ref('')
const fileInput = ref<HTMLInputElement | null>(null)
const now = ref(Date.now())
let elapsedTimer = 0
let pollTimer = 0
let clockTimer = 0

const chips = [
  { id: 'cinematic', label: 'studio.chips.cinematic', text: 'cinematic lighting' },
  { id: 'push', label: 'studio.chips.pushIn', text: 'slow push-in' },
  { id: 'macro', label: 'studio.chips.macro', text: 'studio macro' },
  { id: 'golden', label: 'studio.chips.goldenHour', text: 'golden hour' },
  { id: 'product', label: 'studio.chips.product', text: 'commercial product lighting' },
  { id: 'dof', label: 'studio.chips.dof', text: 'shallow depth of field' },
]

const imageRatios = ['1:1', '16:9', '9:16', '4:3', '3:4']
const videoRatios = ['16:9', '9:16', '1:1']
const ratios = computed(() => (draft.mode === 'video' ? videoRatios : imageRatios))
const frameRatioParts = computed(() => {
  const [w, h] = draft.aspectRatio.split(':').map(Number)
  return Number.isFinite(w) && Number.isFinite(h) && w > 0 && h > 0 ? [w, h] : [1, 1]
})
const maxDuration = computed(() => Math.min(10, Math.max(1, config.value.max_video_duration || 10)))
const templates = loadStudioTemplates()
const visibleTemplates = computed(() => {
  const byKind = templates.filter((item) => item.kind === draft.mode)
  return category.value === 'all' ? byKind : byKind.filter((item) => item.category === category.value)
})
// Failed creations never appear in My Works: the record stays in the
// database (billing/refund history), but the list only shows works the
// user can open, download or reuse.
const visibleCreations = computed(() => creations.value.filter((item) => item.status !== 'failed'))
const localeCode = computed(() => String(locale.value || 'en'))
const busy = computed(() => submitting.value || polling.value)
const referencePreview = computed(() => objectUrl.value || referenceUrl.value)
// With a first frame attached, the prompt should only describe what is not
// in the image: action, camera move, time, change.
const promptPlaceholder = computed(() => (draft.mode === 'video' && referencePreview.value
  ? t('studio.promptPlaceholderI2V')
  : t('studio.promptPlaceholder')))
const stageMediaUrl = computed(() => stage.value?.media_url || '')
const stageImage = computed(() => stage.value?.kind === 'image' && !!stage.value.media_url && !stage.value.expired && stage.value.status === 'completed')
const stageVideo = computed(() => stage.value?.kind === 'video' && !!stage.value.media_url && !stage.value.expired && stage.value.status === 'completed')
const stagePoster = computed(() => stage.value?.reference_image_url || '')
// Upstream reports no real progress: the percentage is an estimate from
// elapsed time against the expected duration, capped at 95% so it never
// claims to be done before the task actually completes. Video runs ~60-90s
// (two live tests took ~68s and ~70s); image generation is synchronous in
// the POST and typically lands in ~20s.
const EXPECTED_VIDEO_SECONDS = 75
const EXPECTED_IMAGE_SECONDS = 20
// While a video polls, the stage holds the video being generated; otherwise
// the draft mode is what is being generated.
const progressKind = computed(() => (polling.value && stage.value ? stage.value.kind : draft.mode))
const progressPercent = computed(() => {
  const expected = progressKind.value === 'video' ? EXPECTED_VIDEO_SECONDS : EXPECTED_IMAGE_SECONDS
  return Math.min(95, Math.floor((elapsed.value / expected) * 100))
})
const activePrice = computed(() => draft.mode === 'video' ? config.value.video_price : config.value.image_price)
const generateLabel = computed(() => draft.mode === 'video'
  ? t('studio.generateVideo', { price: formatUSD(activePrice.value) })
  : t('studio.generateImage', { price: formatUSD(activePrice.value) }))

watch(draft, (value) => saveStudioDraft(value), { deep: true })
watch(() => draft.mode, (mode) => {
  if (!ratios.value.includes(draft.aspectRatio)) {
    draft.aspectRatio = mode === 'video' ? '16:9' : '1:1'
  }
  if (category.value !== 'all' && !templates.some((item) => item.kind === mode && item.category === category.value)) {
    category.value = 'all'
  }
})

onMounted(async () => {
  clockTimer = window.setInterval(() => { now.value = Date.now() }, 30000)
  try {
    config.value = await getStudioConfig()
  } catch {
    errorText.value = ''
  }
  if (authenticated.value) {
    await loadHistory()
    // A video left generating when the user switched menus keeps its place
    // on the stage: resume polling it so the finished video lands when the
    // user comes back instead of sitting on "in_progress" forever.
    const pending = creations.value.find(
      (item) => item.kind === 'video' && (item.status === 'in_progress' || item.status === 'queued'),
    )
    if (pending) {
      stage.value = pending
      startElapsed(new Date(pending.created_at).getTime())
      await pollVideo(pending.id)
    }
  }
})

onBeforeUnmount(() => {
  window.clearInterval(elapsedTimer)
  window.clearInterval(pollTimer)
  window.clearInterval(clockTimer)
  if (objectUrl.value) URL.revokeObjectURL(objectUrl.value)
})

function formatUSD(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '$0'
  const digits = value < 0.1 ? 3 : 2
  return `$${value.toFixed(digits).replace(/\.?0+$/, '')}`
}

/* Style chips are toggles: the prompt is a comma-separated list, so a chip is
 * active when one segment equals its text. Deriving the state from the prompt
 * keeps it correct when the user edits the prompt by hand, clears it, or
 * loads a template. */
function isChipActive(chip: { text: string }): boolean {
  return hasSegment(draft.prompt, chip.text)
}

function toggleChip(chip: { text: string }) {
  draft.prompt = toggleSegment(draft.prompt, chip.text)
}

/* Prompt builder (video mode): the eight fields assemble into the prompt
 * in anchor's compile order. Field labels use static keys (like
 * categoryLabel below) so the locale-completeness test can verify them. */
const builderFieldKeys = studioTemplateFieldKeys

function builderFieldLabel(key: keyof typeof draft.builder): string {
  switch (key) {
    case 'scene': return t('studio.builder.fields.scene')
    case 'characters': return t('studio.builder.fields.characters')
    case 'beats': return t('studio.builder.fields.beats')
    case 'camera': return t('studio.builder.fields.camera')
    case 'lighting': return t('studio.builder.fields.lighting')
    case 'audio': return t('studio.builder.fields.audio')
    case 'dialogue': return t('studio.builder.fields.dialogue')
    case 'constraints': return t('studio.builder.fields.constraints')
  }
}

function builderFieldPlaceholder(key: keyof typeof draft.builder): string {
  switch (key) {
    case 'scene': return t('studio.builder.placeholders.scene')
    case 'characters': return t('studio.builder.placeholders.characters')
    case 'beats': return t('studio.builder.placeholders.beats')
    case 'camera': return t('studio.builder.placeholders.camera')
    case 'lighting': return t('studio.builder.placeholders.lighting')
    case 'audio': return t('studio.builder.placeholders.audio')
    case 'dialogue': return t('studio.builder.placeholders.dialogue')
    case 'constraints': return t('studio.builder.placeholders.constraints')
  }
}

function cameraGroupLabel(id: (typeof studioCameraVocabulary)[number]['id']): string {
  switch (id) {
    case 'shotSizes': return t('studio.builder.cameraGroups.shotSizes')
    case 'angles': return t('studio.builder.cameraGroups.angles')
    case 'movements': return t('studio.builder.cameraGroups.movements')
    case 'lenses': return t('studio.builder.cameraGroups.lenses')
    case 'endings': return t('studio.builder.cameraGroups.endings')
  }
}

/* Camera chips show the Chinese label in Chinese locales and the English
 * term otherwise; clicking one inserts the English term into the camera
 * field (the prompt language), toggling it off when already present. */
function cameraChipLabel(item: StudioCameraVocabItem): string {
  return localeCode.value.startsWith('zh') ? item.zh : item.en
}

function isCameraChipActive(item: StudioCameraVocabItem): boolean {
  return hasSegment(draft.builder.camera, item.en)
}

function toggleCameraChip(item: StudioCameraVocabItem) {
  draft.builder.camera = toggleSegment(draft.builder.camera, item.en)
}

function fillPromptFromBuilder() {
  if (!hasBuilderContent(draft.builder)) return
  draft.prompt = assembleVideoPrompt(draft.builder, draft.aspectRatio, draft.duration)
}

function clearBuilder() {
  draft.builder = emptyBuilderFields()
}

function sourceLabel(source: StudioTemplateSource): string {
  return source === 'muse-tested'
    ? t('studio.builder.source.museTested')
    : t('studio.builder.source.seedanceAdapted')
}

function setReferenceFile(file: File | null) {
  if (objectUrl.value) URL.revokeObjectURL(objectUrl.value)
  objectUrl.value = ''
  referenceFile.value = file
  referenceUrl.value = ''
  if (file) {
    objectUrl.value = URL.createObjectURL(file)
    if (draft.mode === 'video') autoFitVideoRatio(objectUrl.value)
  }
}

// Pick the video ratio closest to a "W:H" ratio string. Used when a first
// frame is picked from history or uploaded, so the video frame follows the
// image instead of forcing the user to guess.
function closestVideoRatio(ratio: string): string {
  const [w, h] = ratio.split(':').map(Number)
  if (!Number.isFinite(w) || !Number.isFinite(h) || w <= 0 || h <= 0) return '16:9'
  const target = w / h
  let best = '16:9'
  let bestDiff = Number.POSITIVE_INFINITY
  for (const candidate of videoRatios) {
    const [cw, ch] = candidate.split(':').map(Number)
    const diff = Math.abs(target - cw / ch)
    if (diff < bestDiff) {
      best = candidate
      bestDiff = diff
    }
  }
  return best
}

// After an upload in video mode, read the image's real dimensions and move
// the aspect ratio to the closest video ratio. The guard keeps a stale load
// from overriding a newer selection.
function autoFitVideoRatio(url: string) {
  const img = new Image()
  img.onload = () => {
    if (objectUrl.value === url && draft.mode === 'video' && img.naturalWidth > 0 && img.naturalHeight > 0) {
      draft.aspectRatio = closestVideoRatio(`${img.naturalWidth}:${img.naturalHeight}`)
    }
  }
  img.src = url
}

function onFile(event: Event) {
  const input = event.target as HTMLInputElement
  setReferenceFile(input.files?.[0] ?? null)
}

function onDrop(event: DragEvent) {
  const file = event.dataTransfer?.files?.[0]
  if (file && file.type.startsWith('image/')) setReferenceFile(file)
}

function clearReference() {
  setReferenceFile(null)
  referenceUrl.value = ''
  if (fileInput.value) fileInput.value.value = ''
}

function applyTemplate(item: StudioTemplate) {
  draft.mode = item.kind
  draft.aspectRatio = item.aspectRatio
  if (item.kind === 'video' && item.duration) draft.duration = item.duration
  draft.selectedTemplateId = item.id
  clearReference()
  if (item.kind === 'video' && item.fields) {
    // Structured video template: fill the builder fields and assemble the
    // prompt from them, so the builder and the prompt box stay in sync.
    // The stored `prompt` is the fallback for use without the builder.
    draft.builder = { ...item.fields }
    draft.prompt = assembleVideoPrompt(item.fields, item.aspectRatio, item.duration ?? draft.duration)
  } else {
    draft.prompt = item.prompt
  }
}

function categoryLabel(id: StudioCategory): string {
  switch (id) {
    case 'ecommerce': return t('studio.categories.ecommerce')
    case 'cinematic': return t('studio.categories.cinematic')
    case 'short_video': return t('studio.categories.short_video')
    case 'portrait': return t('studio.categories.portrait')
    case 'nature': return t('studio.categories.nature')
    default: return id
  }
}

function statusLabel(status: string): string {
  switch (status) {
    case 'queued': return t('studio.status.queued')
    case 'in_progress': return t('studio.status.in_progress')
    case 'completed': return t('studio.status.completed')
    case 'failed': return t('studio.status.failed')
    case 'expired': return t('studio.status.expired')
    default: return status
  }
}

function reuse(item: StudioCreation) {
  draft.mode = item.kind
  draft.prompt = item.prompt
  draft.aspectRatio = item.aspect_ratio || (item.kind === 'video' ? '16:9' : '1:1')
  if (item.duration) draft.duration = item.duration
  draft.selectedTemplateId = null
  clearReference()
  // An image-to-video generation keeps its first frame when its parameters
  // are reused, so regenerating it starts from the same image.
  if (item.mode === 'image_to_video' && item.reference_image_url) {
    referenceUrl.value = item.reference_image_url
  }
}

function editImage(item: StudioCreation) {
  draft.mode = 'image'
  draft.selectedTemplateId = null
  setReferenceFile(null)
  referenceUrl.value = item.media_url
}

// Start a video from one of the user's own images: the image becomes the
// first frame, the video ratio follows the image, and the prompt is left
// empty so the user writes only what should move.
function videoFromImage(item: StudioCreation) {
  draft.mode = 'video'
  draft.selectedTemplateId = null
  setReferenceFile(null)
  referenceUrl.value = item.media_url
  draft.aspectRatio = closestVideoRatio(item.aspect_ratio)
  draft.prompt = ''
}

function download(item: StudioCreation) {
  if (!item.media_url) return
  const link = document.createElement('a')
  link.href = item.media_url
  link.download = `${item.id}.${item.kind === 'video' ? 'mp4' : 'png'}`
  link.target = '_blank'
  link.rel = 'noopener'
  link.click()
}

function openMedia(item: StudioCreation | null) {
  if (!item?.media_url) return
  window.open(item.media_url, '_blank', 'noopener')
}

function isPast(item: StudioCreation): boolean {
  if (!item.expires_at) return false
  return new Date(item.expires_at).getTime() <= now.value
}

function countdown(expires?: string | null): string {
  if (!expires) return ''
  const remain = new Date(expires).getTime() - now.value
  if (remain <= 0) return t('studio.history.expired')
  const hours = Math.floor(remain / 3600000)
  const minutes = Math.floor((remain % 3600000) / 60000)
  return t('studio.history.expires', { hours, minutes })
}

async function loadHistory() {
  try {
    const page = await listStudioCreations(1, 24)
    creations.value = page.items ?? []
  } catch {
    creations.value = []
  }
}

function startElapsed(startedAt: number = Date.now()) {
  const started = startedAt
  elapsed.value = Math.max(0, Math.floor((Date.now() - started) / 1000))
  window.clearInterval(elapsedTimer)
  elapsedTimer = window.setInterval(() => {
    elapsed.value = Math.floor((Date.now() - started) / 1000)
  }, 200)
}

function stopElapsed() {
  window.clearInterval(elapsedTimer)
  elapsedTimer = 0
}

async function pollVideo(id: string) {
  window.clearInterval(pollTimer)
  polling.value = true
  pollTimer = window.setInterval(async () => {
    try {
      const next = await getStudioVideo(id)
      stage.value = next
      if (next.status === 'completed' || next.status === 'failed' || next.status === 'expired') {
        window.clearInterval(pollTimer)
        polling.value = false
        stopElapsed()
        if (next.status === 'failed') errorText.value = next.error_message || t('studio.errorGeneric')
        await loadHistory()
      }
    } catch {
      window.clearInterval(pollTimer)
      polling.value = false
      stopElapsed()
    }
  }, 2500)
}

async function generate() {
  balanceShort.value = false
  errorText.value = ''
  saveStudioDraft(draft)
  if (!authenticated.value) {
    await router.push({ path: '/login', query: { redirect: '/studio' } })
    return
  }
  if (!draft.prompt.trim()) {
    errorText.value = t('studio.promptRequired')
    return
  }
  submitting.value = true
  startElapsed()
  try {
    const created = draft.mode === 'video'
      ? await generateStudioVideo({
        prompt: draft.prompt.trim(),
        aspectRatio: draft.aspectRatio,
        duration: draft.duration,
        referenceFile: referenceFile.value,
        referenceUrl: referenceUrl.value,
      })
      : await generateStudioImage({
        prompt: draft.prompt.trim(),
        aspectRatio: draft.aspectRatio,
        referenceFile: referenceFile.value,
        referenceUrl: referenceUrl.value,
      })
    stage.value = created
    if (created.status === 'failed') errorText.value = created.error_message || t('studio.errorGeneric')
    if (created.kind === 'video' && (created.status === 'queued' || created.status === 'in_progress')) {
      await pollVideo(created.id)
    } else {
      stopElapsed()
    }
    if (authenticated.value) await loadHistory()
  } catch (error) {
    stopElapsed()
    if (isInsufficientBalance(error)) balanceShort.value = true
    else errorText.value = (error as { message?: string }).message || t('studio.errorGeneric')
  } finally {
    submitting.value = false
  }
}

async function regenerate() {
  if (!stage.value) return
  reuse(stage.value)
  await generate()
}
</script>

<style scoped>
.studio-public {
  min-height: 100vh;
  background: #f4f4f5;
  color: #18181b;
}

:global(.dark) .studio-public {
  background: #161618;
  color: #f4f4f5;
}

.studio-page {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
}

.studio-public-bar,
.studio-workspace {
  width: min(1180px, calc(100% - 2rem));
  margin: 0 auto;
}

.studio-public-bar {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  align-items: flex-end;
  padding-top: 1.5rem;
}

.studio-kicker,
.studio-card-copy small,
.studio-note,
.studio-prices {
  color: #71717a;
  font-size: 0.8125rem;
}

.studio-title {
  margin: 0.15rem 0 0;
  font-size: 1.75rem;
  font-weight: 560;
  letter-spacing: -0.03em;
}

.studio-subtitle {
  margin: 0.35rem 0 0;
  max-width: 36rem;
}

.studio-public-actions {
  display: flex;
  align-items: center;
  gap: 0.75rem;
}

.studio-prices {
  display: flex;
  gap: 0.75rem;
}

.studio-login,
.studio-generate,
.studio-alert a,
.studio-stage-actions button,
.studio-history-actions button,
.studio-chips button,
.studio-filters button,
.studio-tabs button,
.studio-mode button,
.studio-ratios button,
.studio-drop-button,
.studio-reference button {
  font: inherit;
}

.studio-login,
.studio-generate {
  border: 0;
  border-radius: 999px;
  background: #18181b;
  color: #fafafa;
  text-decoration: none;
  padding: 0.55rem 0.9rem;
  transition: background-color 180ms ease-out, transform 180ms ease-out;
}

.studio-login:hover,
.studio-generate:hover {
  background: #27272a;
}

:global(.dark) .studio-login,
:global(.dark) .studio-generate {
  background: #f4f4f5;
  color: #18181b;
}

.studio-workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.25rem;
  width: 100%;
}

.studio-panel,
.studio-stage,
.studio-card {
  border: 1px solid rgba(24, 24, 27, 0.1);
  background: rgba(255, 255, 255, 0.72);
}

:global(.dark) .studio-panel,
:global(.dark) .studio-stage,
:global(.dark) .studio-card {
  border-color: rgba(255, 255, 255, 0.08);
  background: #1c1c1f;
}

.studio-panel {
  border-radius: 1.25rem;
  padding: 1rem;
}

.studio-mode,
.studio-ratios,
.studio-chips,
.studio-camera-chips,
.studio-filters,
.studio-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}

.studio-mode {
  display: grid;
  grid-template-columns: 1fr 1fr;
  margin-bottom: 0.9rem;
}

.studio-mode button,
.studio-ratios button,
.studio-chips button,
.studio-camera-chips button,
.studio-filters button,
.studio-tabs button,
.studio-drop-button,
.studio-reference button,
.studio-stage-actions button,
.studio-history-actions button {
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  transition: border-color 180ms ease-out, background-color 180ms ease-out;
}

.studio-mode button {
  text-align: left;
}

.studio-mode small {
  display: block;
  color: #71717a;
  font-size: 0.75rem;
}

.is-selected {
  border-color: #18181b;
  background: rgba(24, 24, 27, 0.05);
}

:global(.dark) .is-selected {
  border-color: #f4f4f5;
  background: rgba(255, 255, 255, 0.06);
}

/* Selected option buttons (mode, aspect ratio, style chips, category, tabs): the plain
 * `.is-selected` rule above loses to the shared button border, so the
 * selected state was invisible. Use a high-specificity selector and an
 * unmistakable solid fill, mirroring `.studio-generate`. */
.studio-mode button.is-selected,
.studio-ratios button.is-selected,
.studio-chips button.is-selected,
.studio-camera-chips button.is-selected,
.studio-filters button.is-selected,
.studio-tabs button.is-selected {
  border-color: #18181b;
  background: #18181b;
  color: #fafafa;
}

.studio-mode button.is-selected small {
  color: rgba(250, 250, 250, 0.72);
}

.studio-ratios button.is-selected .studio-ratio-shape {
  background: rgba(250, 250, 250, 0.85);
}

:global(.dark) .studio-mode button.is-selected,
:global(.dark) .studio-ratios button.is-selected,
:global(.dark) .studio-chips button.is-selected,
:global(.dark) .studio-camera-chips button.is-selected,
:global(.dark) .studio-filters button.is-selected,
:global(.dark) .studio-tabs button.is-selected {
  border-color: #f4f4f5;
  background: #f4f4f5;
  color: #18181b;
}

:global(.dark) .studio-mode button.is-selected small {
  color: rgba(24, 24, 27, 0.68);
}

:global(.dark) .studio-ratios button.is-selected .studio-ratio-shape {
  background: rgba(24, 24, 27, 0.75);
}

.studio-field,
.studio-duration-head {
  display: flex;
  justify-content: space-between;
  margin: 0.85rem 0 0.4rem;
  font-size: 0.8125rem;
}

textarea,
input[type='range'] {
  width: 100%;
  font-size: 16px;
}

textarea {
  resize: vertical;
  min-height: 9rem;
  border-radius: 0.9rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  padding: 0.75rem 0.8rem;
  line-height: 1.45;
}

textarea:focus,
button:focus-visible,
input:focus-visible,
a:focus-visible {
  outline: 2px solid #71717a;
  outline-offset: 2px;
}

.studio-drop {
  border: 1px dashed rgba(24, 24, 27, 0.2);
  border-radius: 0.9rem;
  min-height: 5.5rem;
  display: grid;
  place-items: center;
  padding: 0.6rem;
}

.studio-reference {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  width: 100%;
}

.studio-reference img,
.studio-stage img,
.studio-card img {
  display: block;
  max-width: 100%;
}

.studio-reference img {
  width: 4.5rem;
  height: 4.5rem;
  object-fit: cover;
  border-radius: 0.7rem;
}

.studio-ratio-shape {
  display: block;
  width: 1.4rem;
  background: rgba(24, 24, 27, 0.18);
  border-radius: 0.15rem;
}

.studio-ratios button {
  display: grid;
  justify-items: center;
  gap: 0.3rem;
  min-width: 3.4rem;
}

.studio-generate {
  width: 100%;
  margin-top: 1rem;
  min-height: 2.75rem;
}

.studio-generate:disabled {
  opacity: 0.6;
}

.studio-note {
  margin: 0.55rem 0 0;
}

/* Prompt builder (video mode): a collapsible section in the panel. Fields
 * are compact (the global textarea min-height is 9rem); the camera chips
 * reuse the style-chip look. Collapsed by default so the panel stays
 * compact; templates still fill the fields while it is closed. */
.studio-builder {
  margin-top: 0.85rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
  border-radius: 0.9rem;
  overflow: hidden;
}

.studio-builder-toggle {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 600;
  padding: 0.6rem 0.8rem;
  cursor: pointer;
}

.studio-builder-body {
  display: grid;
  gap: 0.2rem;
  border-top: 1px solid rgba(24, 24, 27, 0.08);
  padding: 0.2rem 0.8rem 0.8rem;
}

.studio-builder-body .studio-note {
  margin-top: 0.5rem;
}

.studio-builder-field textarea {
  min-height: 4rem;
}

.studio-camera-group-label {
  margin: 0.6rem 0 0.35rem;
  color: #71717a;
  font-size: 0.75rem;
}

.studio-camera-chips button {
  padding: 0.35rem 0.55rem;
  font-size: 0.8125rem;
}

.studio-builder-actions {
  display: flex;
  gap: 0.5rem;
  margin-top: 0.8rem;
}

.studio-builder-actions button {
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  font: inherit;
}

.studio-builder-actions .studio-builder-fill {
  border-color: #18181b;
  background: #18181b;
  color: #fafafa;
}

:global(.dark) .studio-builder-actions .studio-builder-fill {
  border-color: #f4f4f5;
  background: #f4f4f5;
  color: #18181b;
}

.studio-builder-actions .studio-builder-fill:disabled {
  opacity: 0.45;
}

.studio-template-source {
  color: #71717a;
}

.studio-alert {
  margin-top: 0.7rem;
  padding: 0.7rem 0.8rem;
  border-radius: 0.8rem;
  background: rgba(120, 53, 15, 0.08);
}

.studio-alert a {
  display: inline-flex;
  margin-top: 0.35rem;
  font-weight: 600;
}

.studio-main {
  display: flex;
  flex-direction: column;
  gap: 0.8rem;
  min-width: 0;
}

.studio-stage {
  /* Fixed height for every aspect ratio: switching ratios only reshapes the
   * inner frame, the stage box itself (and everything below it) never moves. */
  height: 30rem;
  border-radius: 1.25rem;
  display: grid;
  align-content: center;
  justify-items: center;
  gap: 0.8rem;
  padding: 1rem;
  overflow: hidden;
}

.studio-stage img {
  max-height: 32rem;
  width: auto;
  border-radius: 0.8rem;
}

/* The stage frame mirrors the selected aspect ratio exactly. Sizing is
 * width-first: width = min(available width, height-budget x ratio) and the
 * height follows from `aspect-ratio`, so no max-* clamp can break the ratio.
 * (PR #27 used width:100% + max-height:30rem + aspect-ratio: the derived
 * height was clamped to 30rem without shrinking the width, so 9:16 rendered
 * as a ~6:5 landscape box. That pattern must not come back.) */
.studio-frame {
  box-sizing: border-box;
  display: grid;
  place-items: center;
  --frame-h: 24rem; /* 30rem stage - 2rem padding - 0.8rem gap - ~2.4rem actions row, rounded down so a wrapped actions row still fits */
  width: min(100%, calc(var(--frame-h) * var(--ar-w) / var(--ar-h)));
  aspect-ratio: var(--ar-w) / var(--ar-h);
  border: 1px dashed rgba(24, 24, 27, 0.25);
  border-radius: 0.9rem;
  padding: 1rem;
  overflow: hidden;
  background: rgba(24, 24, 27, 0.03);
}

:global(.dark) .studio-frame {
  border-color: rgba(255, 255, 255, 0.2);
  background: rgba(255, 255, 255, 0.03);
}

.studio-stage .studio-frame img {
  width: 100%;
  height: 100%;
  max-height: none;
  object-fit: contain;
  border-radius: 0.8rem;
}

/* A completed video is a clickable cover, not an in-page player: in-site
 * playback basically always fails, so the video opens in a new tab instead.
 * Shows the first-frame reference image when one exists, else a play icon.
 * Same block is used on the stage and on history cards. */
.studio-video-cover {
  position: relative;
  display: grid;
  place-items: center;
  width: 100%;
  border: 0;
  border-radius: 0.8rem;
  padding: 0;
  overflow: hidden;
  background: rgba(24, 24, 27, 0.06);
  color: inherit;
  cursor: pointer;
}

.studio-stage .studio-frame .studio-video-cover {
  height: 100%;
}

.studio-stage .studio-frame .studio-video-cover img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

/* History cards show every work at one uniform media size: the no-cover
 * placeholder's size (full card width x 8.5rem). Images and video covers
 * are cropped to fit (object-fit: cover); opening or downloading still
 * uses the original file at its real aspect ratio. The stage frame is
 * not affected: it keeps showing the current generation's true ratio. */
.studio-history > img {
  width: 100%;
  height: 8.5rem;
  object-fit: cover;
}

.studio-history .studio-video-cover {
  height: 8.5rem;
}

.studio-history .studio-video-cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.studio-video-cover-icon {
  font-size: 2rem;
  line-height: 1;
  color: #71717a;
}

.studio-video-cover-label {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  padding: 0.45rem 0.5rem;
  font-size: 0.8125rem;
  font-weight: 600;
  text-align: center;
  background: linear-gradient(transparent, rgba(24, 24, 27, 0.55));
  color: #fafafa;
}

.studio-stage-copy,
.studio-progress {
  margin: 0;
  text-align: center;
}

.studio-progress {
  display: grid;
  gap: 0.5rem;
  justify-items: center;
  width: 100%;
}

.studio-progress-bar {
  width: min(16rem, 100%);
  height: 0.5rem;
  border-radius: 999px;
  overflow: hidden;
  background: rgba(24, 24, 27, 0.12);
}

.studio-progress-bar span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #18181b;
  transition: width 200ms ease-out;
}

:global(.dark) .studio-progress-bar span {
  background: #f4f4f5;
}

/* Action rows (stage + history cards) fit on one line: a single compact
 * button style, no wrapping, short labels. */
.studio-stage-actions,
.studio-history-actions {
  display: flex;
  flex-wrap: nowrap;
  gap: 0.4rem;
  justify-content: center;
}

.studio-stage-actions button,
.studio-history-actions button {
  flex: 0 0 auto;
  min-width: 0;
  white-space: nowrap;
  padding: 0.35rem 0.55rem;
  font-size: 0.8125rem;
}

/* The stage actions row is always rendered (empty until a generation
 * completes) so the frame never moves when the buttons appear. */
.studio-stage-actions {
  width: 100%;
  min-height: 2.4rem;
  align-items: center;
}

.studio-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(13.5rem, 1fr));
  gap: 0.75rem;
}

/* Templates are compact tags, not cards: no template ships a real preview
 * image, so the large empty "样式预览" block only stole room from the stage.
 * Each tag keeps category, title and subtitle, and still fills the prompt.
 * The min-height keeps the template area from collapsing when a category
 * filters to fewer tags (sized for the desktop two-row tag grid); together
 * with the fixed-height stage above, switching ratios moves nothing below. */
.studio-templates {
  grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr));
  gap: 0.5rem;
  min-height: 9rem;
}

.studio-template-tag {
  padding: 0.6rem 0.75rem;
  contain-intrinsic-size: auto 4.5rem;
}

.studio-template-tag .studio-card-copy {
  padding: 0;
}

.studio-card {
  display: flex;
  flex-direction: column;
  gap: 0.7rem;
  text-align: left;
  border-radius: 1rem;
  padding: 0.55rem;
  content-visibility: auto;
  contain-intrinsic-size: auto 16rem;
  color: inherit;
  cursor: pointer;
}

.studio-swatch {
  display: grid;
  place-items: end start;
  min-height: 8.5rem;
  border-radius: 0.75rem;
  padding: 0.7rem;
  background:
    linear-gradient(160deg, rgba(255, 255, 255, 0.35), transparent 55%),
    #d6d3d1;
}

.studio-swatch[data-category='cinematic'] { background-color: #9aa4b2; }
.studio-swatch[data-category='short_video'] { background-color: #c4b5a5; }
.studio-swatch[data-category='portrait'] { background-color: #c8b8ae; }
.studio-swatch[data-category='nature'] { background-color: #b7c4b4; }

.studio-swatch span,
.studio-card-copy em {
  font-style: normal;
  color: #3f3f46;
  font-size: 0.8125rem;
}

.studio-card-copy {
  display: grid;
  gap: 0.15rem;
  padding: 0 0.2rem 0.3rem;
}

.studio-card-copy strong {
  font-weight: 580;
  letter-spacing: -0.02em;
}

.studio-history.is-expired {
  opacity: 0.55;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (min-width: 1024px) {
  .studio-workspace {
    grid-template-columns: 380px minmax(0, 1fr);
    align-items: start;
  }

  .studio-panel {
    position: sticky;
    top: 1rem;
    max-height: calc(100vh - 6.5rem);
    overflow: auto;
  }
}

@media (max-width: 1023px) {
  .studio-public-bar {
    flex-direction: column;
    align-items: flex-start;
  }

  textarea,
  input,
  button,
  a {
    font-size: 16px;
  }
}
</style>
