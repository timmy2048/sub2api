import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, post },
}))

import {
  confirmStudioChain,
  createStudioChain,
  getStudioChain,
  listStudioChains,
  regenerateStudioChainSegment,
  stopStudioChain,
  type StudioChain,
} from '@/api/studio'

function chain(overrides: Partial<StudioChain> = {}): StudioChain {
  return {
    id: 'chn_1',
    user_id: 7,
    character_id: null,
    status: 'active',
    segments: [
      { index: 0, text: 'mist drifts, slow push-in', status: 'generating', video_id: null, error: null },
      { index: 1, text: 'the door opens', status: 'pending', video_id: null, error: null },
    ],
    current_index: 0,
    target_steps: 2,
    created_at: '2026-12-04T00:00:00Z',
    updated_at: '2026-12-04T00:00:00Z',
    ...overrides,
  }
}

describe('studio chains API (Layer 3)', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    post.mockResolvedValue({ data: chain() })
    get.mockResolvedValue({ data: chain() })
  })

  it('creates a chain with character_id and one text per segment', async () => {
    await createStudioChain({ characterId: 'char_9', segments: ['mist drifts', 'the door opens'] })

    expect(post).toHaveBeenCalledWith('/studio/chains', {
      character_id: 'char_9',
      segments: [{ text: 'mist drifts' }, { text: 'the door opens' }],
    }, { timeout: 60000 })
  })

  it('creates a chain without a character as character_id null', async () => {
    await createStudioChain({ characterId: null, segments: ['mist drifts'] })

    expect(post).toHaveBeenCalledWith('/studio/chains', {
      character_id: null,
      segments: [{ text: 'mist drifts' }],
    }, { timeout: 60000 })
  })

  it('lists chains newest first from the list endpoint', async () => {
    get.mockResolvedValue({ data: [chain({ id: 'chn_2' }), chain({ id: 'chn_1' })] })

    const items = await listStudioChains()
    expect(get).toHaveBeenCalledWith('/studio/chains')
    expect(items.map((item) => item.id)).toEqual(['chn_2', 'chn_1'])
  })

  it('returns an empty list when the backend returns a non-array', async () => {
    get.mockResolvedValue({ data: null })
    await expect(listStudioChains()).resolves.toEqual([])
  })

  it('fetches one chain by id', async () => {
    await getStudioChain('chn_1')
    expect(get).toHaveBeenCalledWith('/studio/chains/chn_1')
  })

  it('confirms the current segment with an empty body', async () => {
    await confirmStudioChain('chn_1')
    expect(post).toHaveBeenCalledWith('/studio/chains/chn_1/confirm', {})
  })

  it('regenerates one segment by index', async () => {
    await regenerateStudioChainSegment('chn_1', 1)
    expect(post).toHaveBeenCalledWith(
      '/studio/chains/chn_1/segments/1/regenerate',
      {},
      { timeout: 60000 },
    )
  })

  it('stops a chain with an empty body', async () => {
    await stopStudioChain('chn_1')
    expect(post).toHaveBeenCalledWith('/studio/chains/chn_1/stop', {})
  })
})
