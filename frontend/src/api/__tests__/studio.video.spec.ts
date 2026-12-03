import { beforeEach, describe, expect, it, vi } from 'vitest'

const { post } = vi.hoisted(() => ({
  post: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { post },
}))

import { generateStudioVideo } from '@/api/studio'

describe('generateStudioVideo reference paths', () => {
  beforeEach(() => {
    post.mockReset()
    post.mockResolvedValue({ data: { id: 'vid_new', kind: 'video', mode: 'generate', status: 'queued' } })
  })

  it('sends a picked image as reference_image_url in JSON', async () => {
    await generateStudioVideo({
      prompt: 'mist drifts, slow push-in',
      aspectRatio: '16:9',
      duration: 7,
      referenceUrl: 'https://media.sujinai.com/muse/image/2026/12/abc.webp',
    })

    expect(post).toHaveBeenCalledWith('/studio/videos', {
      prompt: 'mist drifts, slow push-in',
      aspect_ratio: '16:9',
      duration: 7,
      reference_image_url: 'https://media.sujinai.com/muse/image/2026/12/abc.webp',
    }, { timeout: 60000 })
  })

  it('sends an uploaded image as multipart FormData, including duration', async () => {
    const file = new File(['fake-png-bytes'], 'frame.png', { type: 'image/png' })

    await generateStudioVideo({
      prompt: 'mist drifts, slow push-in',
      aspectRatio: '9:16',
      duration: 7,
      referenceFile: file,
    })

    expect(post).toHaveBeenCalledTimes(1)
    const [url, body, config] = post.mock.calls[0] as [string, FormData, { timeout: number; transformRequest: Array<(data: FormData, headers?: Record<string, string>) => FormData> }]
    expect(url).toBe('/studio/videos')
    expect(config.timeout).toBe(60000)
    expect(body).toBeInstanceOf(FormData)
    expect(body.get('prompt')).toBe('mist drifts, slow push-in')
    expect(body.get('aspect_ratio')).toBe('9:16')
    expect(body.get('duration')).toBe('7')
    expect(body.get('image')).toBe(file)
    // The browser must set the multipart boundary itself, so the default
    // Content-Type is stripped (same as the image path).
    const headers: Record<string, string> = { 'Content-Type': 'multipart/form-data', 'content-type': 'multipart/form-data' }
    const returned = config.transformRequest[0](body, headers)
    expect(returned).toBe(body)
    expect(headers['Content-Type']).toBeUndefined()
    expect(headers['content-type']).toBeUndefined()
  })

  it('sends a plain video request as JSON with no reference field', async () => {
    await generateStudioVideo({ prompt: 'slow push-in', aspectRatio: '16:9', duration: 5 })

    expect(post).toHaveBeenCalledWith('/studio/videos', {
      prompt: 'slow push-in',
      aspect_ratio: '16:9',
      duration: 5,
      reference_image_url: undefined,
    }, { timeout: 60000 })
  })
})
