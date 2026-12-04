<template>
  <div class="studio-chains">
    <p v-if="errorText" class="studio-chain-alert" role="alert" data-testid="studio-chain-error">{{ errorText }}</p>

    <!-- Chain detail: one chain open at a time. While a segment is
      generating the panel polls the chain; when a segment completes the
      chain lands in awaiting_confirmation and polling stops, and the user
      decides: confirm ("满意，继续") to generate the next segment, or
      regenerate this one. The completed segment itself is "done" — the
      backend never puts a segment in "awaiting_confirmation" — so the
      buttons live on the current done segment while the chain awaits.
      The final segment's video IS the cumulative film, so there is no
      separate assemble step — it also appears in 我的作品. -->
    <div v-if="selectedChain" class="studio-chain-detail" data-testid="studio-chain-detail">
      <div class="studio-chain-detail-head">
        <button type="button" data-testid="studio-chain-back" @click="backToList">{{ t('studio.chains.back') }}</button>
        <span class="studio-chain-status">{{ chainStatusLabel(selectedChain.status) }}</span>
      </div>
      <p class="studio-chain-progress" data-testid="studio-chain-progress">{{ progressText(selectedChain) }}</p>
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
        <p v-if="segment.error" class="studio-chain-segment-error">{{ segment.error }}</p>
        <button
          v-if="segmentVideo(segment)"
          type="button"
          class="studio-chain-video-cover"
          :aria-label="t('studio.actions.openToView')"
          :data-testid="`studio-chain-video-${segment.index}`"
          @click="openMedia(segmentVideo(segment))"
        >
          <img v-if="segmentVideo(segment)?.reference_image_url" :src="segmentVideo(segment)?.reference_image_url" alt="" />
          <span v-else class="studio-chain-video-cover-icon" aria-hidden="true">▶</span>
          <span class="studio-chain-video-cover-label">{{ t('studio.actions.openToView') }}</span>
        </button>
        <div class="studio-chain-segment-actions">
          <template v-if="segment.status === 'awaiting_confirmation' || isAwaitingCurrentSegment(segment)">
            <button
              type="button"
              class="studio-chain-confirm"
              data-testid="studio-chain-confirm"
              :disabled="actionBusy"
              @click="confirmCurrent"
            >{{ t('studio.chains.confirm') }}</button>
            <button
              type="button"
              data-testid="studio-chain-regenerate"
              :disabled="actionBusy"
              @click="regenerateSegment(segment.index)"
            >{{ t('studio.chains.regenerate') }}</button>
          </template>
          <button
            v-else-if="segment.status === 'failed'"
            type="button"
            :data-testid="`studio-chain-regenerate-${segment.index}`"
            :disabled="actionBusy"
            @click="regenerateSegment(segment.index)"
          >{{ t('studio.chains.regenerate') }}</button>
        </div>
      </article>

      <button
        v-if="selectedChain.status === 'active' || selectedChain.status === 'awaiting_confirmation'"
        type="button"
        class="studio-chain-stop"
        data-testid="studio-chain-stop"
        :disabled="actionBusy"
        @click="stopChain"
      >{{ t('studio.chains.stop') }}</button>
    </div>

    <!-- Editor + list: the chain is built up front (1–6 one-line segments,
      in generation order), then segment 1 starts on create. Editing is
      disabled while a chain is being created; an active chain is followed
      from its detail view instead. -->
    <div v-else class="studio-chain-editor" data-testid="studio-chain-editor">
      <div class="studio-chain-field">
        <label class="studio-chain-label" for="studio-chain-character">{{ t('studio.chains.character') }}</label>
        <select
          id="studio-chain-character"
          v-model="selectedCharacterId"
          data-testid="studio-chain-character"
        >
          <option value="">{{ t('studio.chains.characterNone') }}</option>
          <option v-for="profile in characters" :key="profile.id" :value="profile.id">{{ profile.name }}</option>
        </select>
      </div>

      <div class="studio-chain-segments">
        <div
          v-for="(text, index) in segmentTexts"
          :key="index"
          class="studio-chain-segment-row"
        >
          <span class="studio-chain-segment-num" aria-hidden="true">{{ index + 1 }}</span>
          <input
            type="text"
            :value="text"
            :data-testid="`studio-chain-segment-input-${index}`"
            :placeholder="t('studio.chains.segmentPlaceholder')"
            :maxlength="STUDIO_CHAIN_SEGMENT_MAX_CHARS"
            :aria-label="t('studio.chains.segmentLabel', { index: index + 1 })"
            @input="segmentTexts[index] = ($event.target as HTMLInputElement).value"
          />
          <button
            type="button"
            :data-testid="`studio-chain-segment-remove-${index}`"
            :disabled="segmentTexts.length <= 1"
            :aria-label="t('studio.chains.removeSegment')"
            @click="removeSegment(index)"
          >×</button>
        </div>
      </div>

      <p class="studio-chain-target" data-testid="studio-chain-target">
        {{ t('studio.chains.target', { count: segmentTexts.length, seconds: segmentTexts.length * 10 }) }}
      </p>
      <div class="studio-chain-editor-actions">
        <button
          type="button"
          data-testid="studio-chain-add-segment"
          :disabled="segmentTexts.length >= STUDIO_CHAIN_MAX_SEGMENTS"
          @click="addSegment"
        >{{ t('studio.chains.addSegment') }}</button>
        <button
          type="button"
          class="studio-chain-create"
          data-testid="studio-chain-create"
          :disabled="creating"
          @click="createChain"
        >{{ t('studio.chains.create') }}</button>
      </div>
      <p class="studio-chain-note">{{ t('studio.chains.priceNote') }}</p>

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
          <small>{{ chain.created_at }}</small>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  confirmStudioChain,
  createStudioChain,
  getStudioChain,
  listStudioChains,
  regenerateStudioChainSegment,
  stopStudioChain,
  STUDIO_CHAIN_MAX_SEGMENTS,
  STUDIO_CHAIN_SEGMENT_MAX_CHARS,
  type StudioChain,
  type StudioChainSegment,
  type StudioChainStatus,
  type StudioChainSegmentStatus,
  type StudioCreation,
} from '@/api/studio'
import type { StudioCharacterProfile } from '@/config/studioCharacters'

const props = defineProps<{
  characters: StudioCharacterProfile[]
  creations: StudioCreation[]
}>()

const { t } = useI18n()

const chains = ref<StudioChain[]>([])
const chainsError = ref(false)
const selectedChain = ref<StudioChain | null>(null)
const selectedCharacterId = ref('')
const segmentTexts = ref<string[]>([''])
const creating = ref(false)
const actionBusy = ref(false)
const errorText = ref('')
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

function openMedia(item: StudioCreation | null) {
  if (!item?.media_url) return
  window.open(item.media_url, '_blank', 'noopener')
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

function addSegment() {
  if (segmentTexts.value.length >= STUDIO_CHAIN_MAX_SEGMENTS) return
  segmentTexts.value.push('')
}

function removeSegment(index: number) {
  if (segmentTexts.value.length <= 1) return
  segmentTexts.value.splice(index, 1)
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
 * state, and reopening the chain reloads it. */
function maybeStartPolling(chain: StudioChain) {
  stopPolling()
  if (chain.status !== 'active') return
  pollTimer = window.setInterval(async () => {
    try {
      const next = await getStudioChain(chain.id)
      selectedChain.value = next
      upsertChain(next)
      if (next.status !== 'active') stopPolling()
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

async function createChain(): Promise<void> {
  errorText.value = ''
  const segments = segmentTexts.value.map((text) => text.trim()).filter(Boolean)
  if (segments.length === 0) {
    errorText.value = t('studio.chains.createError')
    return
  }
  creating.value = true
  try {
    const chain = await createStudioChain({
      characterId: selectedCharacterId.value || null,
      segments,
    })
    upsertChain(chain)
    selectedChain.value = chain
    maybeStartPolling(chain)
  } catch {
    errorText.value = t('studio.chains.createFailed')
  } finally {
    creating.value = false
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

.studio-chain-label {
  display: flex;
  justify-content: space-between;
  margin: 0.85rem 0 0.4rem;
  font-size: 0.8125rem;
}

.studio-chain-field select {
  width: 100%;
  font: inherit;
  font-size: 16px;
  border-radius: 0.9rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  padding: 0.55rem 0.8rem;
}

.studio-chain-segments {
  display: grid;
  gap: 0.5rem;
  margin-top: 0.85rem;
}

.studio-chain-segment-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.studio-chain-segment-num {
  flex: 0 0 auto;
  width: 1.5rem;
  text-align: center;
  color: #71717a;
  font-size: 0.8125rem;
}

.studio-chain-segment-row input {
  flex: 1;
  min-width: 0;
  font: inherit;
  font-size: 16px;
  border-radius: 0.9rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  padding: 0.55rem 0.8rem;
}

.studio-chain-segment-row button {
  flex: 0 0 auto;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.35rem 0.6rem;
  font: inherit;
}

.studio-chain-segment-row button:disabled,
.studio-chain-editor-actions button:disabled,
.studio-chain-segment-actions button:disabled,
.studio-chain-stop:disabled {
  opacity: 0.45;
}

.studio-chain-target {
  margin: 0.55rem 0 0;
  color: #71717a;
  font-size: 0.8125rem;
}

.studio-chain-editor-actions {
  display: flex;
  gap: 0.5rem;
  margin-top: 0.8rem;
}

.studio-chain-editor-actions button {
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  font: inherit;
}

.studio-chain-editor-actions .studio-chain-create {
  border-color: #18181b;
  background: #18181b;
  color: #fafafa;
}

:global(.dark) .studio-chain-editor-actions .studio-chain-create {
  border-color: #f4f4f5;
  background: #f4f4f5;
  color: #18181b;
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

:global(.dark) .studio-chain-item {
  border-color: rgba(255, 255, 255, 0.08);
  background: #1c1c1f;
}

.studio-chain-detail {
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

.studio-chain-segment-text {
  margin: 0;
  font-size: 0.8125rem;
}

.studio-chain-segment-error {
  margin: 0;
  color: #b91c1c;
  font-size: 0.8125rem;
}

/* A completed segment video is a clickable cover, not an in-page player:
 * same rule as the stage and history cards (PR #32) — the video opens in
 * a new tab. Shows the first-frame reference when one exists, else a
 * play icon. */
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

.studio-chain-video-cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: top;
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
  flex-wrap: nowrap;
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

.studio-chain-segment-actions .studio-chain-confirm {
  border-color: #18181b;
  background: #18181b;
  color: #fafafa;
}

:global(.dark) .studio-chain-segment-actions .studio-chain-confirm {
  border-color: #f4f4f5;
  background: #f4f4f5;
  color: #18181b;
}

.studio-chain-stop {
  justify-self: start;
}
</style>
