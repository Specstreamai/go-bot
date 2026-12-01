import { useEffect, useMemo, useRef } from 'react'
import { TranscriptCache } from '../chat/transcriptCache'
import { useAuthorization } from '../extensions/useAuthorization'
import { modelAuthorizationAPI, type ModelRequest } from './modelOAuth'
export function useModelAuthorization(send: ModelRequest, onChange: () => void) {
 const api = useMemo(() => modelAuthorizationAPI(send), [send]), cache = useMemo(() => new TranscriptCache(), [send])
 const state = useAuthorization(api, cache), changed = useRef(onChange); changed.current = onChange
 const id = state.attempt?.id, status = state.attempt?.status
 useEffect(() => { if (status !== 'running') return; const timer = setInterval(state.reload, 1000); return () => clearInterval(timer) }, [id, status, state.reload])
 useEffect(() => { if (status && status !== 'running') changed.current() }, [id, status])
 return state
}
