import { useCallback, useEffect, useRef, useState } from 'react'
import { availableModels, type AvailableModel, type ModelRequest } from './modelOAuth'

export function useChatGPTModels(send: ModelRequest, id: string, connected: boolean, onUnavailable: () => void) {
  const [models, setModels] = useState<AvailableModel[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)
  const retry = useCallback(() => setAttempt(value => value + 1), [])
  const unavailable = useRef(onUnavailable)
  unavailable.current = onUnavailable

  useEffect(() => {
    if (!connected) { setModels([]); setError(''); setLoading(false); return }
    let active = true
    setLoading(true)
    setError('')
    void availableModels(send, id).then(result => {
      if (active) {
        setModels(result.models)
        if (!result.models.length) setError('Could not load ChatGPT models. Try again.')
      }
    }, () => {
      if (active) {
        setError('Could not load ChatGPT models. Try again.')
        // A failed token renewal can invalidate the grant. Refresh the public
        // connection status so the card offers authorization instead of retrying forever.
        unavailable.current()
      }
    }).finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [send, id, connected, attempt])

  return { models, loading, error, retry }
}
