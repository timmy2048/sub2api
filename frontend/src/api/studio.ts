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
  mode: 'generate' | 'edit' | 'image_to_video' | 'upload'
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

/* Image generation is asynchronous like video: POST /studio/images charges
 * and returns an in_progress creation immediately, the engine runs
 * server-side, and the finished image lands on the same row. Poll this
 * until the status is terminal. */
export async function getStudioImage(id: string): Promise<StudioCreation> {
  const response = await apiClient.get<StudioCreation>(`/studio/images/${encodeURIComponent(id)}`)
  return response.data
}

export function isStudioTerminal(status: string): boolean {
  return status === 'completed' || status === 'failed' || status === 'expired'
}

/* Wait for an in_progress image to finish (character turnaround views run
 * one image at a time and need the result before the next). Gives up after
 * maxAttempts polls and returns the last seen state. */
export async function waitForStudioImage(
  created: StudioCreation,
  intervalMs = 2500,
  maxAttempts = 144,
): Promise<StudioCreation> {
  let current = created
  for (let attempt = 0; attempt < maxAttempts && !isStudioTerminal(current.status); attempt++) {
    await new Promise((resolve) => setTimeout(resolve, intervalMs))
    current = await getStudioImage(current.id)
  }
  return current
}

/* Reference image upload: stores the user's own photo as a studio image,
 * so it can be picked as a character's reference image without
 * generating one first. Same multipart "image" field as the generation
 * reference upload. No generation runs, so nothing is charged. */
export async function uploadStudioReferenceImage(file: File): Promise<StudioCreation> {
  const form = new FormData()
  form.append('image', file)
  const response = await apiClient.post<StudioCreation>('/studio/uploads', form, {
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

/* Long-form video chains (Layer 3): a chain is 1–6 segments generated one
 * at a time, each extend returning the cumulative MP4. After every segment
 * the user confirms ("满意，继续") or regenerates that segment before the
 * next one starts; the final segment's video is the finished film and
 * shows up in 我的作品 through the normal video list, so there is no
 * separate "assemble" step. Each segment attempt costs $0.15, charged
 * server-side.
 *
 * Merged into video (2026-12-04): a chain no longer starts from typed
 * segments. It starts from one of the caller's finished videos
 * (createChainFromVideo — segment 0 IS that video, $0), and later
 * segments are written one at a time (appendStudioChainSegment) while the
 * chain waits for confirmation. The old text-first CreateChain endpoint
 * stays for old chains, but the panel no longer offers it. */
export type StudioChainStatus = 'active' | 'awaiting_confirmation' | 'completed' | 'failed' | 'stopped'
export type StudioChainSegmentStatus = 'pending' | 'generating' | 'awaiting_confirmation' | 'done' | 'failed'

export interface StudioChainSegment {
  index: number
  text: string
  status: StudioChainSegmentStatus
  video_id: string | null
  error: string | null
  // source_video marks segment 0 of a chain created from an existing
  // video: the anchor footage, $0, never regenerated.
  source_video?: boolean
}

export interface StudioChain {
  id: string
  user_id: number
  character_id: string | null
  status: StudioChainStatus
  segments: StudioChainSegment[]
  current_index: number
  target_steps: number
  created_at: string
  updated_at: string
}

export const STUDIO_CHAIN_MAX_SEGMENTS = 6
export const STUDIO_CHAIN_SEGMENT_MAX_CHARS = 1000
export const STUDIO_CHAIN_SEGMENT_PRICE = 0.15

export async function createStudioChain(input: { characterId: string | null; segments: string[] }): Promise<StudioChain> {
  const response = await apiClient.post<StudioChain>('/studio/chains', {
    character_id: input.characterId,
    segments: input.segments.map((text) => ({ text })),
  }, { timeout: 60000 })
  return response.data
}

/* Start a chain from one of the caller's finished videos: segment 0 is
 * that video ($0), the given continuation segments are pending, and the
 * chain lands in awaiting_confirmation. The panel passes exactly one
 * continuation; the API allows up to five. */
export async function createChainFromVideo(input: { videoId: string; segments: string[] }): Promise<StudioChain> {
  const response = await apiClient.post<StudioChain>('/studio/chains/from-video', {
    video_id: input.videoId,
    segments: input.segments.map((text) => ({ text })),
  }, { timeout: 60000 })
  return response.data
}

/* Add one pending segment to a chain waiting for confirmation. Charges
 * nothing; the confirm that starts it charges $0.15 as usual. */
export async function appendStudioChainSegment(id: string, text: string): Promise<StudioChain> {
  const response = await apiClient.post<StudioChain>(
    `/studio/chains/${encodeURIComponent(id)}/segments`,
    { text },
    { timeout: 60000 },
  )
  return response.data
}

export async function listStudioChains(): Promise<StudioChain[]> {
  const response = await apiClient.get<StudioChain[]>('/studio/chains')
  return Array.isArray(response.data) ? response.data : []
}

export async function getStudioChain(id: string): Promise<StudioChain> {
  const response = await apiClient.get<StudioChain>(`/studio/chains/${encodeURIComponent(id)}`)
  return response.data
}

export async function confirmStudioChain(id: string): Promise<StudioChain> {
  const response = await apiClient.post<StudioChain>(`/studio/chains/${encodeURIComponent(id)}/confirm`, {})
  return response.data
}

export async function regenerateStudioChainSegment(id: string, index: number): Promise<StudioChain> {
  const response = await apiClient.post<StudioChain>(
    `/studio/chains/${encodeURIComponent(id)}/segments/${index}/regenerate`,
    {},
    { timeout: 60000 },
  )
  return response.data
}

export async function stopStudioChain(id: string): Promise<StudioChain> {
  const response = await apiClient.post<StudioChain>(`/studio/chains/${encodeURIComponent(id)}/stop`, {})
  return response.data
}
