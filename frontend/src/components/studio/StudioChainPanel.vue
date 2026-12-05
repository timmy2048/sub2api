<template>
  <div class="studio-chains">
    <p v-if="errorText" class="studio-chain-alert" role="alert" data-testid="studio-chain-error">{{ errorText }}</p>

    <!-- Workspace header: one short concept line plus the four steps,
      with the current step lit. Shown while a chain is open or a video
      is being continued from; the list below has no steps to show. -->
    <div v-if="selectedChain || sourceVideo" class="studio-chain-workspace" data-testid="studio-chain-workspace">
      <p class="studio-chain-concept">{{ t('studio.chains.concept') }}</p>
      <ol class="studio-chain-steps" data-testid="studio-chain-steps">
        <li
          v-for="(step, index) in chainSteps"
          :key="step"
          :class="{ 'is-current': index === currentStep }"
          :aria-current="index === currentStep ? 'step' : undefined"
        >{{ t(`studio.chains.steps.${step}`) }}</li>
      </ol>
    </div>

    <!-- Chain detail: one chain open at a time. While a segment is
      generating the panel polls the chain; when a segment completes the
      chain lands in awaiting_confirmation and polling stops, and the user
      decides: confirm ("满意，继续") to generate the next segment, or
      regenerate this one. The completed segment itself is "done" — the
      backend never puts a segment in "awaiting_confirmation" — so the
      buttons live on the current done segment while the chain awaits.
      The final segment's video IS the cumulative film, so there is no
      separate assemble step — it also appears in 我的作品.
      When the chain waits on its LAST segment, the user can also write
      the next segment right here ("满意，继续拍下一段", appended then
      confirmed) or finish the chain ("完成", free). -->
    <div v-if="selectedChain" class="studio-chain-detail" data-testid="studio-chain-detail">
      <div class="studio-chain-detail-head">
        <button type="button" data-testid="studio-chain-back" @click="backToList">{{ t('studio.chains.back') }}</button>
        <span class="studio-chain-status">{{ chainStatusLabel(selectedChain.status) }}</span>
      </div>
      <p class="studio-chain-progress" data-testid="studio-chain-progress">{{ progressText(selectedChain) }}</p>
      <p v-if="selectedChain.status === 'active'" class="studio-chain-note">{{ generatingNote(selectedChain) }}</p>
      <p class="studio-chain-spent tabular-nums" data-testid="studio-chain-spent">{{ spentLine(selectedChain) }}</p>
      <p v-if="selectedChain.status === 'completed'" class="studio-chain-note">{{ t('studio.chains.completedNote') }}</p>
      <p v-else-if="selectedChain.status === 'stopped'" class="studio-chain-note">{{ t('studio.chains.stoppedNote') }}</p>
      <p v-else-if="selectedChain.status === 'failed'" class="studio-chain-note">{{ t('studio.chains.failedNote') }}</p>

      <article
        v-for="segment in selectedChain.segments"
        :key="segment.index"
        class="studio-chain-segment"
        :data-testid="`studio-chain-segment-${segment.index}`"
      >
        <div class="studio-chain-segment-head">
          <strong>{{ t('studio.chains.segmentLabel', { index: segment.index + 1 }) }}</strong>
          <span>{{ segmentStatusLabel(segment.status) }}</span>
        </div>
        <p class="studio-chain-segment-text">{{ segment.text }}</p>
        <p v-if="segment.status === 'failed'" class="studio-chain-segment-error">{{ t('studio.chains.segmentFailedNote') }}</p>
        <p v-if="segment.error" class="studio-chain-segment-error">{{ segment.error }}</p>
        <div v-if="segmentVideo(segment)" class="studio-chain-video">
          <video
            v-if="!videoFailed[segment.video_id ?? '']"
            controls
            preload="metadata"
            :src="segmentVideo(segment)?.media_url"
            :data-testid="`studio-chain-player-${segment.index}`"
            @error="onVideoError(segment.video_id ?? '')"
          />
          <button
            v-else
            type="button"
            class="studio-chain-video-cover"
            :aria-label="t('studio.actions.openToView')"
            :data-testid="`studio-chain-video-${segment.index}`"
            @click="openMedia(segmentVideo(segment))"
          >
            <span class="studio-chain-video-cover-icon" aria-hidden="true">▶</span>
            <span class="studio-chain-video-cover-label">{{ t('studio.actions.openToView') }}</span>
          </button>
        </div>
        <div class="studio-chain-segment-actions">
          <!-- The `segment.status === 'awaiting_confirmation'` branch is
            kept for the older shape, which the backend never produces
            today: a segment in that state is the current one awaiting a
            decision, just like a done segment while the chain awaits. -->
          <template v-if="segment.status === 'awaiting_confirmation' || isAwaitingCurrentSegment(segment)">
            <template v-if="!isLastSegment(selectedChain)">
              <button
                type="button"
                class="studio-chain-confirm"
                data-testid="studio-chain-confirm"
                :disabled="actionBusy"
                @click="confirmCurrent"
              >{{ t('studio.chains.confirm') }}</button>
              <button
                v-if="!segment.source_video"
                type="button"
                data-testid="studio-chain-regenerate"
                :disabled="actionBusy"
                @click="regenerateSegment(segment.index)"
              >{{ t('studio.chains.regenerate') }}</button>
            </template>
            <template v-else>
              <button
                type="button"
                class="studio-chain-confirm"
                data-testid="studio-chain-finish"
                :disabled="actionBusy"
                @click="confirmCurrent"
              >{{ t('studio.chains.finish') }}</button>
              <button
                v-if="!segment.source_video"
                type="button"
                data-testid="studio-chain-regenerate"
                :disabled="actionBusy"
                @click="regenerateSegment(segment.index)"
              >{{ t('studio.chains.regenerate') }}</button>
            </template>
          </template>
          <button
            v-else-if="segment.status === 'failed' && !segment.source_video"
            type="button"
            :data-testid="`studio-chain-regenerate-${segment.index}`"
            :disabled="actionBusy"
            @click="regenerateSegment(segment.index)"
          >{{ t('studio.chains.regenerate') }}</button>
        </div>
      </article>

      <!-- Write the next segment, one at a time: only while the chain
        waits on its last segment with room to grow. -->
      <div v-if="showNextWriter" class="studio-chain-next" data-testid="studio-chain-next">
        <label class="studio-chain-label" for="studio-chain-next-input">{{ t('studio.chains.nextSegmentLabel') }}</label>
        <textarea
          id="studio-chain-next-input"
          v-model="nextSegmentText"
          rows="2"
          :maxlength="STUDIO_CHAIN_SEGMENT_MAX_CHARS"
          :placeholder="t('studio.chains.nextSegmentPlaceholder')"
          data-testid="studio-chain-next-input"
        />
        <div class="studio-chain-next-actions">
          <button
            type="button"
            data-testid="studio-chain-fill-example"
            :disabled="actionBusy"
            @click="fillExample"
          >{{ t('studio.chains.fillExample') }}</button>
          <button
            type="button"
            class="studio-chain-confirm"
            data-testid="studio-chain-continue-next"
            :disabled="actionBusy"
            @click="confirmAndContinue"
          >{{ t('studio.chains.continueNext') }}</button>
        </div>
      </div>

      <button
        v-if="selectedChain.status === 'active' || selectedChain.status === 'awaiting_confirmation'"
        type="button"
        class="studio-chain-stop"
        data-testid="studio-chain-stop"
        :disabled="actionBusy"
        @click="stopChain"
      >{{ t('studio.chains.stop') }}</button>
    </div>

    <!-- From-video composer: the user came here from a finished video in
      我的作品. Segment 1 IS that video (done, $0); they write the next
      segment and start continuing. -->
    <div v-else-if="sourceVideo" class="studio-chain-composer" data-testid="studio-chain-composer">
      <div class="studio-chain-detail-head">
        <button type="button" data-testid="studio-chain-back" @click="dismissComposer">{{ t('studio.chains.back') }}</button>
        <span class="studio-chain-status">{{ t('studio.chains.sourceFree') }}</span>
      </div>
      <div class="studio-chain-video">
        <video
          v-if="!videoFailed[sourceVideo.id]"
          controls
          preload="metadata"
          :src="sourceVideo.media_url"
          data-testid="studio-chain-source-player"
          @error="onVideoError(sourceVideo.id)"
        />
        <button
          v-else
          type="button"
          class="studio-chain-video-cover"
          :aria-label="t('studio.actions.openToView')"
          :data-testid="`studio-chain-video-source`"
          @click="openMedia(sourceVideo)"
        >
          <span class="studio-chain-video-cover-icon" aria-hidden="true">▶</span>
          <span class="studio-chain-video-cover-label">{{ t('studio.actions.openToView') }}</span>
        </button>
      </div>
      <p class="studio-chain-spent tabular-nums" data-testid="studio-chain-spent">{{ t('studio.chains.spent', { spent: '$0.00', remaining: STUDIO_CHAIN_MAX_SEGMENTS - 1 }) }}</p>
      <label class="studio-chain-label" for="studio-chain-composer-input">{{ t('studio.chains.nextSegmentLabel') }}</label>
      <textarea
        id="studio-chain-composer-input"
        v-model="nextSegmentText"
        rows="2"
        :maxlength="STUDIO_CHAIN_SEGMENT_MAX_CHARS"
        :placeholder="t('studio.chains.nextSegmentPlaceholder')"
        data-testid="studio-chain-composer-input"
      />
      <div class="studio-chain-next-actions">
        <button
          type="button"
          data-testid="studio-chain-fill-example"
          :disabled="composerBusy"
          @click="fillExample"
        >{{ t('studio.chains.fillExample') }}</button>
        <button
          type="button"
          class="studio-chain-create"
          data-testid="studio-chain-start-continue"
          :disabled="composerBusy"
          @click="startFromVideo"
        >{{ t('studio.chains.startContinue') }}</button>
      </div>
    </div>

    <!-- List only: chains are made from a finished video (我的作品 →
      「续拍成长片」), never from typed segments here. An old chain made
      before the merge still opens from this list and keeps working. -->
    <div v-else class="studio-chain-list-wrap" data-testid="studio-chain-list">
      <p class="studio-chain-list-title">{{ t('studio.chains.listTitle') }}</p>
      <p v-if="chainsError" class="studio-chain-alert" role="alert">
        {{ t('studio.chains.loadError') }}
        <button type="button" @click="loadChains">{{ t('studio.chains.retry') }}</button>
      </p>
      <p v-else-if="chains.length === 0" class="studio-chain-note">{{ t('studio.chains.empty') }}</p>
      <div v-else class="studio-chain-list">
        <button
          v-for="chain in chains"
          :key="chain.id"
          type="button"
          class="studio-chain-item"
          :data-testid="`studio-chain-item-${chain.id}`"
          @click="selectChain(chain)"
        >
          <strong>{{ t('studio.chains.segmentLabel', { index: chain.current_index + 1 }) }} / {{ chain.target_steps }}</strong>
          <span>{{ chainStatusLabel(chain.status) }}</span>
          <small>{{ formatChainDate(chain.created_at) }}</small>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  appendStudioChainSegment,
  confirmStudioChain,
  createChainFromVideo,
  getStudioChain,
  listStudioChains,
  regenerateStudioChainSegment,
  stopStudioChain,
  STUDIO_CHAIN_MAX_SEGMENTS,
  STUDIO_CHAIN_SEGMENT_MAX_CHARS,
  STUDIO_CHAIN_SEGMENT_PRICE,
  type StudioChain,
  type StudioChainSegment,
  type StudioChainStatus,
  type StudioChainSegmentStatus,
  type StudioCreation,
} from '@/api/studio'

const props = defineProps<{
  creations: StudioCreation[]
  sourceVideo: StudioCreation | null
}>()

const emit = defineEmits<{
  (event: 'clear-source-video'): void
  (event: 'refresh-creations'): void
}>()

const { t, locale } = useI18n()

const chainSteps = ['write', 'generate', 'watch', 'decide'] as const

const chains = ref<StudioChain[]>([])
const chainsError = ref(false)
const selectedChain = ref<StudioChain | null>(null)
const nextSegmentText = ref('')
const composerBusy = ref(false)
const actionBusy = ref(false)
const errorText = ref('')
const videoFailed = ref<Record<string, boolean>>({})
let pollTimer = 0

/* A segment video is looked up in 我的作品 by its video id: the final
 * segment's video is the cumulative film, so it is already a creation the
 * user can open. A video id the list does not know yet (list not loaded,
 * or the backend returning an id before the creation lands) simply shows
 * no preview instead of a broken cover. */
function segmentVideo(segment: StudioChainSegment): StudioCreation | null {
  if (!segment.video_id) return null
  return props.creations.find((item) => item.id === segment.video_id && !!item.media_url) ?? null
}

function onVideoError(videoId: string) {
  if (!videoId) return
  videoFailed.value = { ...videoFailed.value, [videoId]: true }
}

/* The live awaiting state: the backend marks a completed segment "done"
 * and the chain "awaiting_confirmation", so the confirm / regenerate
 * buttons live on the current done segment while the chain awaits. A
 * done segment that is not current (an earlier segment, already confirmed
 * past) gets no buttons. The `segment.status === 'awaiting_confirmation'`
 * branch in the template is kept for the older shape, which the backend
 * never produces today. */
function isAwaitingCurrentSegment(segment: StudioChainSegment): boolean {
  const chain = selectedChain.value
  return !!chain
    && chain.status === 'awaiting_confirmation'
    && segment.index === chain.current_index
    && segment.status === 'done'
}

function isLastSegment(chain: StudioChain): boolean {
  return chain.current_index >= chain.segments.length - 1
}

/* The next-segment writer shows only while the chain waits on its last
 * segment with room to grow: earlier segments already have a next one
 * written, and a full chain (6 segments) cannot grow. */
function canAppend(chain: StudioChain): boolean {
  return chain.status === 'awaiting_confirmation'
    && isLastSegment(chain)
    && chain.segments.length < STUDIO_CHAIN_MAX_SEGMENTS
}

const showNextWriter = computed(() => {
  const chain = selectedChain.value
  return !!chain && canAppend(chain)
})

const currentStep = computed(() => {
  const chain = selectedChain.value
  if (!chain) return 0
  switch (chain.status) {
    case 'active': return 1
    case 'awaiting_confirmation': return 2
    default: return 3
  }
})

function openMedia(item: StudioCreation | null) {
  if (!item?.media_url) return
  window.open(item.media_url, '_blank', 'noopener')
}

/* List dates are shown as local date + time ("2026-12-04 18:46"), never
 * the raw ISO timestamp the API returns. The digits come from Intl so
 * they follow the page language; the order is fixed so the shape is the
 * same in every locale. */
function formatChainDate(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const parts = new Intl.DateTimeFormat(locale.value, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(date)
  const get = (type: string) => parts.find((part) => part.type === type)?.value ?? ''
  return `${get('year')}-${get('month')}-${get('day')} ${get('hour')}:${get('minute')}`
}

function chainStatusLabel(status: StudioChainStatus): string {
  switch (status) {
    case 'active': return t('studio.chains.chainStatus.active')
    case 'awaiting_confirmation': return t('studio.chains.chainStatus.awaiting_confirmation')
    case 'completed': return t('studio.chains.chainStatus.completed')
    case 'failed': return t('studio.chains.chainStatus.failed')
    case 'stopped': return t('studio.chains.chainStatus.stopped')
  }
}

function segmentStatusLabel(status: StudioChainSegmentStatus): string {
  switch (status) {
    case 'pending': return t('studio.chains.segmentStatus.pending')
    case 'generating': return t('studio.chains.segmentStatus.generating')
    case 'awaiting_confirmation': return t('studio.chains.segmentStatus.awaiting_confirmation')
    case 'done': return t('studio.chains.segmentStatus.done')
    case 'failed': return t('studio.chains.segmentStatus.failed')
  }
}

function progressText(chain: StudioChain): string {
  if (chain.status === 'active') {
    return t('studio.chains.progress', { current: chain.current_index + 1, total: chain.target_steps })
  }
  if (chain.status === 'awaiting_confirmation') {
    return t('studio.chains.waiting', { current: chain.current_index + 1, total: chain.target_steps })
  }
  return chainStatusLabel(chain.status)
}

/* Plain-language wait: the first segment of an old text-first chain is a
 * fresh generation (~1 minute); every continuation is an extend of the
 * previous footage (~2–4 minutes). */
function generatingNote(chain: StudioChain): string {
  return chain.current_index === 0 && !chain.segments[0]?.source_video
    ? t('studio.chains.generatingFirst')
    : t('studio.chains.generatingContinue')
}

/* Spent so far, in plain money: every non-source segment that was charged
 * and not refunded — generating, done, or awaiting — costs $0.15. Failed
 * segments are refunded, pending ones not charged yet, and the source
 * video of a from-video chain costs $0. Remaining is the room left to
 * grow into (6 segments total, source included). */
function spentLine(chain: StudioChain): string {
  const charged = chain.segments.filter((segment) => !segment.source_video
    && (segment.status === 'generating' || segment.status === 'done' || segment.status === 'awaiting_confirmation')).length
  const spent = `$${(charged * STUDIO_CHAIN_SEGMENT_PRICE).toFixed(2)}`
  return t('studio.chains.spent', { spent, remaining: STUDIO_CHAIN_MAX_SEGMENTS - chain.segments.length })
}

function fillExample() {
  nextSegmentText.value = t('studio.chains.nextSegmentExample')
}

function upsertChain(chain: StudioChain) {
  const index = chains.value.findIndex((item) => item.id === chain.id)
  if (index >= 0) chains.value[index] = chain
  else chains.value.unshift(chain)
}

function stopPolling() {
  window.clearInterval(pollTimer)
  pollTimer = 0
}

/* While segment 1 (or a regenerated/confirmed next segment) is
 * generating, the chain status is 'active': poll every 5s until it
 * lands in awaiting_confirmation or a terminal state. A failed poll
 * stops polling silently — the user can still act on the last known
 * state, and reopening the chain reloads it. When polling stops because
 * a segment finished, the parent reloads 我的作品 so the new video is
 * there for the inline player to find. */
function maybeStartPolling(chain: StudioChain) {
  stopPolling()
  if (chain.status !== 'active') return
  pollTimer = window.setInterval(async () => {
    try {
      const next = await getStudioChain(chain.id)
      selectedChain.value = next
      upsertChain(next)
      if (next.status !== 'active') {
        stopPolling()
        emit('refresh-creations')
      }
    } catch {
      stopPolling()
    }
  }, 5000)
}

async function loadChains(): Promise<void> {
  chainsError.value = false
  try {
    chains.value = await listStudioChains()
  } catch {
    chainsError.value = true
  }
}

async function selectChain(chain: StudioChain): Promise<void> {
  errorText.value = ''
  try {
    const fresh = await getStudioChain(chain.id)
    selectedChain.value = fresh
    upsertChain(fresh)
    maybeStartPolling(fresh)
  } catch {
    errorText.value = t('studio.chains.loadError')
  }
}

async function backToList(): Promise<void> {
  stopPolling()
  selectedChain.value = null
  await loadChains()
}

function dismissComposer(): void {
  emit('clear-source-video')
}

/* Start continuing from a finished video: create the chain with the
 * written next segment, then confirm at once so the first continuation
 * starts generating — the user already wrote it and asked to continue.
 * If the confirm fails, the chain stays open in awaiting_confirmation
 * and the user can press 满意，继续 by hand. */
async function startFromVideo(): Promise<void> {
  const source = props.sourceVideo
  const text = nextSegmentText.value.trim()
  if (!source || !text) {
    errorText.value = t('studio.chains.createError')
    return
  }
  errorText.value = ''
  composerBusy.value = true
  try {
    const created = await createChainFromVideo({ videoId: source.id, segments: [text] })
    upsertChain(created)
    nextSegmentText.value = ''
    emit('clear-source-video')
    try {
      const next = await confirmStudioChain(created.id)
      selectedChain.value = next
      upsertChain(next)
      maybeStartPolling(next)
    } catch (error) {
      selectedChain.value = created
      const status = (error as { status?: number }).status
      errorText.value = status === 409
        ? t('studio.chains.confirmError')
        : t('studio.errorGeneric')
    }
  } catch (error) {
    errorText.value = (error as { message?: string }).message || t('studio.chains.fromVideoFailed')
  } finally {
    composerBusy.value = false
  }
}

async function confirmCurrent(): Promise<void> {
  const chain = selectedChain.value
  if (!chain || actionBusy.value) return
  errorText.value = ''
  actionBusy.value = true
  try {
    const next = await confirmStudioChain(chain.id)
    selectedChain.value = next
    upsertChain(next)
    maybeStartPolling(next)
  } catch (error) {
    /* 409 means the current segment is not awaiting confirmation
     * (already confirmed elsewhere, or the chain moved on): say so
     * plainly instead of a generic failure. */
    const status = (error as { status?: number }).status
    errorText.value = status === 409
      ? t('studio.chains.confirmError')
      : t('studio.errorGeneric')
  } finally {
    actionBusy.value = false
  }
}

/* "满意，继续拍下一段": append the written next segment, then confirm
 * so it starts generating. If the append landed but the confirm failed,
 * reload the chain so the appended segment shows and the user can
 * confirm (or finish) by hand. */
async function confirmAndContinue(): Promise<void> {
  const chain = selectedChain.value
  if (!chain || actionBusy.value) return
  const text = nextSegmentText.value.trim()
  if (!text) {
    errorText.value = t('studio.chains.createError')
    return
  }
  errorText.value = ''
  actionBusy.value = true
  try {
    await appendStudioChainSegment(chain.id, text)
    nextSegmentText.value = ''
    const next = await confirmStudioChain(chain.id)
    selectedChain.value = next
    upsertChain(next)
    maybeStartPolling(next)
  } catch (error) {
    try {
      const fresh = await getStudioChain(chain.id)
      selectedChain.value = fresh
      upsertChain(fresh)
    } catch {
      /* Keep the last known state; the user can retry from it. */
    }
    const status = (error as { status?: number }).status
    errorText.value = status === 409
      ? t('studio.chains.confirmError')
      : t('studio.errorGeneric')
  } finally {
    actionBusy.value = false
  }
}

async function regenerateSegment(index: number): Promise<void> {
  const chain = selectedChain.value
  if (!chain || actionBusy.value) return
  errorText.value = ''
  actionBusy.value = true
  try {
    const next = await regenerateStudioChainSegment(chain.id, index)
    selectedChain.value = next
    upsertChain(next)
    maybeStartPolling(next)
  } catch (error) {
    errorText.value = (error as { message?: string }).message || t('studio.errorGeneric')
  } finally {
    actionBusy.value = false
  }
}

async function stopChain(): Promise<void> {
  const chain = selectedChain.value
  if (!chain || actionBusy.value) return
  errorText.value = ''
  actionBusy.value = true
  try {
    const next = await stopStudioChain(chain.id)
    selectedChain.value = next
    upsertChain(next)
    stopPolling()
  } catch (error) {
    errorText.value = (error as { message?: string }).message || t('studio.errorGeneric')
  } finally {
    actionBusy.value = false
  }
}

/* Opening a video to continue from resets the workspace to the composer:
 * the chain list keeps the open chain, so the user can go back to it. */
watch(() => props.sourceVideo, (video) => {
  if (!video) return
  stopPolling()
  selectedChain.value = null
  nextSegmentText.value = ''
})

onMounted(async () => {
  await loadChains()
})

onBeforeUnmount(() => {
  stopPolling()
})
</script>

<style scoped>
.studio-chains {
  display: grid;
  gap: 0.75rem;
  align-content: start;
}

.studio-chain-alert {
  margin: 0;
  padding: 0.7rem 0.8rem;
  border-radius: 0.8rem;
  background: rgba(120, 53, 15, 0.08);
  font-size: 0.8125rem;
}

:global(.dark) .studio-chain-alert {
  background: rgba(251, 191, 36, 0.12);
}

.studio-chain-alert button {
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.35rem 0.55rem;
  font: inherit;
  font-size: 0.8125rem;
}

.studio-chain-note {
  margin: 0;
  color: #71717a;
  font-size: 0.8125rem;
}

:global(.dark) .studio-chain-note {
  color: #a1a1aa;
}

.studio-chain-concept {
  margin: 0;
  font-size: 0.8125rem;
  font-weight: 600;
}

.studio-chain-steps {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  margin: 0.5rem 0 0;
  padding: 0;
  list-style: none;
}

.studio-chain-steps li {
  border: 1px solid rgba(24, 24, 27, 0.12);
  border-radius: 0.8rem;
  padding: 0.35rem 0.6rem;
  color: #71717a;
  font-size: 0.8125rem;
}

:global(.dark) .studio-chain-steps li {
  color: #a1a1aa;
}

.studio-chain-steps li.is-current {
  border-color: #18181b;
  background: #18181b;
  color: #fafafa;
}

:global(.dark) .studio-chain-steps li.is-current {
  border-color: #f4f4f5;
  background: #f4f4f5;
  color: #18181b;
}

.studio-chain-label {
  display: flex;
  justify-content: space-between;
  margin: 0.85rem 0 0.4rem;
  font-size: 0.8125rem;
}

.studio-chain-spent {
  margin: 0;
  color: #71717a;
  font-size: 0.8125rem;
}

:global(.dark) .studio-chain-spent {
  color: #a1a1aa;
}

.studio-chain-list-title {
  margin: 1rem 0 0;
  font-size: 0.8125rem;
  font-weight: 600;
}

.studio-chain-list {
  display: grid;
  gap: 0.5rem;
}

.studio-chain-item {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem 0.7rem;
  align-items: baseline;
  text-align: left;
  border: 1px solid rgba(24, 24, 27, 0.1);
  border-radius: 1rem;
  background: rgba(255, 255, 255, 0.72);
  color: inherit;
  padding: 0.6rem 0.75rem;
  font: inherit;
  cursor: pointer;
}

.studio-chain-item small {
  color: #71717a;
  font-size: 0.75rem;
}

:global(.dark) .studio-chain-item small {
  color: #a1a1aa;
}

:global(.dark) .studio-chain-item {
  border-color: rgba(255, 255, 255, 0.08);
  background: #1c1c1f;
}

.studio-chain-detail,
.studio-chain-composer {
  display: grid;
  gap: 0.75rem;
  align-content: start;
}

.studio-chain-detail-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 0.5rem;
}

.studio-chain-detail-head button {
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  font: inherit;
}

.studio-chain-status {
  color: #71717a;
  font-size: 0.8125rem;
}

:global(.dark) .studio-chain-status {
  color: #a1a1aa;
}

.studio-chain-progress {
  margin: 0;
  font-weight: 600;
}

.studio-chain-segment {
  display: grid;
  gap: 0.5rem;
  border: 1px solid rgba(24, 24, 27, 0.1);
  border-radius: 1rem;
  background: rgba(255, 255, 255, 0.72);
  padding: 0.75rem;
}

:global(.dark) .studio-chain-segment {
  border-color: rgba(255, 255, 255, 0.08);
  background: #1c1c1f;
}

.studio-chain-segment-head {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.8125rem;
}

.studio-chain-segment-head span {
  color: #71717a;
}

:global(.dark) .studio-chain-segment-head span {
  color: #a1a1aa;
}

.studio-chain-segment-text {
  margin: 0;
  font-size: 0.8125rem;
}

.studio-chain-segment-error {
  margin: 0;
  color: #b91c1c;
  font-size: 0.8125rem;
}

:global(.dark) .studio-chain-segment-error {
  color: #f87171;
}

/* A finished segment plays inline. If the in-page player errors (the
 * browser-side playback issue that made PR #32 drop in-site playback),
 * it falls back to the old cover button that opens the original file in
 * a new tab. */
.studio-chain-video {
  display: grid;
}

.studio-chain-video video {
  width: 100%;
  max-height: 22rem;
  border-radius: 0.8rem;
  background: #000;
}

.studio-chain-video-cover {
  position: relative;
  display: grid;
  place-items: center;
  width: 100%;
  height: 8.5rem;
  border: 0;
  border-radius: 0.8rem;
  padding: 0;
  overflow: hidden;
  background: rgba(24, 24, 27, 0.06);
  color: inherit;
  cursor: pointer;
}

.studio-chain-video-cover-icon {
  font-size: 2rem;
  line-height: 1;
  color: #71717a;
}

.studio-chain-video-cover-label {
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

.studio-chain-segment-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}

.studio-chain-segment-actions button,
.studio-chain-stop {
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  font: inherit;
  white-space: nowrap;
}

.studio-chain-segment-actions .studio-chain-confirm,
.studio-chain-next-actions .studio-chain-confirm {
  border-color: #18181b;
  background: #18181b;
  color: #fafafa;
}

:global(.dark) .studio-chain-segment-actions .studio-chain-confirm,
:global(.dark) .studio-chain-next-actions .studio-chain-confirm {
  border-color: #f4f4f5;
  background: #f4f4f5;
  color: #18181b;
}

.studio-chain-stop {
  justify-self: start;
}

.studio-chain-next {
  display: grid;
  gap: 0.5rem;
  border: 1px solid rgba(24, 24, 27, 0.1);
  border-radius: 1rem;
  background: rgba(255, 255, 255, 0.72);
  padding: 0.75rem;
}

:global(.dark) .studio-chain-next {
  border-color: rgba(255, 255, 255, 0.08);
  background: #1c1c1f;
}

.studio-chain-next .studio-chain-label {
  margin: 0;
}

.studio-chain-next textarea,
.studio-chain-composer textarea {
  width: 100%;
  box-sizing: border-box;
  font: inherit;
  font-size: 16px;
  border-radius: 0.9rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  padding: 0.55rem 0.8rem;
  resize: vertical;
}

.studio-chain-next-actions {
  display: flex;
  gap: 0.5rem;
}

.studio-chain-next-actions button {
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  font: inherit;
}

.studio-chain-next-actions button:disabled,
.studio-chain-segment-actions button:disabled,
.studio-chain-stop:disabled {
  opacity: 0.45;
}

.studio-chain-composer .studio-chain-create {
  border: 1px solid #18181b;
  border-radius: 0.8rem;
  background: #18181b;
  color: #fafafa;
  padding: 0.45rem 0.7rem;
  font: inherit;
}

:global(.dark) .studio-chain-composer .studio-chain-create {
  border-color: #f4f4f5;
  background: #f4f4f5;
  color: #18181b;
}
</style>
