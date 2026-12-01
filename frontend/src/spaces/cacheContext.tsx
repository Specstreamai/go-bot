import { createContext, useCallback, useContext, useEffect, useSyncExternalStore } from 'react'
import type { SpaceCache } from './cache'

export const SpaceCacheContext = createContext<SpaceCache | undefined>(undefined)
export function useSpaceCache() {
  const cache = useContext(SpaceCacheContext)
  if (!cache) throw Error('Space cache provider is required')
  return cache
}
export function useCachedSpace(id: string) {
  const cache = useSpaceCache()
  const subscribe = useCallback((fn: () => void) => cache.subscribe(id, fn), [cache, id])
  const read = useCallback(() => cache.get(id), [cache, id])
  const entry = useSyncExternalStore(subscribe, read)
  useEffect(() => { void cache.ensure(id).catch(() => {}) }, [cache, id])
  return entry
}
