import { useRef } from 'react'
import type { Transcript } from '../chat/transcript'
import { companionActivity, hasCompanionReply } from './catalog'

// Once the first content arrives, retries and gaps between steps stay working
// until this actual turn ends. Text playback is deliberately not an input.
export function useCompanionActivity(session: string, transcript: Transcript, pending = false) {
  const seen = useRef({ session, turn: transcript.activeTurn, received: false })
  if (seen.current.session !== session || seen.current.turn !== transcript.activeTurn) {
    seen.current = { session, turn: transcript.activeTurn, received: false }
  }
  if (hasCompanionReply(transcript)) seen.current.received = true
  return companionActivity(transcript, pending, seen.current.received)
}
