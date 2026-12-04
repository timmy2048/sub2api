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

          <div v-if="lintResult.issues.length > 0" class="studio-lint" data-testid="studio-lint">
            <p class="studio-lint-title">{{ t('studio.lint.title') }}</p>
            <p v-for="issue in lintResult.issues" :key="`${issue.rule}-${issue.term}`" :class="`studio-lint-${issue.severity}`">
              <span>{{ lintIssueText(issue) }}</span>
              <span class="studio-lint-suggestion">{{ lintIssueSuggestion(issue) }}</span>
            </p>
            <p v-if="lintResult.blocked" class="studio-lint-blocked">{{ t('studio.lint.blocked') }}</p>
          </div>
          <p v-else-if="draft.prompt.trim()" class="studio-lint-pass" data-testid="studio-lint-pass">{{ t('studio.lint.pass') }}</p>

          <p class="studio-field">{{ t('studio.chipsLabel') }}</p>
          <div class="studio-chips">
            <button
              v-for="chip in visibleStyleChips"
              :key="chip.id"
              type="button"
              :aria-pressed="isChipActive(chip)"
              :class="{ 'is-selected': isChipActive(chip) }"
              @click="toggleChip(chip)"
            >{{ t(chip.label) }}</button>
          </div>

          <template v-if="draft.mode === 'image'">
            <p class="studio-field">{{ builderFieldLabel('camera') }}</p>
            <div v-for="group in visibleCameraGroups" :key="group.id" class="studio-camera-group">
              <p class="studio-camera-group-label">{{ cameraGroupLabel(group.id) }}</p>
              <div class="studio-camera-chips">
                <button
                  v-for="item in group.items"
                  :key="item.en"
                  type="button"
                  :title="item.note"
                  :aria-pressed="isImageCameraChipActive(item)"
                  :class="{ 'is-selected': isImageCameraChipActive(item) }"
                  @click="toggleImageCameraChip(item)"
                >{{ cameraChipLabel(item) }}</button>
              </div>
            </div>
          </template>

          <template v-if="draft.mode === 'video'">
            <div class="studio-builder">
              <button type="button" class="studio-builder-toggle" :aria-expanded="builderOpen" @click="builderOpen = !builderOpen">
                <span>{{ t('studio.builder.title') }}</span>
                <span aria-hidden="true">{{ builderOpen ? '▾' : '▸' }}</span>
              </button>
              <div v-if="builderOpen" class="studio-builder-body">
                <p class="studio-note">{{ t('studio.builder.guidance') }}</p>
                <div class="studio-builder-tips">
                  <button type="button" class="studio-builder-tips-toggle" data-testid="studio-builder-realism-tips-toggle" :aria-expanded="realismTipsOpen" @click="realismTipsOpen = !realismTipsOpen">
                    <span>{{ t('studio.builder.realismTips.title') }}</span>
                    <span aria-hidden="true">{{ realismTipsOpen ? '▾' : '▸' }}</span>
                  </button>
                  <ul v-if="realismTipsOpen" class="studio-builder-tips-list" data-testid="studio-builder-realism-tips">
                    <li v-for="(tip, index) in realismTips" :key="index">{{ tip }}</li>
                  </ul>
                </div>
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
                    <div v-for="group in visibleCameraGroups" :key="group.id" class="studio-camera-group">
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
                <StudioCharacterPicker
                  :characters="characters"
                  :model-value="draft.selectedCharacterId"
                  :hide-label="true"
                  @update:model-value="selectCharacter($event, 'video')"
                  @new="newCharacter"
                  @edit="editCharacter"
                  @delete="deleteCharacter"
                />
                <p v-if="charactersError" class="studio-alert" role="alert" data-testid="studio-characters-error">
                  {{ t(charactersError) }}
                  <button type="button" @click="loadCharacters">{{ t('studio.characters.retry') }}</button>
                </p>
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

          <template v-if="authenticated && draft.mode === 'image'">
            <StudioCharacterPicker
              :characters="characters"
              :model-value="draft.selectedCharacterId"
              @update:model-value="selectCharacter($event, 'image')"
              @new="newCharacter"
              @edit="editCharacter"
              @delete="deleteCharacter"
            />
            <p v-if="charactersError" class="studio-alert" role="alert" data-testid="studio-characters-error">
              {{ t(charactersError) }}
              <button type="button" @click="loadCharacters">{{ t('studio.characters.retry') }}</button>
            </p>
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

          <button type="button" class="studio-generate" data-testid="studio-generate" :disabled="busy || lintResult.blocked" @click="generate">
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
                <button v-if="canSetAsReference(stage)" type="button" :disabled="isCurrentReference(stage)" @click="setWorkAsReference(stage)">{{ isCurrentReference(stage) ? t('studio.characters.editor.referenceSet') : t('studio.characters.editor.setReference') }}</button>
              </template>
            </div>
          </section>

          <div class="studio-tabs" role="tablist">
            <button type="button" role="tab" :aria-selected="tab === 'templates'" :class="{ 'is-selected': tab === 'templates' }" @click="tab = 'templates'">{{ t('studio.tabs.templates') }}</button>
            <button v-if="authenticated" type="button" role="tab" data-testid="studio-chains-tab" :aria-selected="tab === 'chains'" :class="{ 'is-selected': tab === 'chains' }" @click="tab = 'chains'">{{ t('studio.tabs.chains') }}</button>
            <button v-if="authenticated" type="button" role="tab" :aria-selected="tab === 'mine'" :class="{ 'is-selected': tab === 'mine' }" @click="tab = 'mine'">{{ t('studio.tabs.mine') }}</button>
          </div>

          <div v-if="tab === 'templates'" class="studio-filters">
            <button
              v-for="item in visibleTemplateCategories"
              :key="item"
              type="button"
              :class="{ 'is-selected': category === item }"
              @click="category = item"
            >{{ t(`studio.categories.${item}`) }}</button>
          </div>

          <div v-if="tab === 'templates'" class="studio-grid studio-templates">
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

          <div v-else-if="tab === 'mine'" class="studio-grid">
            <p v-if="visibleCreations.length === 0" class="studio-stage-copy">{{ t('studio.history.empty') }}</p>
            <article v-for="item in visibleCreations" :key="item.id" class="studio-card studio-history">
              <img v-if="item.kind === 'image' && item.media_url" :src="item.media_url" alt="" />
              <button v-else-if="item.kind === 'video' && item.media_url" type="button" class="studio-video-cover" :aria-label="t('studio.actions.openToView')" @click="openMedia(item)">
                <img v-if="item.reference_image_url" :src="item.reference_image_url" alt="" />
                <span v-else class="studio-video-cover-icon" aria-hidden="true">▶</span>
                <span class="studio-video-cover-label">{{ t('studio.actions.openToView') }}</span>
              </button>
              <div v-else class="studio-swatch" data-category="ecommerce">
                <span>{{ statusLabel(item.status) }}</span>
              </div>
              <span class="studio-card-copy">
                <small>{{ statusLabel(item.status) }}</small>
                <em>{{ countdown(item.expires_at) }}</em>
              </span>
              <span class="studio-history-actions">
                <button v-if="item.media_url" type="button" @click="download(item)">{{ t('studio.actions.download') }}</button>
                <button v-if="item.kind === 'video' && item.media_url" type="button" @click="openMedia(item)">{{ t('studio.actions.openView') }}</button>
                <button v-if="item.kind === 'video' && item.media_url && item.status === 'completed'" type="button" @click="startChainFromVideo(item)">{{ t('studio.actions.continueChain') }}</button>
                <button v-if="item.kind === 'image' && item.media_url" type="button" @click="videoFromImage(item)">{{ t('studio.actions.videoFromImage') }}</button>
                <button v-if="canSetAsReference(item)" type="button" :disabled="isCurrentReference(item)" @click="setWorkAsReference(item)">{{ isCurrentReference(item) ? t('studio.characters.editor.referenceSet') : t('studio.characters.editor.setReference') }}</button>
                <button type="button" @click="reuse(item)">{{ t('studio.actions.reuse') }}</button>
              </span>
            </article>
          </div>

          <div v-else-if="tab === 'chains'" class="studio-chains-tab">
            <StudioChainPanel :creations="creations" :source-video="chainSourceVideo" @clear-source-video="chainSourceVideo = null" @refresh-creations="loadHistory" />
          </div>

        </div>
      </div>
    </div>
          <div v-if="editingCharacter" class="studio-character-editor-overlay" role="dialog" aria-modal="true" data-testid="studio-character-editor">
            <div class="studio-character-editor">
              <h3>{{ editingIsNew ? t('studio.characters.editor.newTitle') : t('studio.characters.editor.editTitle') }}</h3>
              <p v-if="charactersError" class="studio-alert" role="alert" data-testid="studio-characters-error">
                {{ t(charactersError) }}
                <button type="button" @click="loadCharacters">{{ t('studio.characters.retry') }}</button>
              </p>
              <label class="studio-field" for="studio-character-name">{{ t('studio.characters.editor.name') }} <span class="studio-required" aria-hidden="true">*</span></label>
              <input id="studio-character-name" data-testid="studio-character-name" v-model="editingCharacter.name" type="text" :placeholder="t('studio.characters.placeholders.name')" />
              <label class="studio-field" for="studio-character-age">{{ t('studio.characters.editor.ageRange') }}</label>
              <input id="studio-character-age" v-model="editingCharacter.ageRange" type="text" :placeholder="t('studio.characters.placeholders.ageRange')" />
              <label class="studio-field" for="studio-character-build">{{ t('studio.characters.editor.build') }}</label>
              <textarea id="studio-character-build" v-model="editingCharacter.build" rows="2" :placeholder="t('studio.characters.placeholders.build')" />
              <label class="studio-field" for="studio-character-face">{{ t('studio.characters.editor.face') }}</label>
              <textarea id="studio-character-face" v-model="editingCharacter.face" rows="2" :placeholder="t('studio.characters.placeholders.face')" />
              <label class="studio-field" for="studio-character-hair">{{ t('studio.characters.editor.hair') }}</label>
              <textarea id="studio-character-hair" v-model="editingCharacter.hair" rows="2" :placeholder="t('studio.characters.placeholders.hair')" />
              <label class="studio-field" for="studio-character-marks">{{ t('studio.characters.editor.marks') }}</label>
              <textarea id="studio-character-marks" v-model="editingCharacter.marks" rows="2" :placeholder="t('studio.characters.placeholders.marks')" />
              <label class="studio-field" for="studio-character-skin">{{ t('studio.characters.editor.skin') }}</label>
              <textarea id="studio-character-skin" v-model="editingCharacter.skin" rows="2" :placeholder="t('studio.characters.placeholders.skin')" />
              <label class="studio-field" for="studio-character-wardrobe">{{ t('studio.characters.editor.wardrobe') }}</label>
              <textarea id="studio-character-wardrobe" v-model="editingCharacter.wardrobe" rows="2" :placeholder="t('studio.characters.placeholders.wardrobe')" />
              <label class="studio-field" for="studio-character-expressions">{{ t('studio.characters.editor.expressions') }}</label>
              <textarea id="studio-character-expressions" v-model="editingExpressionsText" rows="3" :placeholder="t('studio.characters.placeholders.expressions')" />
              <label class="studio-field" for="studio-character-clothing">{{ t('studio.characters.editor.clothing') }}</label>
              <textarea id="studio-character-clothing" v-model="editingClothingText" rows="3" :placeholder="t('studio.characters.placeholders.clothing')" />
              <p class="studio-field">{{ t('studio.characters.editor.reference') }}</p>
              <img v-if="referenceSelectedImage" :src="referenceSelectedImage.media_url" class="studio-character-reference-img" alt="" />
              <p v-if="imageCreations.length === 0" class="studio-note">{{ t('studio.characters.editor.referenceEmpty') }}</p>
              <div class="studio-character-reference-actions">
                <StudioImageSelect
                  v-if="imageCreations.length > 0"
                  :images="imageCreations"
                  :selected="referenceSelectedImage"
                  :none-label="t('studio.characters.editor.referenceNone')"
                  :label="t('studio.characters.editor.reference')"
                  trigger-test-id="studio-reference-select"
                  none-test-id="studio-reference-none"
                  pick-test-id-prefix="studio-reference-pick"
                  @select="selectReferenceImage"
                />
                <input ref="referenceFileInput" class="sr-only" type="file" accept="image/png,image/jpeg,image/webp,image/gif" data-testid="studio-reference-upload-input" @change="onReferenceFile" />
                <button type="button" class="studio-character-upload" data-testid="studio-reference-upload" :disabled="referenceUploading" @click="referenceFileInput?.click()">{{ referenceUploading ? t('studio.characters.editor.referenceUploading') : t('studio.characters.editor.referenceUpload') }}</button>
              </div>
              <p v-if="referenceUploadError" class="studio-alert" role="alert" data-testid="studio-reference-upload-error">{{ t(referenceUploadError) }}</p>
              <div class="studio-character-views">
                <p class="studio-field">{{ t('studio.characters.views.title') }}</p>
                <label v-for="view in studioCharacterViewIds" :key="view" class="studio-character-view-check">
                  <input type="checkbox" :value="view" v-model="selectedViews" :data-testid="`studio-view-check-${view}`" />
                  {{ t(`studio.characters.views.${view}`) }}
                  <span v-if="viewStatusLabel(view) !== t('studio.characters.views.statusNone')"> — {{ viewStatusLabel(view) }}</span>
                </label>
                <p class="studio-note">{{ t('studio.characters.views.generateNote', { price: formatUSD(config.image_price), total: formatUSD(config.image_price * selectedViews.length) }) }}</p>
                <p v-if="!hasLiveReference" class="studio-note">{{ t('studio.characters.views.needReference') }}</p>
                <button type="button" class="studio-builder-fill" data-testid="studio-views-generate" :disabled="generatingViews || selectedViews.length === 0 || !hasLiveReference" @click="generateSelectedViews">{{ generatingViews ? t('studio.characters.views.generating') : t('studio.characters.views.generate') }}</button>
                <p v-if="viewsError" class="studio-alert" role="alert" data-testid="studio-views-error">{{ viewsError }}</p>
              </div>
              <div class="studio-builder-actions">
                <button type="button" class="studio-builder-fill" data-testid="studio-character-save" :disabled="!editingCharacter.name.trim()" @click="saveAndApplyCharacter">{{ t('studio.characters.editor.save') }}</button>
                <button type="button" class="studio-builder-clear" @click="cancelCharacterEdit">{{ t('studio.characters.editor.cancel') }}</button>
              </div>
              <p v-if="!editingCharacter.name.trim()" class="studio-note" data-testid="studio-character-name-required">{{ t('studio.characters.editor.nameRequired') }}</p>
            </div>
          </div>
  </component>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import StudioCharacterPicker from '@/components/studio/StudioCharacterPicker.vue'
import StudioImageSelect from '@/components/studio/StudioImageSelect.vue'
import StudioChainPanel from '@/components/studio/StudioChainPanel.vue'
import {
  createStudioCharacter,
  deleteStudioCharacter,
  generateStudioImage,
  generateStudioVideo,
  getStudioConfig,
  getStudioVideo,
  isInsufficientBalance,
  listStudioCharacters,
  listStudioCreations,
  updateStudioCharacter,
  uploadStudioReferenceImage,
  type StudioConfig,
  type StudioCreation,
} from '@/api/studio'
import { loadStudioTemplates, studioTemplateFieldKeys, studioTemplateText, type StudioCategory, type StudioTemplate, type StudioTemplateSource } from '@/config/studioTemplates'
import { studioCameraVocabulary, type StudioCameraVocabItem } from '@/config/studioCameraVocabulary'
import { assembleVideoPrompt, emptyBuilderFields, hasBuilderContent, hasSegment, toggleSegment } from '@/config/studioPromptBuilder'
import {
  buildCharacterDescription,
  buildCharacterLockDescription,
  buildCharacterViewPrompt,
  clearStoredStudioCharacters,
  emptyStudioCharacter,
  isExpiredAt,
  loadStudioCharacters,
  parseStudioCharacter,
  pruneExpiredCharacterReference,
  splitLines,
  studioCharacterViewIds,
  STUDIO_CHARACTER_MAX_CLOTHING,
  STUDIO_CHARACTER_MAX_EXPRESSIONS,
  type StudioCharacterProfile,
  type StudioCharacterViewId,
} from '@/config/studioCharacters'
import { lintPrompt, type StudioLintIssue } from '@/config/studioPromptLint'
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
const tab = ref<'templates' | 'mine' | 'chains'>('templates')

/* The video a chain is being continued from (我的作品 → 「续拍成长片」).
 * Set by startChainFromVideo, cleared when the panel dismisses the
 * composer or the user leaves the 长片 tab. */
const chainSourceVideo = ref<StudioCreation | null>(null)

function startChainFromVideo(item: StudioCreation) {
  chainSourceVideo.value = item
  tab.value = 'chains'
}

watch(tab, (value) => {
  if (value !== 'chains') chainSourceVideo.value = null
})
const category = ref<'all' | StudioCategory>('all')
const builderOpen = ref(false)
/* Realism-writing tips (Kainative): collapsible, default closed, video
 * builder only — the method was verified on a 9-second face close-up,
 * so the tips are offered as guidance, not rules. */
const realismTipsOpen = ref(false)
const realismTips = computed(() => [
  t('studio.builder.realismTips.item1'),
  t('studio.builder.realismTips.item2'),
  t('studio.builder.realismTips.item3'),
  t('studio.builder.realismTips.item4'),
  t('studio.builder.realismTips.item5'),
  t('studio.builder.realismTips.item6'),
])
/* Character profiles live on the backend (studio_characters, one row per
 * profile per user) and follow the account across browsers and devices.
 * They load from the API; localStorage is only read once, to migrate
 * profiles created before the backend existed. */
const characters = ref<StudioCharacterProfile[]>([])
const charactersLoaded = ref(false)
const charactersLoading = ref(false)
const charactersError = ref('')
const editingCharacter = ref<StudioCharacterProfile | null>(null)
const editingExpressionsText = ref('')
const editingClothingText = ref('')
/* The editor is one flat form, not steps: name + seven feature fields +
 * expression / outfit lists + one reference image + optional turnaround
 * sides. The side checkboxes default to all three checked. */
const referenceFileInput = ref<HTMLInputElement | null>(null)
const referenceUploading = ref(false)
const referenceUploadError = ref('')
const selectedViews = ref<StudioCharacterViewId[]>([...studioCharacterViewIds])
const generatingViews = ref(false)
const generatingView = ref<StudioCharacterViewId | null>(null)
const failedViews = ref<StudioCharacterViewId[]>([])
const viewsError = ref('')

/* The profile the pickers currently have selected (shared by the image
 * form and the video builder — one "current character"). */
const selectedCharacter = computed(() => characters.value.find((item) => item.id === draft.selectedCharacterId) ?? null)
/* True when the profile being edited already exists on the backend. */
const editingIsNew = computed(() => {
  const editing = editingCharacter.value
  return !editing || !characters.value.some((item) => item.id === editing.id)
})
/* The reference image the editor has picked, as a creation (for the
 * thumbnail). Only live images are offered, so the selected one is
 * live by construction. */
const referenceSelectedImage = computed(() => {
  const editing = editingCharacter.value
  if (!editing) return null
  return imageCreations.value.find((item) => item.id === editing.referenceCreationId) ?? null
})
/* The editor has a live reference image to generate sides from. */
const hasLiveReference = computed(() => {
  const editing = editingCharacter.value
  return !!editing?.referenceImageUrl && !isExpiredAt(editing.referenceExpiresAt)
})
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
/* Template category buttons follow the current mode: a category with no
 * templates in this mode is not offered (image mode has no cinematic or
 * short-video templates). The order is the fixed button order. The mode
 * watcher below still resets the category to "all" when the current one
 * goes empty — this computed only hides the dead buttons. */
const visibleTemplateCategories = computed<('all' | StudioCategory)[]>(() => {
  const present = new Set(templates.filter((item) => item.kind === draft.mode).map((item) => item.category))
  return (['all', 'ecommerce', 'cinematic', 'short_video', 'portrait', 'nature'] as const)
    .filter((item) => item === 'all' || present.has(item))
})
/* "slow push-in" is a camera move, not a style: it stays in video mode
 * and is hidden from the image-mode style row (the same reason the
 * movements group is hidden from the image camera groups). Text already
 * in the prompt is left alone. */
const visibleStyleChips = computed(() => (draft.mode === 'image' ? chips.filter((chip) => chip.id !== 'push') : chips))
// Failed creations never appear in My Works: the record stays in the
// database (billing/refund history), but the list only shows works the
// user can open, download or reuse. Expired works disappear the same
// way: the media link is dead, so the card goes away instead of showing
// an expired state. `now` ticks every 30s, so a card vanishes live
// when its link expires.
const visibleCreations = computed(() => creations.value.filter(
  (item) => item.status !== 'failed' && item.status !== 'expired' && !item.expired && !isPast(item),
))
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
/* Prompt lint (Layer 2): runs on the prompt box text in both modes.
 * Only HIGH severity blocks generation; medium/low only warn. The
 * face-change reference check needs to know whether a reference image
 * is attached, so the reference state is passed in. */
const lintResult = computed(() => lintPrompt(draft.prompt, draft.mode, { hasReferenceImage: !!referencePreview.value }))
/* Completed images the user can attach as a character's reference image.
 * Only live links are offered: an expired image cannot be attached, and
 * an attached link that later expires is pruned from the profile instead
 * of lingering as a prompt-only slot. */
const imageCreations = computed(() => creations.value.filter(
  (item) => item.kind === 'image' && item.status === 'completed' && !!item.media_url && !item.expired && !isPast(item),
))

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
    await loadCharacters()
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

/* Camera vocabulary by mode: a still image cannot use camera movement,
 * so the movements group is hidden in image mode while the other four
 * groups stay. Video mode shows all five groups, unchanged. The
 * builder itself is video-only; image mode gets its own chip block
 * below (bound to the prompt, like the style chips). */
const visibleCameraGroups = computed(() =>
  draft.mode === 'image'
    ? studioCameraVocabulary.filter((group) => group.id !== 'movements' && group.id !== 'endings')
    : studioCameraVocabulary,
)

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

/* Image mode has no builder: its camera chips write straight into the
 * prompt, like the style chips above. Movement terms are never offered
 * there (see visibleCameraGroups), but text already in the prompt is
 * never stripped on a mode switch. */
function isImageCameraChipActive(item: StudioCameraVocabItem): boolean {
  return hasSegment(draft.prompt, item.en)
}

function toggleImageCameraChip(item: StudioCameraVocabItem): void {
  draft.prompt = toggleSegment(draft.prompt, item.en)
}

function fillPromptFromBuilder() {
  if (!hasBuilderContent(draft.builder)) return
  draft.prompt = assembleVideoPrompt(draft.builder, draft.aspectRatio, draft.duration)
}

/* One click clears both the written prompt and the eight builder
 * fields. The draft is watched (deep), so the persisted draft is wiped
 * too and a reload restores empty fields, not the old text. Mode,
 * duration, aspect ratio, reference image and selected character are
 * untouched. */
function clearBuilder() {
  draft.prompt = ''
  draft.builder = emptyBuilderFields()
}

/* Lint issue text: static t() keys per rule family (like
 * builderFieldLabel) so the locale-completeness test verifies them. */
function lintIssueText(issue: StudioLintIssue): string {
  switch (issue.rule) {
    case 'highRisk': return t('studio.lint.rules.highRisk', { term: issue.term })
    case 'moderation': return t('studio.lint.rules.moderation', { term: issue.term, className: lintClassLabel(issue.detail) })
    case 'trap': return t('studio.lint.rules.trap', { term: issue.term })
    case 'cameraBanned': return t('studio.lint.rules.cameraBanned', { term: issue.term })
    case 'craft': return t('studio.lint.rules.craft', { term: issue.term, rule: issue.detail })
    case 'structure': return t('studio.lint.rules.structure', { missing: lintMissingLabel(issue.detail) })
    case 'faceChange': return issue.detail === 'mouth'
      ? t('studio.lint.rules.faceChangeMouth', { term: issue.term })
      : t('studio.lint.rules.faceChangeReference', { term: issue.term })
  }
}

function lintIssueSuggestion(issue: StudioLintIssue): string {
  switch (issue.rule) {
    case 'highRisk': return t('studio.lint.suggestions.highRisk')
    case 'moderation': return t('studio.lint.suggestions.moderation')
    case 'trap': return t('studio.lint.suggestions.trap')
    case 'cameraBanned': return t('studio.lint.suggestions.cameraBanned')
    case 'craft': return lintCraftSuggestion(issue.detail)
    case 'structure': return t('studio.lint.suggestions.structure')
    case 'faceChange': return issue.detail === 'mouth'
      ? t('studio.lint.suggestions.faceChangeMouth')
      : t('studio.lint.suggestions.faceChangeReference')
  }
}

function lintCraftSuggestion(ruleId: string): string {
  switch (ruleId) {
    case 'R2': return t('studio.lint.suggestions.craftR2')
    case 'R3': return t('studio.lint.suggestions.craftR3')
    case 'R6': return t('studio.lint.suggestions.craftR6')
    case 'R11': return t('studio.lint.suggestions.craftR11')
    default: return t('studio.lint.suggestions.craft')
  }
}

function lintClassLabel(classId: string): string {
  switch (classId) {
    case 'weapon': return t('studio.lint.classes.weapon')
    case 'injury': return t('studio.lint.classes.injury')
    case 'crime': return t('studio.lint.classes.crime')
    case 'minor': return t('studio.lint.classes.minor')
    case 'institution': return t('studio.lint.classes.institution')
    case 'substance': return t('studio.lint.classes.substance')
    case 'horror': return t('studio.lint.classes.horror')
    case 'identity_and_symbols': return t('studio.lint.classes.identityAndSymbols')
    default: return classId
  }
}

function lintMissingLabel(detail: string): string {
  return detail === 'lighting' ? t('studio.lint.missing.lighting') : t('studio.lint.missing.camera')
}

/* Character profiles (Layer 2): stored on the backend, one row per
 * profile per user, so they follow the account across browsers and
 * devices. A profile is a name, one reference image and the feature
 * items: picking it in image mode puts the description in the prompt
 * box and the reference image in the reference slot; in video mode it
 * puts the first-frame lock sentence in the builder characters field
 * and the reference image in as the first frame. */
async function loadCharacters(): Promise<void> {
  if (!authenticated.value || charactersLoading.value) return
  charactersLoading.value = true
  charactersError.value = ''
  /* The API layer already parses what it returns, but parsing again here
   * keeps the expiry rule true at the point of use: an expired reference
   * is pruned on load no matter which layer handed the profile over. */
  const parsed = (items: StudioCharacterProfile[]): StudioCharacterProfile[] => items
    .map((item) => parseStudioCharacter(item))
    .filter((item): item is StudioCharacterProfile => item !== null)
  try {
    const remote = parsed(await listStudioCharacters())
    if (!charactersLoaded.value) {
      /* One-time migration: profiles created before the backend existed
       * live in the localStorage key. If the backend has nothing yet,
       * upload them once, then delete the key. If the backend already
       * has profiles, the local leftovers are stale and stay unread. */
      const local = loadStudioCharacters()
      if (remote.length === 0 && local.length > 0) {
        const migrated: StudioCharacterProfile[] = []
        for (const profile of local) {
          migrated.push(await createStudioCharacter(profile))
        }
        characters.value = parsed(migrated)
        clearStoredStudioCharacters()
        charactersLoaded.value = true
        return
      }
    }
    characters.value = remote
    charactersLoaded.value = true
  } catch {
    /* No localStorage fallback: the backend is the only source of truth,
     * so a failed load is an error state with a retry, never a silent
     * split-brain between two copies. */
    charactersError.value = 'studio.characters.loadError'
  } finally {
    charactersLoading.value = false
  }
}

/* Picking a character applies it in the current mode. Image mode: the
 * reference image goes into the reference slot and the description goes
 * into the prompt box (prepended — never wiping what the user already
 * wrote — and skipped when the description is already there, so
 * re-selecting never duplicates it). Video mode: the lock sentence goes
 * into the builder characters field and the reference image becomes the
 * first frame, exactly as "使用" did before — the description never goes
 * into a video prompt verbatim (Kainative: text beats image).
 * Deselecting only clears the selection; the prompt and reference stay
 * as the user left them. */
function selectCharacter(id: string | null, mode: 'image' | 'video'): void {
  draft.selectedCharacterId = id
  const profile = characters.value.find((item) => item.id === id)
  if (!profile) return
  clearReference()
  if (profile.referenceImageUrl && !isExpiredAt(profile.referenceExpiresAt)) {
    referenceUrl.value = profile.referenceImageUrl
  }
  if (mode === 'image') {
    const description = buildCharacterDescription(profile)
    if (!draft.prompt.trim()) draft.prompt = description
    else if (!draft.prompt.startsWith(description)) draft.prompt = `${description}\n${draft.prompt}`
  } else {
    draft.builder.characters = buildCharacterLockDescription(profile)
    builderOpen.value = true
  }
}

function newCharacter() {
  editingCharacter.value = emptyStudioCharacter()
  editingExpressionsText.value = ''
  editingClothingText.value = ''
  referenceUploadError.value = ''
  viewsError.value = ''
  failedViews.value = []
  selectedViews.value = [...studioCharacterViewIds]
}

function editCharacter(profile: StudioCharacterProfile) {
  editingCharacter.value = JSON.parse(JSON.stringify(profile)) as StudioCharacterProfile
  editingExpressionsText.value = profile.expressions.join('\n')
  editingClothingText.value = profile.clothing.join('\n')
  referenceUploadError.value = ''
  viewsError.value = ''
  failedViews.value = []
  selectedViews.value = [...studioCharacterViewIds]
}

function cancelCharacterEdit() {
  editingCharacter.value = null
  editingExpressionsText.value = ''
  editingClothingText.value = ''
  referenceUploadError.value = ''
  viewsError.value = ''
  failedViews.value = []
}

async function saveCharacter(): Promise<StudioCharacterProfile | null> {
  const editing = editingCharacter.value
  if (!editing || !editing.name.trim()) return null
  editing.name = editing.name.trim()
  editing.expressions = splitLines(editingExpressionsText.value, STUDIO_CHARACTER_MAX_EXPRESSIONS)
  editing.clothing = splitLines(editingClothingText.value, STUDIO_CHARACTER_MAX_CLOTHING)
  /* A link attached earlier in this edit may have expired while the
   * editor was open: drop it instead of saving a dead reference. */
  pruneExpiredCharacterReference(editing)
  editing.updatedAt = new Date().toISOString()
  const exists = characters.value.some((item) => item.id === editing.id)
  try {
    const saved = exists
      ? await updateStudioCharacter(editing)
      : await createStudioCharacter(editing)
    const index = characters.value.findIndex((item) => item.id === saved.id)
    if (index >= 0) characters.value[index] = saved
    else characters.value.push(saved)
    charactersError.value = ''
    editingCharacter.value = null
    editingExpressionsText.value = ''
    editingClothingText.value = ''
    referenceUploadError.value = ''
    viewsError.value = ''
    failedViews.value = []
    return saved
  } catch {
    /* Keep the editor open so no work is lost; the error shows in the modal. */
    charactersError.value = 'studio.characters.saveError'
    return null
  }
}

/* The modal's save button: save, then select the profile so the picker
 * shows it — and apply it in the current mode, so a character created
 * from the image form lands in the prompt and reference slot straight
 * away instead of needing a second pick. */
async function saveAndApplyCharacter(): Promise<void> {
  const saved = await saveCharacter()
  if (!saved) return
  selectCharacter(saved.id, draft.mode)
}

async function deleteCharacter(profile: StudioCharacterProfile): Promise<void> {
  if (!window.confirm(t('studio.characters.deleteConfirm'))) return
  try {
    await deleteStudioCharacter(profile.id)
  } catch {
    charactersError.value = 'studio.characters.deleteError'
    return
  }
  characters.value = characters.value.filter((item) => item.id !== profile.id)
  charactersError.value = ''
  if (draft.selectedCharacterId === profile.id) draft.selectedCharacterId = null
  if (editingCharacter.value?.id === profile.id) cancelCharacterEdit()
}

/* Reference image picker in the editor: the dropdown binds the selected
 * image itself; the bound values are unchanged — the reference keeps the
 * image id, and the expiry is recorded alongside. */
function selectReferenceImage(image: StudioCreation | null): void {
  const editing = editingCharacter.value
  if (!editing) return
  editing.referenceCreationId = image?.id || ''
  editing.referenceImageUrl = image?.media_url || ''
  editing.referenceExpiresAt = image?.expires_at || ''
}

/* Reference upload in the editor: the user's own photo, stored
 * server-side as a studio image — same "image" multipart field as the
 * generation reference upload, no generation, no charge. The stored
 * creation joins My Works so the picker and the engine reference path
 * see it as any other image. */
async function onReferenceFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0] ?? null
  input.value = ''
  if (!file || !editingCharacter.value) return
  referenceUploading.value = true
  referenceUploadError.value = ''
  try {
    const created = await uploadStudioReferenceImage(file)
    selectReferenceImage(created)
    creations.value = [created, ...creations.value]
    await loadHistory()
  } catch {
    referenceUploadError.value = 'studio.characters.editor.referenceUploadError'
  } finally {
    referenceUploading.value = false
  }
}

function characterViewLabel(view: StudioCharacterViewId): string {
  switch (view) {
    case 'front': return t('studio.characters.views.front')
    case 'threeQuarter': return t('studio.characters.views.threeQuarter')
    case 'rear': return t('studio.characters.views.rear')
  }
}

function viewStatusLabel(view: StudioCharacterViewId): string {
  if (generatingView.value === view) return t('studio.characters.views.statusGenerating')
  if (failedViews.value.includes(view)) return t('studio.characters.views.statusFailed')
  return t('studio.characters.views.statusNone')
}

/* Turnaround sides are optional and checked, not a step: one image per
 * checked side, in turn, from the reference image — never a combined
 * three-panel sheet. Each side costs the live image price (shown next
 * to the button); a failed side keeps the others, and pressing again
 * retries the rest. The finished side joins My Works, where "设为参考图"
 * can make it this character's reference image. */
async function generateSelectedViews(): Promise<void> {
  const editing = editingCharacter.value
  if (!editing || generatingViews.value || selectedViews.value.length === 0) return
  generatingViews.value = true
  viewsError.value = ''
  failedViews.value = []
  const failed: string[] = []
  const reference = editing.referenceImageUrl && !isExpiredAt(editing.referenceExpiresAt)
    ? editing.referenceImageUrl
    : ''
  for (const view of selectedViews.value) {
    generatingView.value = view
    try {
      const created = await generateStudioImage({
        prompt: buildCharacterViewPrompt(editing, view),
        aspectRatio: '3:4',
        referenceUrl: reference,
      })
      if (created.status === 'failed') throw new Error(created.error_message || 'generation failed')
      creations.value = [created, ...creations.value]
    } catch {
      failed.push(characterViewLabel(view))
      failedViews.value = [...failedViews.value, view]
    }
  }
  generatingView.value = null
  generatingViews.value = false
  if (failed.length > 0) {
    viewsError.value = t('studio.characters.views.generateError', { views: failed.join('、') })
  }
  await loadHistory()
}

/* "Set as reference": a finished image in My Works (or on the stage)
 * becomes the selected character's reference image. The profile is
 * saved straight away, and the image also lands in the form's reference
 * slot, so the next generation uses it. */
async function setWorkAsReference(creation: StudioCreation | null): Promise<void> {
  const profile = selectedCharacter.value
  if (!profile || !creation || creation.kind !== 'image' || !creation.media_url) return
  const updated: StudioCharacterProfile = {
    ...profile,
    referenceImageUrl: creation.media_url,
    referenceCreationId: creation.id,
    referenceExpiresAt: creation.expires_at ?? '',
  }
  try {
    const saved = await updateStudioCharacter(updated)
    const index = characters.value.findIndex((item) => item.id === saved.id)
    if (index >= 0) characters.value[index] = saved
    draft.selectedCharacterId = saved.id
    clearReference()
    referenceUrl.value = saved.referenceImageUrl
    charactersError.value = ''
  } catch {
    charactersError.value = 'studio.characters.saveError'
  }
}

/* Whether the "设为参考图" button shows for this work: only when a
 * character is selected and the work is a live image. */
function canSetAsReference(creation: StudioCreation | null): boolean {
  return !!selectedCharacter.value && !!creation && creation.kind === 'image' && !!creation.media_url && !creation.expired
}

function isCurrentReference(creation: StudioCreation | null): boolean {
  return !!creation && !!selectedCharacter.value && selectedCharacter.value.referenceCreationId === creation.id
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

.studio-builder-tips-toggle {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 0.8125rem;
  padding: 0.35rem 0;
  cursor: pointer;
}

.studio-builder-tips-list {
  margin: 0.25rem 0 0.5rem;
  padding-left: 1.1rem;
  color: #71717a;
  font-size: 0.8125rem;
  line-height: 1.6;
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

/* Character editor: one flat form in a modal overlay. There is no
 * characters tab any more — the pickers in the image form and the video
 * builder open this editor, and the list lives in the pickers. */
.studio-character-editor-overlay {
  position: fixed;
  inset: 0;
  z-index: 40;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  overflow-y: auto;
  padding: 1rem;
  background: rgba(0, 0, 0, 0.45);
}

.studio-character-editor {
  display: grid;
  gap: 0.2rem;
  width: min(100%, 40rem);
  margin: auto 0;
  border: 1px solid rgba(24, 24, 27, 0.12);
  border-radius: 0.9rem;
  padding: 0.8rem;
  background: #fff;
  color: inherit;
}

:global(.dark) .studio-character-editor {
  border-color: rgba(255, 255, 255, 0.08);
  background: #1c1c1f;
}

.studio-character-editor h3 {
  margin: 0 0 0.4rem;
  font-size: 1rem;
}

.studio-character-editor input[type='text'],
.studio-character-editor textarea {
  width: 100%;
  font: inherit;
  font-size: 16px;
  border-radius: 0.9rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  padding: 0.75rem 0.8rem;
}

.studio-required {
  color: #b91c1c;
  font-weight: 600;
}

.studio-character-reference-img {
  display: block;
  width: min(100%, 22rem);
  border-radius: 0.8rem;
}

.studio-character-reference-actions {
  display: grid;
  gap: 0.5rem;
  margin-top: 0.5rem;
}

.studio-character-upload {
  justify-self: start;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  font: inherit;
}

.studio-character-upload:disabled {
  opacity: 0.45;
}

.studio-character-views {
  display: grid;
  gap: 0.4rem;
  margin-top: 0.5rem;
  padding-top: 0.5rem;
  border-top: 1px solid rgba(24, 24, 27, 0.08);
}

.studio-character-view-check {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font: inherit;
}

/* Prompt lint (Layer 2): high blocks generation, medium warns, low is a
 * hint. Only the message text is coloured; the suggestion stays muted. */
.studio-lint {
  display: grid;
  gap: 0.35rem;
  margin-top: 0.7rem;
  padding: 0.7rem 0.8rem;
  border-radius: 0.8rem;
  background: rgba(24, 24, 27, 0.04);
  font-size: 0.8125rem;
}

:global(.dark) .studio-lint {
  background: rgba(255, 255, 255, 0.04);
}

.studio-lint p {
  margin: 0;
}

.studio-lint-title {
  font-weight: 600;
}

.studio-lint-high {
  color: #b91c1c;
}

.studio-lint-medium {
  color: #92400e;
}

.studio-lint-low {
  color: #71717a;
}

.studio-lint-suggestion {
  display: block;
  color: #71717a;
}

.studio-lint-blocked {
  font-weight: 600;
  color: #b91c1c;
}

.studio-lint-pass {
  margin: 0.55rem 0 0;
  color: #15803d;
  font-size: 0.8125rem;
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
 * are cropped to fit from the top (object-fit: cover; object-position:
 * top) so a portrait image keeps its head instead of losing it to a
 * centered crop; opening or downloading still uses the original file at
 * its real aspect ratio. The stage frame is not affected: it keeps
 * showing the current generation's true ratio. */
.studio-history > img {
  width: 100%;
  height: 8.5rem;
  object-fit: cover;
  object-position: top;
}

.studio-history .studio-video-cover {
  height: 8.5rem;
}

.studio-history .studio-video-cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: top;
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
