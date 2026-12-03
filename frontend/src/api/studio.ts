import { apiClient } from './client'
import { parseStudioCharacter, type StudioCharacterProfile } from '@/config/studioCharacters'

export interface StudioConfig {
  enabled: boolean
  image_price: number
  video_price: number
  currency: string
  retention_hours: number
  max_video_duration: number
}

export interface StudioCreation {
  id: string
  kind: 'image' | 'video'
  mode: 'generate' | 'edit' | 'image_to_video'
  prompt: string
  model: string
  aspect_ratio: string
  duration?: number
  status: string
  media_url: string
  cost: number
  error_message: string
  reference_image_url?: string
  created_at: string
  expires_at?: string | null
  expired: boolean
}

export interface StudioCreationPage {
  items: StudioCreation[]
  total: number
  page: number
  page_size: number
  pages: number
}

export interface StudioRequestError {
  status?: number
  code?: string | number
  reason?: string
  message?: string
}

export function isInsufficientBalance(error: unknown): boolean {
  const body = error as StudioRequestError | null
  if (!body || typeof body !== 'object') return false
  return body.status === 402 || body.reason === 'INSUFFICIENT_BALANCE' || body.code === 'INSUFFICIENT_BALANCE' || body.code === 402
}

export async function getStudioConfig(): Promise<StudioConfig> {
  const response = await apiClient.get<StudioConfig>('/studio/config')
  return response.data
}

export async function listStudioCreations(page = 1, pageSize = 24): Promise<StudioCreationPage> {
  const response = await apiClient.get<StudioCreationPage>('/studio/creations', {
    params: { page, page_size: pageSize },
  })
  return response.data
}

export async function generateStudioImage(input: {
  prompt: string
  aspectRatio: string
  referenceFile?: File | null
  referenceUrl?: string
}): Promise<StudioCreation> {
  if (input.referenceFile) {
    const form = new FormData()
    form.append('prompt', input.prompt)
    form.append('aspect_ratio', input.aspectRatio)
    form.append('image', input.referenceFile)
    const response = await apiClient.post<StudioCreation>('/studio/images', form, {
      timeout: 180000,
      transformRequest: [(data: FormData, headers) => {
        if (headers) {
          delete headers['Content-Type']
          delete headers['content-type']
        }
        return data
      }],
    })
    return response.data
  }
  const response = await apiClient.post<StudioCreation>('/studio/images', {
    prompt: input.prompt,
    aspect_ratio: input.aspectRatio,
    reference_image_url: input.referenceUrl || undefined,
  }, { timeout: 180000 })
  return response.data
}

export async function generateStudioVideo(input: {
  prompt: string
  aspectRatio: string
  duration: number
  referenceFile?: File | null
  referenceUrl?: string
}): Promise<StudioCreation> {
  if (input.referenceFile) {
    const form = new FormData()
    form.append('prompt', input.prompt)
    form.append('aspect_ratio', input.aspectRatio)
    form.append('duration', String(input.duration))
    form.append('image', input.referenceFile)
    const response = await apiClient.post<StudioCreation>('/studio/videos', form, {
      timeout: 60000,
      transformRequest: [(data: FormData, headers) => {
        if (headers) {
          delete headers['Content-Type']
          delete headers['content-type']
        }
        return data
      }],
    })
    return response.data
  }
  const response = await apiClient.post<StudioCreation>('/studio/videos', {
    prompt: input.prompt,
    aspect_ratio: input.aspectRatio,
    duration: input.duration,
    reference_image_url: input.referenceUrl || undefined,
  }, { timeout: 60000 })
  return response.data
}

export async function getStudioVideo(id: string): Promise<StudioCreation> {
  const response = await apiClient.get<StudioCreation>(`/studio/videos/${encodeURIComponent(id)}`)
  return response.data
}

/* Character profiles (Layer 2, backend storage): the profiles follow the
 * signed-in account across browsers and devices. The server validates and
 * normalizes each profile; the client re-parses what comes back so expired
 * reference attachments are pruned on load, exactly as before. */
export async function listStudioCharacters(): Promise<StudioCharacterProfile[]> {
  const response = await apiClient.get<StudioCharacterProfile[]>('/studio/characters')
  const items = Array.isArray(response.data) ? response.data : []
  return items
    .map((item) => parseStudioCharacter(item))
    .filter((item): item is StudioCharacterProfile => item !== null)
}

export async function createStudioCharacter(profile: StudioCharacterProfile): Promise<StudioCharacterProfile> {
  const response = await apiClient.post<StudioCharacterProfile>('/studio/characters', profile)
  const parsed = parseStudioCharacter(response.data)
  if (!parsed) throw new Error('invalid character profile returned by the server')
  return parsed
}

export async function updateStudioCharacter(profile: StudioCharacterProfile): Promise<StudioCharacterProfile> {
  const response = await apiClient.put<StudioCharacterProfile>(`/studio/characters/${encodeURIComponent(profile.id)}`, profile)
  const parsed = parseStudioCharacter(response.data)
  if (!parsed) throw new Error('invalid character profile returned by the server')
  return parsed
}

export async function deleteStudioCharacter(id: string): Promise<void> {
  await apiClient.delete(`/studio/characters/${encodeURIComponent(id)}`)
}
