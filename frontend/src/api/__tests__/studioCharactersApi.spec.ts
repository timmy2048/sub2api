import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post, put, del } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  del: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, post, put, delete: del },
}))

import { createStudioCharacter, deleteStudioCharacter, listStudioCharacters, updateStudioCharacter, uploadStudioReferenceImage } from '@/api/studio'
import { emptyStudioCharacter, type StudioCharacterProfile } from '@/config/studioCharacters'

function profileFixture(): StudioCharacterProfile {
  const profile = emptyStudioCharacter()
  profile.name = '阿棠'
  profile.ageRange = '28-32'
  profile.expressions = ['平静', '好奇']
  return profile
}

describe('studio character profiles API', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    del.mockReset()
  })

  it('lists profiles and prunes expired attachments on load', async () => {
    const past = new Date(Date.now() - 60000).toISOString()
    const future = new Date(Date.now() + 3600000).toISOString()
    const live = profileFixture()
    const dead = profileFixture()
    dead.id = 'char_dead'
    dead.canonImageUrl = 'https://media.sujinai.com/muse/image/2026/12/dead.webp'
    dead.canonCreationId = 'img_dead'
    dead.canonExpiresAt = past
    dead.views.front = { imageUrl: 'https://media.sujinai.com/muse/image/2026/12/dead.webp', expiresAt: past }
    dead.views.rear = { imageUrl: 'https://media.sujinai.com/muse/image/2026/12/live.webp', expiresAt: future }
    get.mockResolvedValue({ data: [live, dead] })

    const items = await listStudioCharacters()
    expect(get).toHaveBeenCalledWith('/studio/characters')
    expect(items).toHaveLength(2)
    // The expired canon and front view are gone; the live rear view stays.
    expect(items[1].canonImageUrl).toBe('')
    expect(items[1].canonCreationId).toBe('')
    expect(items[1].canonExpiresAt).toBe('')
    expect(items[1].views.front.imageUrl).toBe('')
    expect(items[1].views.rear.imageUrl).toBe('https://media.sujinai.com/muse/image/2026/12/live.webp')
    expect(items[1].views.rear.expiresAt).toBe(future)
  })

  it('lists an empty array when the server returns a non-array payload', async () => {
    get.mockResolvedValue({ data: null })
    await expect(listStudioCharacters()).resolves.toEqual([])
  })

  it('creates a profile and returns the parsed server copy', async () => {
    const profile = profileFixture()
    post.mockResolvedValue({ data: { ...profile, updatedAt: '2030-01-01T00:00:00.000Z' } })
    const created = await createStudioCharacter(profile)
    expect(post).toHaveBeenCalledWith('/studio/characters', profile)
    expect(created.id).toBe(profile.id)
    expect(created.updatedAt).toBe('2030-01-01T00:00:00.000Z')
  })

  it('rejects when the server returns an unusable profile', async () => {
    post.mockResolvedValue({ data: { id: '', name: '' } })
    await expect(createStudioCharacter(profileFixture())).rejects.toThrow()
  })

  it('updates a profile by id', async () => {
    const profile = profileFixture()
    put.mockResolvedValue({ data: profile })
    await updateStudioCharacter(profile)
    expect(put).toHaveBeenCalledWith(`/studio/characters/${encodeURIComponent(profile.id)}`, profile)
  })

  it('deletes a profile by id', async () => {
    del.mockResolvedValue({ data: { deleted: true } })
    await deleteStudioCharacter('char_1')
    expect(del).toHaveBeenCalledWith('/studio/characters/char_1')
  })

  it('uploads a canon photo as a studio image without generating', async () => {
    const uploaded = {
      id: 'img_upload', kind: 'image', mode: 'upload', prompt: '', model: 'muse-image',
      aspect_ratio: '1:1', status: 'completed',
      media_url: 'https://media.sujinai.com/muse/image/2026/12/upload.webp', cost: 0,
      error_message: '', created_at: '2026-12-04T00:00:00.000Z', expires_at: '2026-12-04T12:00:00.000Z', expired: false,
    }
    post.mockResolvedValue({ data: uploaded })
    const file = new File(['fake-png-bytes'], 'canon.png', { type: 'image/png' })
    const created = await uploadStudioReferenceImage(file)
    expect(created.id).toBe('img_upload')
    expect(created.mode).toBe('upload')
    expect(post).toHaveBeenCalledWith('/studio/uploads', expect.any(FormData), expect.objectContaining({ timeout: 180000 }))
    const form = post.mock.calls[0][1] as FormData
    expect(form.get('image')).toBe(file)
  })
})
