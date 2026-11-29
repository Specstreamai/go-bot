import type { Transcript } from '../chat/transcript.ts'

export const companions = [
  { id: 'curly-chick', name: 'Curly chick' },
  { id: 'orange-cat', name: 'Orange cat' },
  { id: 'headphone-fluff', name: 'Headphone fluff' },
  { id: 'ronin-mouse', name: 'Ronin mouse' },
  { id: 'mushroom-dog', name: 'Mushroom dog' },
  { id: 'fan-capybara', name: 'Capybara' },
  { id: 'ivory-robot', name: 'Ivory robot' },
  { id: 'yellow-robot', name: 'Yellow robot' },
] as const

export type CompanionId = typeof companions[number]['id']
export const defaultCompanion: CompanionId = 'headphone-fluff'
export const companionStates = ['original', 'thinking', 'working', 'daydreaming'] as const
export type CompanionState = typeof companionStates[number]
export const companionStateNames: Record<CompanionState, string> = {
  original: 'Original', thinking: 'Thinking', working: 'Working', daydreaming: 'Daydreaming',
}

export function companionId(value: unknown): CompanionId {
  return companions.find(item => item.id === value)?.id ?? defaultCompanion
}

export function hasCompanionReply(state: Transcript) {
  if (state.activeTurn === null) return false
  return state.messages.some(message => message.role === 'assistant' && message.turn === state.activeTurn &&
    message.blocks.some(block => block.type !== 'text' || block.text.length > 0)) ||
    (state.draft?.turn === state.activeTurn && Object.values(state.draft.texts).some(text => text.length > 0))
}

export function companionActivity(state: Transcript, pending = false, received = false): CompanionState {
  if (state.activeTurn === null) return pending ? 'thinking' : 'daydreaming'
  return received || hasCompanionReply(state) ? 'working' : 'thinking'
}
