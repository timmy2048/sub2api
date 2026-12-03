import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import StudioImageSelect from '../StudioImageSelect.vue'
import type { StudioCreation } from '@/api/studio'

function image(id: string): StudioCreation {
  return {
    id, kind: 'image', mode: 'generate', prompt: '', model: 'muse-image',
    aspect_ratio: '1:1', status: 'completed',
    media_url: `https://media.sujinai.com/muse/image/2026/12/${id}.webp`,
    cost: 0.008, error_message: '', created_at: new Date().toISOString(),
    expires_at: new Date(Date.now() + 3600000).toISOString(), expired: false,
  }
}

const baseProps = {
  images: [image('img_a'), image('img_b')],
  selected: null as StudioCreation | null,
  noneLabel: '不关联',
  label: '定妆照',
  triggerTestId: 'studio-canon-select',
  noneTestId: 'studio-canon-none',
  pickTestIdPrefix: 'studio-canon-pick',
}


function mountSelect(props: typeof baseProps = baseProps) {
  return mount(StudioImageSelect, { props, attachTo: document.body })
}

async function openDropdown(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('[data-testid="studio-canon-select"]').trigger('click')
  await flushPromises()
}

describe('StudioImageSelect', () => {
  it('closed trigger shows the none label when nothing is selected', () => {
    const wrapper = mountSelect()
    expect(wrapper.get('[data-testid="studio-canon-select"]').text()).toContain('不关联')
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('opens on trigger click and lists thumbnails only', async () => {
    const wrapper = mountSelect()
    await openDropdown(wrapper)
    expect(wrapper.find('[role="listbox"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="studio-canon-none"]').exists()).toBe(true)
    const pickA = wrapper.get('[data-testid="studio-canon-pick-img_a"]')
    expect((pickA.find('img').element as HTMLImageElement).getAttribute('src'))
      .toBe('https://media.sujinai.com/muse/image/2026/12/img_a.webp')
    expect(wrapper.find('[data-testid="studio-canon-pick-img_b"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('selecting an image emits it and the trigger then shows its thumbnail', async () => {
    const wrapper = mountSelect()
    await openDropdown(wrapper)
    await wrapper.get('[data-testid="studio-canon-pick-img_a"]').trigger('click')
    expect(wrapper.emitted('select')).toEqual([[baseProps.images[0]]])
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)
    await wrapper.setProps({ selected: baseProps.images[0] })
    const triggerImg = wrapper.get('[data-testid="studio-canon-select"]').find('img')
    expect((triggerImg.element as HTMLImageElement).getAttribute('src'))
      .toBe('https://media.sujinai.com/muse/image/2026/12/img_a.webp')
    wrapper.unmount()
  })

  it('marks the selected option visibly, with aria-selected and a check badge', async () => {
    const wrapper = mountSelect({ ...baseProps, selected: baseProps.images[0] })
    await openDropdown(wrapper)
    const pickA = wrapper.get('[data-testid="studio-canon-pick-img_a"]')
    expect(pickA.classes()).toContain('is-selected')
    expect(pickA.attributes('aria-selected')).toBe('true')
    expect(pickA.find('.studio-image-select-check').exists()).toBe(true)
    const none = wrapper.get('[data-testid="studio-canon-none"]')
    expect(none.classes()).not.toContain('is-selected')
    expect(none.attributes('aria-selected')).toBe('false')
    wrapper.unmount()
  })

  it('selecting the none option emits null', async () => {
    const wrapper = mountSelect({ ...baseProps, selected: baseProps.images[0] })
    await openDropdown(wrapper)
    await wrapper.get('[data-testid="studio-canon-none"]').trigger('click')
    expect(wrapper.emitted('select')).toEqual([[null]])
    wrapper.unmount()
  })

  it('Escape closes the list and returns focus to the trigger', async () => {
    const wrapper = mountSelect()
    await openDropdown(wrapper)
    const none = wrapper.get('[data-testid="studio-canon-none"]')
    expect(document.activeElement).toBe(none.element)
    await none.trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('[data-testid="studio-canon-select"]').element)
    wrapper.unmount()
  })

  it('ArrowDown on the trigger opens the list', async () => {
    const wrapper = mountSelect()
    const trigger = wrapper.get('[data-testid="studio-canon-select"]')
    ;(trigger.element as HTMLButtonElement).focus()
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    expect(wrapper.find('[role="listbox"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('arrow keys move focus and Enter selects the focused option', async () => {
    const wrapper = mountSelect()
    await openDropdown(wrapper)
    const none = wrapper.get('[data-testid="studio-canon-none"]')
    expect(document.activeElement).toBe(none.element)
    await none.trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(wrapper.get('[data-testid="studio-canon-pick-img_a"]').element)
    await wrapper.get('[data-testid="studio-canon-pick-img_a"]').trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('select')).toEqual([[baseProps.images[0]]])
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('clicking outside closes the list', async () => {
    const wrapper = mountSelect()
    await openDropdown(wrapper)
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[role="listbox"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('an empty list still offers the none option', async () => {
    const wrapper = mountSelect({ ...baseProps, images: [] })
    await openDropdown(wrapper)
    expect(wrapper.find('[data-testid="studio-canon-none"]').exists()).toBe(true)
    expect(wrapper.findAll('[role="option"]')).toHaveLength(1)
    wrapper.unmount()
  })
})
