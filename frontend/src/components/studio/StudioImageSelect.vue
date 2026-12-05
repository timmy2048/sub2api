<template>
  <div ref="rootRef" class="studio-image-select">
    <button
      ref="triggerRef"
      type="button"
      class="studio-image-select-trigger"
      :data-testid="triggerTestId"
      aria-haspopup="listbox"
      :aria-expanded="open"
      :aria-label="label"
      @click="toggle"
      @keydown.down.prevent="openFromTrigger"
      @keydown.up.prevent="openFromTrigger"
      @keydown.escape="() => closeDropdown()"
    >
      <img v-if="selected" :src="selected.media_url || ''" alt="" class="studio-image-select-current" />
      <span v-else class="studio-image-select-none-label">{{ noneLabel }}</span>
      <span class="studio-image-select-chevron" aria-hidden="true">▾</span>
    </button>
    <div
      v-if="open"
      ref="listRef"
      class="studio-image-select-list"
      :class="{ 'is-open-up': openUp }"
      role="listbox"
      :aria-label="label"
      @keydown="onListKeyDown"
    >
      <button
        type="button"
        class="studio-image-select-option studio-image-select-option-none"
        :class="{ 'is-selected': !selected }"
        :data-testid="noneTestId"
        role="option"
        :aria-selected="!selected"
        @click="choose(null)"
      >{{ noneLabel }}</button>
      <button
        v-for="image in images"
        :key="image.id"
        type="button"
        class="studio-image-select-option"
        :class="{ 'is-selected': selected?.id === image.id }"
        :data-testid="`${pickTestIdPrefix}-${image.id}`"
        role="option"
        :aria-selected="selected?.id === image.id"
        @click="choose(image)"
      >
        <img :src="image.media_url || ''" alt="" />
        <span v-if="selected?.id === image.id" class="studio-image-select-check" aria-hidden="true">✓</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import type { StudioCreation } from '@/api/studio'

interface Props {
  images: StudioCreation[]
  selected: StudioCreation | null
  noneLabel: string
  label: string
  triggerTestId: string
  noneTestId: string
  pickTestIdPrefix: string
}

const props = defineProps<Props>()
const emit = defineEmits<{ (e: 'select', image: StudioCreation | null): void }>()

const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const listRef = ref<HTMLElement | null>(null)
const open = ref(false)
const openUp = ref(false)

/* Options in order: the none option first, then one per image. */
const optionCount = () => props.images.length + 1

function optionElements(): HTMLButtonElement[] {
  if (!listRef.value) return []
  return Array.from(listRef.value.querySelectorAll<HTMLButtonElement>('[role="option"]'))
}

function focusOption(index: number): void {
  const element = optionElements()[index]
  if (!element) return
  element.focus()
  if (typeof element.scrollIntoView === 'function') element.scrollIntoView({ block: 'nearest' })
}

function selectedIndex(): number {
  if (!props.selected) return 0
  const index = props.images.findIndex((image) => image.id === props.selected?.id)
  return index >= 0 ? index + 1 : 0
}

function openDropdown(): void {
  open.value = true
  /* Flip upward when there is not enough room below but more above. */
  const trigger = triggerRef.value
  if (trigger) {
    const rect = trigger.getBoundingClientRect()
    const listHeight = 240
    const spaceBelow = window.innerHeight - rect.bottom
    const spaceAbove = rect.top
    openUp.value = spaceBelow < listHeight && spaceAbove > spaceBelow
  }
  nextTick(() => focusOption(selectedIndex()))
}

function closeDropdown(focusTrigger = false): void {
  open.value = false
  if (focusTrigger) triggerRef.value?.focus()
}

function toggle(): void {
  if (open.value) closeDropdown()
  else openDropdown()
}

function openFromTrigger(): void {
  if (!open.value) openDropdown()
}

function choose(image: StudioCreation | null): void {
  emit('select', image)
  closeDropdown(true)
}

function onListKeyDown(event: KeyboardEvent): void {
  const count = optionCount()
  if (count === 0) return
  const current = optionElements().indexOf(document.activeElement as HTMLButtonElement)
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    focusOption((current + 1 + count) % count)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    focusOption((current - 1 + count) % count)
  } else if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    if (current >= 0) choose(current === 0 ? null : props.images[current - 1] ?? null)
  } else if (event.key === 'Escape') {
    event.preventDefault()
    closeDropdown(true)
  } else if (event.key === 'Tab') {
    closeDropdown()
  }
}

function onDocumentClick(event: MouseEvent): void {
  if (!open.value) return
  const target = event.target as Node | null
  if (rootRef.value && target && !rootRef.value.contains(target)) closeDropdown()
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
})

onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick)
})
</script>

<style scoped>
.studio-image-select {
  position: relative;
}

.studio-image-select-trigger {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
  background: transparent;
  color: inherit;
  border-radius: 0.8rem;
  padding: 0.45rem 0.7rem;
  font: inherit;
  cursor: pointer;
}

.studio-image-select-trigger img {
  display: block;
  width: 2.5rem;
  height: 2.5rem;
  object-fit: cover;
  border-radius: 0.5rem;
}

.studio-image-select-chevron {
  color: #71717a;
  font-size: 0.75rem;
}

.studio-image-select-list {
  position: absolute;
  top: calc(100% + 0.25rem);
  left: 0;
  z-index: 30;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(4.5rem, 1fr));
  gap: 0.5rem;
  width: 100%;
  max-height: 15rem;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 0.5rem;
  background: #ffffff;
  border: 1px solid rgba(24, 24, 27, 0.12);
  border-radius: 0.8rem;
  box-shadow: 0 0.5rem 1.5rem rgba(0, 0, 0, 0.16);
}

.studio-image-select-list.is-open-up {
  top: auto;
  bottom: calc(100% + 0.25rem);
}

.studio-image-select-option {
  position: relative;
  border: 2px solid transparent;
  background: transparent;
  border-radius: 0.6rem;
  padding: 0.2rem;
  font: inherit;
  color: inherit;
  cursor: pointer;
}

.studio-image-select-option img {
  display: block;
  width: 100%;
  aspect-ratio: 1;
  object-fit: cover;
  border-radius: 0.4rem;
}

.studio-image-select-option-none {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 3rem;
  border: 1px solid rgba(24, 24, 27, 0.12);
}

.studio-image-select-option:focus-visible {
  outline: 2px solid #18181b;
  outline-offset: 1px;
}

/* Selected option: an unmistakable dark border plus a check badge, so the
 * state stays visible in both themes. The old thumbnail grid bound
 * .is-selected too, but its rule never reached the picker buttons, which
 * is why a click showed no feedback. */
.studio-image-select-option.is-selected {
  border-color: #18181b;
}

.studio-image-select-option-none.is-selected {
  background: #18181b;
  border-color: #18181b;
  color: #fafafa;
}

.studio-image-select-check {
  position: absolute;
  top: 0.1rem;
  right: 0.1rem;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.1rem;
  height: 1.1rem;
  border-radius: 9999px;
  background: #18181b;
  color: #fafafa;
  font-size: 0.7rem;
  line-height: 1;
}

:global(.dark) .studio-image-select-list {
  background: #27272a;
  border-color: rgba(255, 255, 255, 0.14);
  box-shadow: 0 0.5rem 1.5rem rgba(0, 0, 0, 0.45);
}

:global(.dark) .studio-image-select-option.is-selected {
  border-color: #f4f4f5;
}

:global(.dark) .studio-image-select-option-none.is-selected {
  background: #f4f4f5;
  border-color: #f4f4f5;
  color: #18181b;
}

:global(.dark) .studio-image-select-option:focus-visible {
  outline-color: #f4f4f5;
}

:global(.dark) .studio-image-select-check {
  background: #f4f4f5;
  color: #18181b;
}
</style>
