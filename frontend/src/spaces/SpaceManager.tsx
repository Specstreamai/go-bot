import { useSpaceCache } from './cacheContext'
import { useEffect, useState } from 'react'
import { newSpaceKey, spacePath, type SpaceRequest, type SpaceRow } from './bridge'
export type SpaceActionRun = {
  id: string
  status: string
  error?: string
  result: unknown
  sessionId: string
  definition: { title: string; prompt: string }
  args: unknown
  updatedAt: string
}
type Build = { id: string; status: string; error?: string; createdAt: string }
type Refresh = {
  error?: string
  lastAttempt?: string
  lastSuccess?: string
  action: string
  everySeconds: number
  paused: boolean
  nextAt: string
}
type Action = { name: string; title: string; background: boolean; fields: Record<string, { required?: boolean }> }
export function SpaceManager({
  row,
  request,
  t,
  onPreview,
  onChat,
  onChanged
}: {
  row: SpaceRow
  request: SpaceRequest
  t: (s: string) => string
  onPreview: (id: string) => void
  onChat: (id: string) => void
  onChanged: () => void
}) {
  const [builds, setBuilds] = useState<Build[]>([]),
    [actionRuns, setActionRuns] = useState<SpaceActionRun[]>([]),
    [releases, setReleases] = useState<{ revision: number; createdAt: string }[]>([]),
    [actions, setActions] = useState<Action[]>([]),
    [refresh, setRefresh] = useState<Refresh | null>(null),
    [backups, setBackups] = useState<{ id: string; createdAt: string }[]>([])
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [version, setVersion] = useState(0)
  const media = useSpaceCache().media
  const base = spacePath(row.id)
  useEffect(() => {
    let live = true
    async function load() {
      try {
        const values = await Promise.all([
          request<Build[]>(base + '/builds'),
          request<SpaceActionRun[]>(base + '/action-runs'),
          request<{ revision: number; createdAt: string }[]>(base + '/releases'),
          request<Action[]>(base + '/actions'),
          request<Refresh | null>(base + '/refresh'),
          request<{ id: string; createdAt: string }[]>(base + '/backups')
        ])
        if (live) {
          setBuilds(values[0])
          setActionRuns(values[1])
          setReleases(values[2])
          setActions(values[3])
          setRefresh(values[4])
          setBackups(values[5])
        }
      } catch {
        if (live) setError('Could not load space activity.')
      }
    }
    void load()
    const timer = setInterval(load, 3000)
    return () => {
      live = false
      clearInterval(timer)
    }
  }, [base, request, version])
  async function run(path: string, body?: unknown, method = 'POST') {
    setBusy(true)
    setError('')
    try {
      const value = await request(base + path, {
        method,
        headers: { 'Content-Type': 'application/json' },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      })
      setVersion((v) => v + 1)
      onChanged()
      return value
    } catch {
      setError('Operation failed. Please retry.')
    } finally {
      setBusy(false)
    }
  }
  function exportBackup() {
    void run('/backups').then((result) => {
      if (!result) return
      if (media) { void media.exportBackup(row.id, (result as {id:string}).id).catch(() => setError('Could not export backup.')); return }
      const url = URL.createObjectURL(new Blob([JSON.stringify(result, null, 2)], { type: 'application/json' }))
      const a = document.createElement('a')
      a.href = url
      a.download = row.id + '-backup.json'
      a.click()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    })
  }
  return (
    <div className="space-management" aria-label={t('Space management')}>
      {error && <p role="alert">{t(error)}</p>}
      <section>
        <h3>{t('Builds and preview')}</h3>
        {!builds.length && <p>{t('No build history yet.')}</p>}
        {builds.map((b) => (
          <article key={b.id}>
            <strong>{t(b.status)}</strong> <small>{new Date(b.createdAt).toLocaleString()}</small>
            {b.error && <pre>{b.error}</pre>}
            {b.status === 'ready' && (
              <div>
                <button disabled={busy} onClick={() => onPreview(b.id)}>
                  {t('Preview')}
                </button>
                <button disabled={busy} onClick={() => void run('/builds/' + b.id + '/publish')}>
                  {t('Publish')}
                </button>
                <button disabled={busy} onClick={() => void run('/builds/' + b.id, undefined, 'DELETE')}>
                  {t('Cancel build')}
                </button>
              </div>
            )}
          </article>
        ))}
      </section>
      <section>
        <h3>{t('Actions and activity')}</h3>
        <p>{t('Agent actions run only after approval here. Connector permissions still apply in their chat.')}</p>
        {actions
          .filter((a) => !a.background && !Object.values(a.fields ?? {}).some((f) => f.required))
          .map((a) => (
            <button
              disabled={busy}
              key={a.name}
              onClick={() => void run('/actions/' + a.name + '/invoke', { requestKey: newSpaceKey(), args: {} })}
            >
              {a.title}
            </button>
          ))}
        {actionRuns.map((j) => (
          <article key={j.id}>
            <strong>{j.definition.title}</strong> · {t(j.status)}
            <small>{new Date(j.updatedAt).toLocaleString()}</small>
            {j.status === 'awaiting_confirmation' && (
              <details open>
                <summary>{t('Review action')}</summary>
                <p>{j.definition.prompt}</p>
                <pre>{JSON.stringify(j.args, null, 2)}</pre>
                <button disabled={busy} onClick={() => void run('/action-runs/' + j.id + '/confirm')}>
                  {t('Approve action')}
                </button>
              </details>
            )}
            {j.error && <p role="alert">{j.error}</p>}
            {j.result != null && <pre>{JSON.stringify(j.result, null, 2)}</pre>}
            {['running', 'queued', 'awaiting_confirmation'].includes(j.status) && (
              <button disabled={busy} onClick={() => void run('/action-runs/' + j.id + '/cancel')}>
                {t('Cancel action')}
              </button>
            )}
            {['failed', 'cancelled', 'interrupted'].includes(j.status) && (
              <button
                disabled={busy}
                onClick={() => {
                  if (window.confirm(t('Check whether the previous action already changed the external service before retrying.')))
                    void run('/action-runs/' + j.id + '/retry', { requestKey: newSpaceKey() })
                }}
              >
                {t('Retry action')}
              </button>
            )}
            <button onClick={() => onChat(j.sessionId)}>{t('Open action chat')}</button>
          </article>
        ))}
      </section>
      <section>
        <h3>{t('Background refresh')}</h3>
        {refresh ? (
          <>
            {refresh.error && <p role="alert">{refresh.error}</p>}
            {refresh.lastAttempt && (
              <p>
                {t('Last attempt')}: {new Date(refresh.lastAttempt).toLocaleString()}
              </p>
            )}
            {refresh.lastSuccess && (
              <p>
                {t('Last successful update')}: {new Date(refresh.lastSuccess).toLocaleString()}
              </p>
            )}
            <p>
              {refresh.action} · {refresh.everySeconds}s · {t(refresh.paused ? 'Paused' : 'Active')}
            </p>
            <p>
              {t('Next update')}: {new Date(refresh.nextAt).toLocaleString()}
            </p>
            <button disabled={busy} onClick={() => void run('/refresh', { ...refresh, paused: !refresh.paused }, 'PUT')}>
              {t(refresh.paused ? 'Resume refresh' : 'Pause refresh')}
            </button>
            <button disabled={busy} onClick={() => void run('/refresh/run', { requestKey: newSpaceKey() })}>
              {t('Refresh now')}
            </button>
          </>
        ) : (
          <p>{t('No background refresh configured. Ask Go Bot to configure one.')}</p>
        )}
        {!refresh &&
          actions
            .filter((a) => a.background)
            .map((a) => (
              <button
                disabled={busy}
                key={a.name}
                onClick={() => void run('/refresh', { action: a.name, everySeconds: 3600, paused: false }, 'PUT')}
              >
                {t('Enable hourly refresh')}: {a.title}
              </button>
            ))}
      </section>
      <section>
        <h3>{t('Versions and recovery')}</h3>
        {releases.map((r) => (
          <article key={r.revision}>
            v{r.revision} · {new Date(r.createdAt).toLocaleString()}
            {r.revision !== row.revision && (
              <button disabled={busy} onClick={() => void run('/rollback', { targetRevision: r.revision })}>
                {t('Restore this interface')}
              </button>
            )}
          </article>
        ))}
        <button disabled={busy} onClick={exportBackup}>
          {t('Back up and export')}
        </button>
        {backups.map((b) => (
          <article key={b.id}>
            <small>{new Date(b.createdAt).toLocaleString()}</small>
            <button
              disabled={busy}
              onClick={() => {
                if (window.confirm(t('Restore data and interface from this backup? A recovery backup will be kept and refresh paused.')))
                  void run('/backups/' + b.id + '/restore', {})
              }}
            >
              {t('Restore backup')}
            </button>
          </article>
        ))}
      </section>
    </div>
  )
}
export function ActionRunNotice({
  id,
  request,
  t,
  onManage
}: {
  id: string
  request: SpaceRequest
  t: (s: string) => string
  onManage: () => void
}) {
  const [actionRuns, setActionRuns] = useState<SpaceActionRun[]>([])
  useEffect(() => {
    let live = true
    const load = () =>
      request<SpaceActionRun[]>(spacePath(id) + '/action-runs').then(
        (v) => {
          if (live) setActionRuns(v)
        },
        () => {}
      )
    void load()
    const timer = setInterval(load, 3000)
    return () => {
      live = false
      clearInterval(timer)
    }
  }, [id, request])
  const attention = actionRuns.filter((j) => ['awaiting_confirmation', 'failed', 'interrupted'].includes(j.status))
  return attention.length ? (
    <button className="space-action-run-notice" onClick={onManage}>
      {t('Actions need attention')} ({attention.length})
    </button>
  ) : null
}
