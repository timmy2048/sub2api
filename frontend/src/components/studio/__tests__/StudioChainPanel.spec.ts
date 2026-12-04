import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key,
    locale: { value: 'en' },
  }),
}))

const chainApi = vi.hoisted(() => ({
  listStudioChains: vi.fn(),
  createStudioChain: vi.fn(),
  getStudioChain: vi.fn(),
  confirmStudioChain: vi.fn(),
  regenerateStudioChainSegment: vi.fn(),
  stopStudioChain: vi.fn(),
}))

vi.mock('@/api/studio', () => ({
  ...chainApi,
  STUDIO_CHAIN_MAX_SEGMENTS: 6,
  STUDIO_CHAIN_SEGMENT_MAX_CHARS: 1000,
}))

import StudioChainPanel from '../StudioChainPanel.vue'
import { emptyStudioCharacter, type StudioCharacterProfile } from '@/config/studioCharacters'
import type { StudioChain, StudioCreation } from '@/api/studio'
import zhStudio from '@/i18n/locales/zh/studio'

const {
  listStudioChains,
  createStudioChain,
  getStudioChain,
  confirmStudioChain,
  regenerateStudioChainSegment,
  stopStudioChain,
} = chainApi

function segment(index: number, overrides: Partial<StudioChain['segments'][number]> = {}) {
  return {
    index,
    text: `segment ${index + 1} text`,
    status: 'pending' as const,
    video_id: null as string | null,
    error: null as string | null,
    ...overrides,
  }
}

function makeChain(overrides: Partial<StudioChain> = {}): StudioChain {
  return {
    id: 'chn_1',
    user_id: 7,
    character_id: null,
    status: 'active',
    segments: [segment(0, { status: 'generating' }), segment(1)],
    current_index: 0,
    target_steps: 2,
    created_at: '2026-12-04T00:00:00Z',
    updated_at: '2026-12-04T00:00:00Z',
    ...overrides,
  }
}

function videoCreation(id: string): StudioCreation {
  return {
    id, kind: 'video', mode: 'generate', prompt: '', model: 'muse-video',
    aspect_ratio: '16:9', duration: 10, status: 'completed',
    media_url: `https://media.sujinai.com/muse/video/2026/12/${id}.mp4`,
    cost: 0.15, error_message: '',
    reference_image_url: `https://media.sujinai.com/muse/image/2026/12/${id}.webp`,
    created_at: new Date().toISOString(), expires_at: null, expired: false,
  }
}

function profile(): StudioCharacterProfile {
  const item = emptyStudioCharacter()
  item.name = '阿棠'
  return item
}

function mountPanel(props: { characters?: StudioCharacterProfile[]; creations?: StudioCreation[] } = {}) {
  return mount(StudioChainPanel, {
    props: { characters: props.characters ?? [], creations: props.creations ?? [] },
  })
}

function segmentInputs(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('input[type="text"]')
}

describe('StudioChainPanel segment editor (Layer 3)', () => {
  beforeEach(() => {
    vi.mocked(listStudioChains).mockReset()
    vi.mocked(listStudioChains).mockResolvedValue([])
    vi.mocked(createStudioChain).mockReset()
    vi.mocked(getStudioChain).mockReset()
    vi.mocked(confirmStudioChain).mockReset()
    vi.mocked(regenerateStudioChainSegment).mockReset()
    vi.mocked(stopStudioChain).mockReset()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('starts with one segment row, a character picker, and the target line', async () => {
    const wrapper = mountPanel({ characters: [profile()] })
    await flushPromises()
    expect(segmentInputs(wrapper)).toHaveLength(1)
    expect(wrapper.get('[data-testid="studio-chain-character"]').text()).toContain('studio.chains.characterNone')
    expect(wrapper.get('[data-testid="studio-chain-character"]').text()).toContain('阿棠')
    expect(wrapper.get('[data-testid="studio-chain-target"]').text()).toBe('studio.chains.target')
    expect(wrapper.get('[data-testid="studio-chain-add-segment"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('adds rows up to six and then disables the add button', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    for (let n = 0; n < 5; n++) {
      await wrapper.get('[data-testid="studio-chain-add-segment"]').trigger('click')
    }
    expect(segmentInputs(wrapper)).toHaveLength(6)
    expect(wrapper.get('[data-testid="studio-chain-add-segment"]').attributes('disabled')).toBeDefined()
    // A seventh click is a no-op: still six rows.
    await wrapper.get('[data-testid="studio-chain-add-segment"]').trigger('click')
    expect(segmentInputs(wrapper)).toHaveLength(6)
    wrapper.unmount()
  })

  it('removes a row but never the last one', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="studio-chain-add-segment"]').trigger('click')
    expect(segmentInputs(wrapper)).toHaveLength(2)
    await wrapper.get('[data-testid="studio-chain-segment-remove-1"]').trigger('click')
    expect(segmentInputs(wrapper)).toHaveLength(1)
    expect(wrapper.get('[data-testid="studio-chain-segment-remove-0"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('caps each segment input at 1000 characters', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(segmentInputs(wrapper)[0].attributes('maxlength')).toBe('1000')
    wrapper.unmount()
  })

  it('refuses to create a chain from all-empty segments', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="studio-chain-create"]').trigger('click')
    expect(createStudioChain).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="studio-chain-error"]').text()).toBe('studio.chains.createError')
    wrapper.unmount()
  })

  it('creates a chain with the character and the non-empty segments in order', async () => {
    const created = makeChain({ status: 'active' })
    vi.mocked(createStudioChain).mockResolvedValue(created)
    const character = profile()
    const wrapper = mountPanel({ characters: [character] })
    await flushPromises()
    await segmentInputs(wrapper)[0].setValue('mist drifts, slow push-in')
    await wrapper.get('[data-testid="studio-chain-add-segment"]').trigger('click')
    await segmentInputs(wrapper)[1].setValue('the door opens')
    await wrapper.get('[data-testid="studio-chain-character"]').setValue(character.id)
    await wrapper.get('[data-testid="studio-chain-create"]').trigger('click')
    await flushPromises()

    expect(createStudioChain).toHaveBeenCalledWith({
      characterId: character.id,
      segments: ['mist drifts, slow push-in', 'the door opens'],
    })
    expect(wrapper.get('[data-testid="studio-chain-detail"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-progress"]').text()).toBe('studio.chains.progress')
    wrapper.unmount()
  })

  it('creates a chain without a character as null and skips empty rows', async () => {
    vi.mocked(createStudioChain).mockResolvedValue(makeChain())
    const wrapper = mountPanel()
    await flushPromises()
    await segmentInputs(wrapper)[0].setValue('mist drifts, slow push-in')
    await wrapper.get('[data-testid="studio-chain-add-segment"]').trigger('click')
    await wrapper.get('[data-testid="studio-chain-create"]').trigger('click')
    await flushPromises()

    expect(createStudioChain).toHaveBeenCalledWith({
      characterId: null,
      segments: ['mist drifts, slow push-in'],
    })
    wrapper.unmount()
  })

  it('shows a load error with retry when the chain list fails', async () => {
    vi.mocked(listStudioChains).mockRejectedValue(new Error('boom'))
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.text()).toContain('studio.chains.loadError')
    vi.mocked(listStudioChains).mockResolvedValue([])
    await wrapper.find('.studio-chain-alert button').trigger('click')
    await flushPromises()
    expect(listStudioChains).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})

describe('StudioChainPanel step-by-step confirmation (Layer 3)', () => {
  beforeEach(() => {
    vi.mocked(listStudioChains).mockReset()
    vi.mocked(listStudioChains).mockResolvedValue([])
    vi.mocked(createStudioChain).mockReset()
    vi.mocked(getStudioChain).mockReset()
    vi.mocked(confirmStudioChain).mockReset()
    vi.mocked(regenerateStudioChainSegment).mockReset()
    vi.mocked(stopStudioChain).mockReset()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  /* The list mock must be set before mounting: onMounted loads the list
   * once, so seeding it after mount leaves an empty list to click in. */
  async function openChain(chain: StudioChain, props: { characters?: StudioCharacterProfile[]; creations?: StudioCreation[] } = {}) {
    vi.mocked(listStudioChains).mockResolvedValue([chain])
    vi.mocked(getStudioChain).mockResolvedValue(chain)
    const wrapper = mountPanel(props)
    await flushPromises()
    await wrapper.get(`[data-testid="studio-chain-item-${chain.id}"]`).trigger('click')
    await flushPromises()
    return wrapper
  }

  it('resumes a chain from the list and shows its segments', async () => {
    const chain = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'awaiting_confirmation', video_id: 'vid_2' }),
    ], current_index: 1 })
    const wrapper = await openChain(chain, { creations: [videoCreation('vid_1'), videoCreation('vid_2')] })
    expect(wrapper.get('[data-testid="studio-chain-detail"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-progress"]').text()).toBe('studio.chains.waiting')
    expect(wrapper.findAll('[data-testid^="studio-chain-segment-"]').length).toBeGreaterThan(0)
    wrapper.unmount()
  })

  it('confirming an awaiting segment calls confirm and moves to the next segment', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'awaiting_confirmation', video_id: 'vid_2' }),
    ], current_index: 1 })
    const generating = makeChain({ status: 'active', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
      segment(2, { status: 'generating' }),
    ], current_index: 2, target_steps: 3 })
    vi.mocked(confirmStudioChain).mockResolvedValue(generating)
    const wrapper = await openChain(waiting)
    expect(wrapper.get('[data-testid="studio-chain-confirm"]').exists()).toBe(true)
    await wrapper.get('[data-testid="studio-chain-confirm"]').trigger('click')
    await flushPromises()
    expect(confirmStudioChain).toHaveBeenCalledWith('chn_1')
    expect(wrapper.get('[data-testid="studio-chain-progress"]').text()).toBe('studio.chains.progress')
    wrapper.unmount()
  })

  it('shows confirm for a done current segment while the chain awaits confirmation (live state)', async () => {
    // The backend marks a completed segment "done" and the chain
    // "awaiting_confirmation" — no segment is ever "awaiting_confirmation"
    // itself. This is the state the paid live test hit: without this the
    // detail page shows no confirm button at all.
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1),
    ], current_index: 0 })
    const generating = makeChain({ status: 'active', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'generating' }),
    ], current_index: 1 })
    vi.mocked(confirmStudioChain).mockResolvedValue(generating)
    const wrapper = await openChain(waiting, { creations: [videoCreation('vid_1')] })
    expect(wrapper.get('[data-testid="studio-chain-confirm"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-regenerate"]').exists()).toBe(true)
    // The filed creation renders the segment video cover in the same view.
    expect(wrapper.get('[data-testid="studio-chain-video-0"]').exists()).toBe(true)
    await wrapper.get('[data-testid="studio-chain-confirm"]').trigger('click')
    await flushPromises()
    expect(confirmStudioChain).toHaveBeenCalledWith('chn_1')
    expect(wrapper.get('[data-testid="studio-chain-progress"]').text()).toBe('studio.chains.progress')
    wrapper.unmount()
  })

  it('a done segment that is not current shows no confirm button', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
    ], current_index: 1 })
    const wrapper = await openChain(waiting, { creations: [videoCreation('vid_1'), videoCreation('vid_2')] })
    expect(wrapper.findAll('[data-testid="studio-chain-confirm"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="studio-chain-regenerate"]')).toHaveLength(1)
    wrapper.unmount()
  })

  it('a 409 on confirm shows the confirm error, not a generic failure', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'awaiting_confirmation', video_id: 'vid_1' }),
    ], current_index: 0, target_steps: 1 })
    vi.mocked(confirmStudioChain).mockRejectedValue({ status: 409 })
    const wrapper = await openChain(waiting)
    await wrapper.get('[data-testid="studio-chain-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-chain-error"]').text()).toBe('studio.chains.confirmError')
    wrapper.unmount()
  })

  it('regenerates a failed segment by index', async () => {
    const failed = makeChain({ status: 'failed', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'failed', error: 'upstream rejected the prompt' }),
    ], current_index: 1 })
    const retrying = makeChain({ status: 'active', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'generating' }),
    ], current_index: 1 })
    vi.mocked(regenerateStudioChainSegment).mockResolvedValue(retrying)
    const wrapper = await openChain(failed)
    expect(wrapper.text()).toContain('upstream rejected the prompt')
    await wrapper.get('[data-testid="studio-chain-regenerate-1"]').trigger('click')
    await flushPromises()
    expect(regenerateStudioChainSegment).toHaveBeenCalledWith('chn_1', 1)
    wrapper.unmount()
  })

  it('stops an active chain', async () => {
    const active = makeChain({ status: 'active' })
    const stopped = makeChain({ status: 'stopped' })
    vi.mocked(stopStudioChain).mockResolvedValue(stopped)
    const wrapper = await openChain(active)
    await wrapper.get('[data-testid="studio-chain-stop"]').trigger('click')
    await flushPromises()
    expect(stopStudioChain).toHaveBeenCalledWith('chn_1')
    expect(wrapper.find('[data-testid="studio-chain-stop"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('a finished segment video opens in a new tab, like the stage cover', async () => {
    const open = vi.spyOn(window, 'open').mockImplementation(() => null)
    const done = makeChain({ status: 'completed', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
    ], current_index: 0, target_steps: 1 })
    const wrapper = await openChain(done, { creations: [videoCreation('vid_1')] })
    await wrapper.get('[data-testid="studio-chain-video-0"]').trigger('click')
    expect(open).toHaveBeenCalledWith(
      'https://media.sujinai.com/muse/video/2026/12/vid_1.mp4',
      '_blank',
      'noopener',
    )
    open.mockRestore()
    wrapper.unmount()
  })

  it('polls an active chain every 5s and stops once it awaits confirmation', async () => {
    vi.useFakeTimers()
    const active = makeChain({ status: 'active' })
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'awaiting_confirmation', video_id: 'vid_1' }),
    ], current_index: 0, target_steps: 1 })
    let calls = 0
    vi.mocked(getStudioChain).mockImplementation(async () => {
      calls += 1
      return calls === 1 ? active : waiting
    })
    vi.mocked(listStudioChains).mockResolvedValue([active])
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="studio-chain-item-chn_1"]').trigger('click')
    await flushPromises()
    expect(getStudioChain).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(5000)
    expect(getStudioChain).toHaveBeenCalledTimes(2)
    // The second poll returned awaiting_confirmation, so polling stopped:
    // another 5s must not fetch again.
    await vi.advanceTimersByTimeAsync(5000)
    expect(getStudioChain).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})

describe('StudioChainPanel copy (Layer 3)', () => {
  it('says the confirmation mode plainly in Chinese', () => {
    expect(zhStudio.studio.tabs.chains).toBe('长片')
    expect(zhStudio.studio.chains.confirm).toContain('满意，继续')
    expect(zhStudio.studio.chains.regenerate).toContain('重新生成本段')
    expect(zhStudio.studio.chains.priceNote).toContain('$0.15')
    expect(zhStudio.studio.chains.priceNote).toContain('我的作品')
    expect(zhStudio.studio.chains.target).toContain('段')
  })
})
