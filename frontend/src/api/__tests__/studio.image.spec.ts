import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get } = vi.hoisted(() => ({
  get: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { get },
}))

import { getStudioImage, isStudioTerminal, waitForStudioImage, type StudioCreation } from '@/api/studio'

function creation(status: string): StudioCreation {
  return {
    id: 'img_1', kind: 'image', mode: 'generate', prompt: 'serum drop on glass',
    model: 'muse-image', aspect_ratio: '1:1', status,
    media_url: status === 'completed' ? 'https://cdn.example/image.png' : '',
    cost: 0.008, error_message: '', created_at: new Date().toISOString(),
    expires_at: null, expired: false,
  }
}

describe('studio image polling', () => {
  beforeEach(() => {
    get.mockReset()
  })

  it('reads one image by id', async () => {
    get.mockResolvedValue({ data: creation('in_progress') })
    const item = await getStudioImage('img_1')
    expect(get).toHaveBeenCalledWith('/studio/images/img_1')
    expect(item.status).toBe('in_progress')
  })

  it('waits until the image reaches a terminal status', async () => {
    get
      .mockResolvedValueOnce({ data: creation('in_progress') })
      .mockResolvedValueOnce({ data: creation('completed') })
    const done = await waitForStudioImage(creation('in_progress'), 1, 10)
    expect(done.status).toBe('completed')
    expect(done.media_url).toBe('https://cdn.example/image.png')
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('returns immediately for an already-terminal image', async () => {
    const failed = creation('failed')
    const done = await waitForStudioImage(failed, 1, 10)
    expect(done).toBe(failed)
    expect(get).not.toHaveBeenCalled()
  })

  it('classifies terminal statuses', () => {
    expect(isStudioTerminal('completed')).toBe(true)
    expect(isStudioTerminal('failed')).toBe(true)
    expect(isStudioTerminal('expired')).toBe(true)
    expect(isStudioTerminal('in_progress')).toBe(false)
    expect(isStudioTerminal('queued')).toBe(false)
  })
})
