import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const i18nMock = vi.hoisted(() => ({
  t: (key: string, _params?: Record<string, unknown>) => key,
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: i18nMock.t,
    locale: { value: 'en' },
  }),
}))

const chainApi = vi.hoisted(() => ({
  listStudioChains: vi.fn(),
  createStudioChain: vi.fn(),
  createChainFromVideo: vi.fn(),
  appendStudioChainSegment: vi.fn(),
  getStudioChain: vi.fn(),
  confirmStudioChain: vi.fn(),
  regenerateStudioChainSegment: vi.fn(),
  stopStudioChain: vi.fn(),
}))

vi.mock('@/api/studio', () => ({
  ...chainApi,
  STUDIO_CHAIN_MAX_SEGMENTS: 6,
  STUDIO_CHAIN_SEGMENT_MAX_CHARS: 1000,
  STUDIO_CHAIN_SEGMENT_PRICE: 0.15,
}))

import StudioChainPanel from '../StudioChainPanel.vue'
import type { StudioChain, StudioCreation } from '@/api/studio'
import zhStudio from '@/i18n/locales/zh/studio'

const {
  listStudioChains,
  createChainFromVideo,
  appendStudioChainSegment,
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

function mountPanel(props: { creations?: StudioCreation[]; sourceVideo?: StudioCreation | null } = {}) {
  return mount(StudioChainPanel, {
    props: { creations: props.creations ?? [], sourceVideo: props.sourceVideo ?? null },
  })
}

function resetChainApi() {
  vi.mocked(listStudioChains).mockReset()
  vi.mocked(listStudioChains).mockResolvedValue([])
  vi.mocked(createChainFromVideo).mockReset()
  vi.mocked(appendStudioChainSegment).mockReset()
  vi.mocked(getStudioChain).mockReset()
  vi.mocked(confirmStudioChain).mockReset()
  vi.mocked(regenerateStudioChainSegment).mockReset()
  vi.mocked(stopStudioChain).mockReset()
}

describe('StudioChainPanel from-video composer (merged into video)', () => {
  beforeEach(() => {
    resetChainApi()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('shows the source player, the next-segment input, and the start button for a source video', async () => {
    const wrapper = mountPanel({ sourceVideo: videoCreation('vid_src') })
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-chain-composer"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-source-player"]').attributes('src')).toBe(
      'https://media.sujinai.com/muse/video/2026/12/vid_src.mp4',
    )
    expect(wrapper.get('[data-testid="studio-chain-composer-input"]').attributes('maxlength')).toBe('1000')
    expect(wrapper.get('[data-testid="studio-chain-start-continue"]').exists()).toBe(true)
    // No text-first editor and no character picker any more.
    expect(wrapper.find('[data-testid="studio-chain-editor"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="studio-chain-character"]').exists()).toBe(false)
    // The workspace header shows the concept line and the four steps.
    expect(wrapper.get('[data-testid="studio-chain-workspace"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="studio-chain-steps"] li')).toHaveLength(4)
    wrapper.unmount()
  })

  it('fill example writes the sample continuation into the input', async () => {
    const wrapper = mountPanel({ sourceVideo: videoCreation('vid_src') })
    await flushPromises()
    await wrapper.get('[data-testid="studio-chain-fill-example"]').trigger('click')
    expect((wrapper.get('[data-testid="studio-chain-composer-input"]').element as HTMLTextAreaElement).value)
      .toBe('studio.chains.nextSegmentExample')
    wrapper.unmount()
  })

  it('refuses to start with an empty next segment', async () => {
    const wrapper = mountPanel({ sourceVideo: videoCreation('vid_src') })
    await flushPromises()
    await wrapper.get('[data-testid="studio-chain-start-continue"]').trigger('click')
    expect(createChainFromVideo).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="studio-chain-error"]').text()).toBe('studio.chains.createError')
    wrapper.unmount()
  })

  it('starts continuing: creates the chain from the video, confirms, and opens the detail', async () => {
    const awaiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_src', source_video: true }),
      segment(1),
    ], current_index: 0 })
    const generating = makeChain({ status: 'active', segments: [
      segment(0, { status: 'done', video_id: 'vid_src', source_video: true }),
      segment(1, { status: 'generating' }),
    ], current_index: 1 })
    vi.mocked(createChainFromVideo).mockResolvedValue(awaiting)
    vi.mocked(confirmStudioChain).mockResolvedValue(generating)
    const wrapper = mountPanel({ sourceVideo: videoCreation('vid_src'), creations: [videoCreation('vid_src')] })
    await flushPromises()
    await wrapper.get('[data-testid="studio-chain-composer-input"]').setValue('the cat jumps down')
    await wrapper.get('[data-testid="studio-chain-start-continue"]').trigger('click')
    await flushPromises()

    expect(createChainFromVideo).toHaveBeenCalledWith({
      videoId: 'vid_src',
      segments: ['the cat jumps down'],
    })
    expect(confirmStudioChain).toHaveBeenCalledWith('chn_1')
    expect(wrapper.get('[data-testid="studio-chain-detail"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-progress"]').text()).toBe('studio.chains.progress')
    expect(wrapper.emitted('clear-source-video')).toBeTruthy()
    wrapper.unmount()
  })

  it('a failed confirm still opens the chain so the user can confirm by hand', async () => {
    const awaiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_src', source_video: true }),
      segment(1),
    ], current_index: 0 })
    vi.mocked(createChainFromVideo).mockResolvedValue(awaiting)
    vi.mocked(confirmStudioChain).mockRejectedValue({ status: 409 })
    const wrapper = mountPanel({ sourceVideo: videoCreation('vid_src') })
    await flushPromises()
    await wrapper.get('[data-testid="studio-chain-composer-input"]').setValue('the cat jumps down')
    await wrapper.get('[data-testid="studio-chain-start-continue"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-chain-detail"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-error"]').text()).toBe('studio.chains.confirmError')
    expect(wrapper.get('[data-testid="studio-chain-confirm"]').exists()).toBe(true)
    wrapper.unmount()
  })
})

describe('StudioChainPanel list (no editor any more)', () => {
  beforeEach(() => {
    resetChainApi()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('shows the list and the empty hint pointing at the video tab', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-chain-list"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('studio.chains.empty')
    expect(wrapper.find('[data-testid="studio-chain-composer"]').exists()).toBe(false)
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

  it('shows the chain date as local date + time, never the raw ISO timestamp', async () => {
    vi.mocked(listStudioChains).mockResolvedValue([makeChain()])
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.text()).not.toContain('2026-12-04T00:00:00Z')
    expect(wrapper.text()).toMatch(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)
    wrapper.unmount()
  })

  it('uses tabular numbers for the spent line so the amount does not shift', async () => {
    const wrapper = mountPanel({ sourceVideo: videoCreation('vid_src') })
    await flushPromises()
    expect(wrapper.get('[data-testid="studio-chain-spent"]').classes()).toContain('tabular-nums')
    wrapper.unmount()
  })
})

describe('StudioChainPanel step-by-step confirmation (Layer 3)', () => {
  beforeEach(() => {
    resetChainApi()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  /* The list mock must be set before mounting: onMounted loads the list
   * once, so seeding it after mount leaves an empty list to click in. */
  async function openChain(chain: StudioChain, props: { creations?: StudioCreation[]; sourceVideo?: StudioCreation | null } = {}) {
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
      segment(2),
    ], current_index: 1, target_steps: 3 })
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
    // The filed creation renders the segment video inline in the same view.
    expect(wrapper.get('[data-testid="studio-chain-player-0"]').exists()).toBe(true)
    await wrapper.get('[data-testid="studio-chain-confirm"]').trigger('click')
    await flushPromises()
    expect(confirmStudioChain).toHaveBeenCalledWith('chn_1')
    expect(wrapper.get('[data-testid="studio-chain-progress"]').text()).toBe('studio.chains.progress')
    wrapper.unmount()
  })

  it('a done segment that is not current shows no action buttons', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
    ], current_index: 1 })
    const wrapper = await openChain(waiting, { creations: [videoCreation('vid_1'), videoCreation('vid_2')] })
    // The current segment is the last one, so its buttons are 完成 +
    // 重新生成本段; the earlier done segment gets none.
    expect(wrapper.findAll('[data-testid="studio-chain-finish"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="studio-chain-regenerate"]')).toHaveLength(1)
    wrapper.unmount()
  })

  it('a 409 on confirm shows the confirm error, not a generic failure', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'awaiting_confirmation', video_id: 'vid_1' }),
    ], current_index: 0, target_steps: 1 })
    vi.mocked(confirmStudioChain).mockRejectedValue({ status: 409 })
    const wrapper = await openChain(waiting)
    // A single-segment chain waits on its last segment, so the button is
    // 完成 — it calls the same confirm underneath.
    await wrapper.get('[data-testid="studio-chain-finish"]').trigger('click')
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
    expect(wrapper.text()).toContain('studio.chains.segmentFailedNote')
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

  it('a finished segment video plays inline, and falls back to opening in a new tab on error', async () => {
    const open = vi.spyOn(window, 'open').mockImplementation(() => null)
    const done = makeChain({ status: 'completed', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
    ], current_index: 0, target_steps: 1 })
    const wrapper = await openChain(done, { creations: [videoCreation('vid_1')] })
    const player = wrapper.get('[data-testid="studio-chain-player-0"]')
    expect(player.attributes('src')).toBe('https://media.sujinai.com/muse/video/2026/12/vid_1.mp4')
    // The in-page player errors (the browser-side playback issue behind
    // PR #32): the cover button comes back and opens the original file.
    await player.trigger('error')
    expect(wrapper.get('[data-testid="studio-chain-video-0"]').exists()).toBe(true)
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

  it('the source segment of a from-video chain has no regenerate button', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_src', source_video: true }),
      segment(1),
    ], current_index: 0 })
    const wrapper = await openChain(waiting, { creations: [videoCreation('vid_src')] })
    // Current segment, not last: 满意，继续 shows, but the anchor footage
    // can never be re-run.
    expect(wrapper.get('[data-testid="studio-chain-confirm"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="studio-chain-regenerate"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('finishing a chain waiting on its last segment completes it without a further charge', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
    ], current_index: 1 })
    const completed = makeChain({ status: 'completed', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
    ], current_index: 1 })
    vi.mocked(confirmStudioChain).mockResolvedValue(completed)
    const wrapper = await openChain(waiting, { creations: [videoCreation('vid_1'), videoCreation('vid_2')] })
    // Last segment: no plain 满意，继续 — instead 完成 plus the writer.
    expect(wrapper.find('[data-testid="studio-chain-confirm"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="studio-chain-finish"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="studio-chain-next"]').exists()).toBe(true)
    await wrapper.get('[data-testid="studio-chain-finish"]').trigger('click')
    await flushPromises()
    expect(confirmStudioChain).toHaveBeenCalledWith('chn_1')
    expect(wrapper.text()).toContain('studio.chains.completedNote')
    wrapper.unmount()
  })

  it('continue-next appends the written segment then confirms', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
    ], current_index: 1 })
    const appended = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
      segment(2),
    ], current_index: 1, target_steps: 3 })
    const generating = makeChain({ status: 'active', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
      segment(2, { status: 'generating' }),
    ], current_index: 2, target_steps: 3 })
    vi.mocked(appendStudioChainSegment).mockResolvedValue(appended)
    vi.mocked(confirmStudioChain).mockResolvedValue(generating)
    const wrapper = await openChain(waiting, { creations: [videoCreation('vid_1'), videoCreation('vid_2')] })
    await wrapper.get('[data-testid="studio-chain-next-input"]').setValue('the cat walks to the bowl')
    await wrapper.get('[data-testid="studio-chain-continue-next"]').trigger('click')
    await flushPromises()
    expect(appendStudioChainSegment).toHaveBeenCalledWith('chn_1', 'the cat walks to the bowl')
    expect(confirmStudioChain).toHaveBeenCalledWith('chn_1')
    expect(wrapper.get('[data-testid="studio-chain-progress"]').text()).toBe('studio.chains.progress')
    wrapper.unmount()
  })

  it('continue-next refuses an empty next segment', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
    ], current_index: 1 })
    const wrapper = await openChain(waiting)
    await wrapper.get('[data-testid="studio-chain-continue-next"]').trigger('click')
    await flushPromises()
    expect(appendStudioChainSegment).not.toHaveBeenCalled()
    expect(confirmStudioChain).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="studio-chain-error"]').text()).toBe('studio.chains.createError')
    wrapper.unmount()
  })

  it('the spent line counts charged segments and the room left to grow', async () => {
    // Source ($0) + one done continuation ($0.15) + one generating
    // continuation ($0.15): $0.30 spent, 3 more segments possible.
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_src', source_video: true }),
      segment(1, { status: 'done', video_id: 'vid_1' }),
      segment(2, { status: 'done', video_id: 'vid_2' }),
    ], current_index: 2, target_steps: 3 })
    const previousT = i18nMock.t
    // The panel reads t at mount, so the interpolating stand-in must be
    // installed before mounting.
    i18nMock.t = (key: string, params?: Record<string, unknown>) => {
      if (!params) return key
      return Object.entries(params).map(([name, value]) => `${name}=${value}`).join(',')
    }
    try {
      const wrapper = await openChain(waiting)
      expect(wrapper.get('[data-testid="studio-chain-spent"]').text()).toBe('spent=$0.30,remaining=3')
      wrapper.unmount()
    } finally {
      i18nMock.t = previousT
    }
  })

  it('a full chain shows no next-segment writer', async () => {
    const waiting = makeChain({ status: 'awaiting_confirmation', segments: [
      segment(0, { status: 'done', video_id: 'vid_1' }),
      segment(1, { status: 'done', video_id: 'vid_2' }),
      segment(2, { status: 'done', video_id: 'vid_3' }),
      segment(3, { status: 'done', video_id: 'vid_4' }),
      segment(4, { status: 'done', video_id: 'vid_5' }),
      segment(5, { status: 'done', video_id: 'vid_6' }),
    ], current_index: 5, target_steps: 6 })
    const wrapper = await openChain(waiting)
    expect(wrapper.find('[data-testid="studio-chain-next"]').exists()).toBe(false)
    // Finishing is still offered.
    expect(wrapper.get('[data-testid="studio-chain-finish"]').exists()).toBe(true)
    wrapper.unmount()
  })
})

describe('StudioChainPanel copy (Layer 3)', () => {
  it('says the merged continue flow plainly in Chinese', () => {
    expect(zhStudio.studio.tabs.chains).toBe('长片')
    expect(zhStudio.studio.chains.continueNext).toContain('满意，继续拍下一段')
    expect(zhStudio.studio.chains.finish).toBe('完成')
    expect(zhStudio.studio.chains.spent).toContain('{spent}')
    expect(zhStudio.studio.chains.spent).toContain('{remaining}')
    expect(zhStudio.studio.chains.concept).toContain('6 段')
    expect(zhStudio.studio.chains.empty).toContain('续拍成长片')
    expect(zhStudio.studio.chains.segmentFailedNote).toContain('没扣费')
    expect(zhStudio.studio.actions.continueChain).toBe('续拍成长片')
  })
})
