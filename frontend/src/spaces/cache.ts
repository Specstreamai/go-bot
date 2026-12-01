import type { SpaceMediaTransport } from './media.ts'
import { spacePath, type SpaceRequest, type SpaceRow } from './bridge.ts'

export type SpaceData = { value: Record<string, unknown>; updatedAt: string }
export type SpaceView = { space: SpaceRow; html: string; data: SpaceData; state: Record<string, unknown> }
export type StoredSpace = { view: SpaceView; shows: Record<string, number>; fetchedAt?: number }
export type SpaceStorage = { read(id: string): Promise<StoredSpace | undefined>; write(id: string, value: StoredSpace): Promise<void> }
export type CachedSpace = { view?: SpaceView; loading: boolean; error: boolean; generation: number }

// One cache per account. Rendering history only ensures missing entries; only
// a new showspace event or explicit navigation requests a refresh.
export class SpaceCache {
  private entries = new Map<string, CachedSpace>()
  private shows = new Map<string, Record<string, number>>()
  private listeners = new Map<string, Set<() => void>>()
  private hydration = new Map<string, Promise<void>>()
  private flights = new Map<string, Promise<SpaceView>>()
  private fetchedAt = new Map<string, number>()
  private startedAt = new Map<string, number>()
  private dirty = new Set<string>()
  private saves = new Map<string, Promise<void>>()
  private network: SpaceRequest
  private storage: SpaceStorage
  readonly media?: SpaceMediaTransport
  constructor(network: SpaceRequest, storage: SpaceStorage, media?: SpaceMediaTransport) { this.network = network; this.storage = storage; this.media = media }
  get(id: string): CachedSpace {
    let entry = this.entries.get(id)
    if (!entry) { entry = { loading: false, error: false, generation: 0 }; this.entries.set(id, entry) }
    return entry
  }
  subscribe(id: string, fn: () => void) {
    let set = this.listeners.get(id)
    if (!set) this.listeners.set(id, set = new Set())
    set.add(fn)
    return () => { set.delete(fn); if (!set.size) this.listeners.delete(id) }
  }
  private set(id: string, changes: Partial<CachedSpace>) {
    this.entries.set(id, { ...this.get(id), ...changes })
    this.listeners.get(id)?.forEach(fn => fn())
  }
  private hydrate(id: string) {
    let load = this.hydration.get(id)
    if (!load) {
      load = this.storage.read(id).then(saved => {
        if (saved?.view?.space.id === id) {
          this.shows.set(id, saved.shows ?? {})
          this.fetchedAt.set(id, saved.fetchedAt ?? 0)
          this.set(id, { view: saved.view })
        }
      }).catch(() => {})
      this.hydration.set(id, load)
    }
    return load
  }
  private persist(id: string) {
    const view = this.get(id).view
    if (!view) return
    const saved: StoredSpace = { view, shows: { ...this.shows.get(id) }, fetchedAt: this.fetchedAt.get(id) }
    const previous = this.saves.get(id) ?? Promise.resolve()
    const next = previous.then(() => this.storage.write(id, saved)).catch(() => {})
    this.saves.set(id, next)
    void next.then(() => { if (this.saves.get(id) === next) this.saves.delete(id) })
  }
  async ensure(id: string): Promise<SpaceView> {
    await this.hydrate(id)
    return this.get(id).view ?? this.refresh(id)
  }
  async refresh(id: string): Promise<SpaceView> {
    await this.hydrate(id)
    const existing = this.flights.get(id)
    if (existing) return existing
    this.startedAt.set(id, Date.now())
    this.set(id, { loading: true, error: false })
    const flight = (async () => {
      try {
        let view: SpaceView
        do {
          this.dirty.delete(id)
          view = await this.network<SpaceView>(spacePath(id) + '/view')
          if (view.space.id !== id) throw Error('Unexpected Space')
          const previous = this.get(id)
          const changed = JSON.stringify(previous.view) !== JSON.stringify(view)
          this.fetchedAt.set(id, Date.now())
          this.set(id, { view, error: false, generation: previous.generation + (changed ? 1 : 0) })
        } while (this.dirty.has(id))
        this.persist(id)
        return view!
      } catch (error) {
        this.set(id, { error: true })
        throw error
      } finally { this.flights.delete(id); this.set(id, { loading: false }) }
    })()
    this.flights.set(id, flight)
    return flight
  }
  async shown(id: string, sessionId: string, seq: number, replay = false, time?: number) {
    await this.hydrate(id)
    const shows = this.shows.get(id) ?? {}
    if (seq <= (shows[sessionId] ?? -1)) return
    this.shows.set(id, { ...shows, [sessionId]: seq })
    if (replay && this.get(id).view && (time === undefined || time <= (this.fetchedAt.get(id) ?? 0))) {
      this.persist(id)
      return
    }
    if (this.flights.has(id) && (!replay || time !== undefined && time > (this.startedAt.get(id) ?? 0))) this.dirty.add(id)
    await this.refresh(id)
  }
  // Bridge reads use the same data as the interface, and successful writes feed
  // it back into the cache without remounting the active editor on every save.
  request: SpaceRequest = async <T>(path: string, options?: RequestInit): Promise<T> => {
    const match = /^\/v1\/spaces\/([^/]+)\/(data|state)$/.exec(path)
    const method = options?.method ?? 'GET'
    const result = await this.network<T>(path, options)
    if (match) {
      const id = decodeURIComponent(match[1]), entry = this.get(id)
      if (entry.view && match[2] === 'data' && (method === 'PUT' || method === 'GET')) {
        this.set(id, { view: { ...entry.view, data: result as SpaceData } }); this.persist(id)
      } else if (entry.view && match[2] === 'state' && method === 'GET' && JSON.stringify(entry.view.state) !== JSON.stringify(result)) {
        this.set(id, { view: { ...entry.view, state: result as Record<string, unknown> } }); this.persist(id)
      }
    }
    return result
  }
  pageRequest(id: string): SpaceRequest {
    let initialDataRead = true
    return async <T>(path: string, options?: RequestInit): Promise<T> => {
      if (path === spacePath(id) + '/data' && (options?.method ?? 'GET') === 'GET' && initialDataRead) {
        initialDataRead = false
        return (await this.ensure(id)).data as T
      }
      return this.request<T>(path, options)
    }
  }
  previewRequest: SpaceRequest = async <T>(path: string): Promise<T> => {
    const match = /^\/v1\/spaces\/([^/]+)\/(data|state)$/.exec(path)
    if (!match) throw Error('Read-only preview')
    const view = await this.ensure(decodeURIComponent(match[1]))
    return (match[2] === 'data' ? view.data : view.state) as T
  }
}
