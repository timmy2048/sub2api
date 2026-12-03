import { studioTemplateFieldKeys, type StudioTemplateFields } from './studioTemplates'

/* Prompt-builder helpers (Layer 1): assemble the eight builder fields into
 * a video prompt, and toggle comma-separated segments (camera chips).
 *
 * Assembly order follows anchor's compile layering (identity lock first,
 * constraints/safety last) on top of masonmosen's six-part template:
 * header (aspect + duration) -> scene -> characters (identity lock) ->
 * beats -> camera -> lighting -> audio -> dialogue -> constraints.
 * Empty fields are skipped, so a half-filled builder still assembles. */

export function emptyBuilderFields(): StudioTemplateFields {
  return {
    scene: '',
    characters: '',
    beats: '',
    camera: '',
    lighting: '',
    audio: '',
    dialogue: '',
    constraints: '',
  }
}

export function hasBuilderContent(fields: StudioTemplateFields): boolean {
  return studioTemplateFieldKeys.some((key) => fields[key].trim().length > 0)
}

function sentence(text: string): string {
  const trimmed = text.trim()
  if (!trimmed) return ''
  return /[.!?"'”）]$/.test(trimmed) ? trimmed : `${trimmed}.`
}

export function assembleVideoPrompt(
  fields: StudioTemplateFields,
  aspectRatio: string,
  duration: number,
): string {
  const aspectLabel = aspectRatio === '9:16' ? 'Vertical 9:16' : aspectRatio
  const parts: string[] = [`${aspectLabel} video, ${duration} seconds.`]
  const scene = sentence(fields.scene)
  if (scene) parts.push(scene)
  const characters = sentence(fields.characters)
  if (characters) parts.push(characters)
  const beats = sentence(fields.beats)
  if (beats) parts.push(beats)
  const camera = fields.camera.trim()
  if (camera) parts.push(sentence(`Camera: ${camera}`))
  const lighting = fields.lighting.trim()
  if (lighting) parts.push(sentence(`Lighting: ${lighting}`))
  const audio = fields.audio.trim()
  if (audio) parts.push(sentence(`Sound: ${audio}`))
  const dialogue = fields.dialogue.trim()
  if (dialogue) parts.push(sentence(`Dialogue: ${dialogue}`))
  const constraints = sentence(fields.constraints)
  if (constraints) parts.push(constraints)
  return parts.join(' ')
}

/* Comma-separated segment helpers: the style chips and the camera chips
 * both treat a field as a list of segments, so a chip is active when one
 * segment equals its term, and toggling adds or removes exactly that
 * segment without touching the rest. */
export function splitSegments(text: string): string[] {
  return text.split(',').map((part) => part.trim()).filter((part) => part.length > 0)
}

export function hasSegment(text: string, term: string): boolean {
  const needle = term.toLowerCase()
  return splitSegments(text).some((part) => part.toLowerCase() === needle)
}

export function toggleSegment(text: string, term: string): string {
  if (hasSegment(text, term)) {
    const needle = term.toLowerCase()
    return splitSegments(text).filter((part) => part.toLowerCase() !== needle).join(', ')
  }
  const current = text.trim()
  return current ? `${current}, ${term}` : term
}
