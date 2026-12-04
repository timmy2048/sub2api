<template>
  <div class="studio-character-picker">
    <label v-if="showLabel" class="studio-field" :for="selectId">{{ t('studio.characters.picker.label') }}</label>
    <div class="studio-character-picker-row">
      <select
        :id="selectId"
        :value="modelValue ?? ''"
        :disabled="disabled"
        data-testid="studio-character-picker"
        @change="onSelect"
      >
        <option value="">{{ t('studio.characters.picker.none') }}</option>
        <option v-for="profile in characters" :key="profile.id" :value="profile.id">{{ profile.name }}</option>
      </select>
      <img v-if="referenceUrl" class="studio-character-picker-thumb" :src="referenceUrl" alt="" />
      <button type="button" data-testid="studio-character-picker-new" :disabled="disabled" @click="emit('new')">{{ t('studio.characters.picker.new') }}</button>
      <template v-if="selected">
        <button type="button" data-testid="studio-character-picker-edit" :disabled="disabled" @click="emit('edit', selected)">{{ t('studio.characters.picker.edit') }}</button>
        <button type="button" data-testid="studio-character-picker-delete" :disabled="disabled" @click="emit('delete', selected)">{{ t('studio.characters.picker.delete') }}</button>
      </template>
    </div>
    <p v-if="characters.length === 0" class="studio-note">{{ t('studio.characters.picker.empty') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { isExpiredAt, type StudioCharacterProfile } from '@/config/studioCharacters'

/* The character picker: a plain <select> shared by the image form and
 * the video builder's characters field. Picking a character applies it
 * (reference image + description / lock sentence — the parent decides
 * what "apply" means in its mode); the list itself lives here, so the
 * characters tab is gone and there is nowhere else to manage profiles.
 * Edit / delete only show once a profile is selected. */

const props = defineProps<{
  characters: StudioCharacterProfile[]
  modelValue: string | null
  disabled?: boolean
  /* The video builder already labels its characters field, so the picker
   * there hides its own label to avoid two "人物" labels in a row.
   * (A boolean prop is false when absent in Vue, so this is phrased
   * as hideLabel: the label shows unless the parent hides it.) */
  hideLabel?: boolean
}>()

const showLabel = computed(() => !props.hideLabel)

const emit = defineEmits<{
  'update:modelValue': [value: string | null]
  'new': []
  'edit': [profile: StudioCharacterProfile]
  'delete': [profile: StudioCharacterProfile]
}>()

const { t } = useI18n()
const selectId = 'studio-character-picker-select'

const selected = computed(() => props.characters.find((profile) => profile.id === props.modelValue) ?? null)

/* The selected profile's reference image, shown as a thumbnail next to
 * the select. An expired link shows nothing — the slot is dropped on
 * load, never fed to the engine as a dead link. */
const referenceUrl = computed(() => {
  const profile = selected.value
  if (!profile?.referenceImageUrl || isExpiredAt(profile.referenceExpiresAt)) return ''
  return profile.referenceImageUrl
})

function onSelect(event: Event): void {
  const value = (event.target as HTMLSelectElement).value
  emit('update:modelValue', value || null)
}
</script>

<style scoped>
.studio-character-picker-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.studio-character-picker-row select {
  flex: 1 1 10rem;
  min-width: 0;
  padding: 0.4rem 0.5rem;
  border: 1px solid var(--border-color, #d4d4d4);
  border-radius: 0.4rem;
  background: var(--bg-color, #fff);
  color: inherit;
  font: inherit;
}

.studio-character-picker-thumb {
  width: 2.5rem;
  height: 2.5rem;
  object-fit: cover;
  border-radius: 0.4rem;
}

.studio-character-picker-row button {
  padding: 0.4rem 0.6rem;
  border: 1px solid var(--border-color, #d4d4d4);
  border-radius: 0.4rem;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.studio-character-picker-row button:disabled {
  opacity: 0.5;
  cursor: default;
}
</style>
