import { useSpaceCache } from '../../frontend/src/spaces/cacheContext'
import { File, Paths } from 'expo-file-system'
import * as Sharing from 'expo-sharing'
import { useEffect, useState } from 'react'
import { Alert, ScrollView, Text, View } from 'react-native'
import type { Controller } from './api'
import { Button, Hint, Panel, ink } from './ui'
import { useLocale } from './locale'
import { spacePath, type SpaceRow } from '../../frontend/src/spaces/bridge'
import type { SpaceActionRun } from '../../frontend/src/spaces/SpaceManager'
type Build = { id: string; status: string; error?: string }
type Refresh = {
  error?: string
  lastAttempt?: string
  lastSuccess?: string
  action: string
  everySeconds: number
  paused: boolean
  nextAt: string
}
export function SpaceManager({
  api,
  row,
  onPreview,
  onChat,
  onChanged
}: {
  api: Controller
  row: SpaceRow
  onPreview: (id: string) => void
  onChat: (id: string) => void
  onChanged: () => void
}) {
  const { t } = useLocale(),
    [actionRuns, setActionRuns] = useState<SpaceActionRun[]>([]),
    [builds, setBuilds] = useState<Build[]>([]),
    [refresh, setRefresh] = useState<Refresh | null>(null),
    [versions, setVersions] = useState<{ revision: number }[]>([]),
    [backups, setBackups] = useState<{ id: string; createdAt: string }[]>([]),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [version, setVersion] = useState(0)
  const media = useSpaceCache().media
  const base = spacePath(row.id)
  useEffect(() => {
    let live = true
    async function load() {
      try {
        const [j, b, r, v, k] = await Promise.all([
          api.request<SpaceActionRun[]>(base + '/action-runs'),
          api.request<Build[]>(base + '/builds'),
          api.request<Refresh | null>(base + '/refresh'),
          api.request<{ revision: number }[]>(base + '/releases'),
          api.request<{ id: string; createdAt: string }[]>(base + '/backups')
        ])
        if (live) {
          setActionRuns(j)
          setBuilds(b)
          setRefresh(r)
          setVersions(v)
          setBackups(k)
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
  }, [api, base, version])
  async function exportBackup() {
    try {
      const value = await api.request<{id:string}>(base + '/backups', { method: 'POST' })
      if (media) { await media.exportBackup(row.id,value.id);setVersion(v=>v+1);return }
      const f = new File(Paths.cache, row.id + '-backup.json')
      f.write(JSON.stringify(value, null, 2))
      if (await Sharing.isAvailableAsync()) await Sharing.shareAsync(f.uri, { mimeType: 'application/json' })
      setVersion((v) => v + 1)
    } catch {
      setError('Could not export backup.')
    }
  }
  async function run(path: string, body?: unknown, method = 'POST') {
    setBusy(true)
    setError('')
    try {
      await api.request(base + path, {
        method,
        headers: { 'Content-Type': 'application/json' },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      })
      setVersion((v) => v + 1)
      onChanged()
    } catch {
      setError('Operation failed. Please retry.')
    } finally {
      setBusy(false)
    }
  }
  return (
    <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }}>
      <Hint error>{t(error)}</Hint>
      <Text style={{ color: ink, fontSize: 20 }}>{t('Builds and preview')}</Text>
      {builds.map((b) => (
        <Panel key={b.id}>
          <Text>{t(b.status)}</Text>
          {b.error && <Hint error>{b.error}</Hint>}
          {b.status === 'ready' && (
            <>
              <Button label={t('Preview')} onPress={() => onPreview(b.id)} />
              <Button label={t('Publish')} disabled={busy} onPress={() => void run('/builds/' + b.id + '/publish')} />
              <Button label={t('Cancel build')} disabled={busy} onPress={() => void run('/builds/' + b.id, undefined, 'DELETE')} />
            </>
          )}
        </Panel>
      ))}
      <Text style={{ color: ink, fontSize: 20 }}>{t('Actions and activity')}</Text>
      {actionRuns.map((j) => (
        <Panel key={j.id}>
          <Text>
            {j.definition.title} · {t(j.status)}
          </Text>
          <Hint>{j.definition.prompt}</Hint>
          <Text selectable>{JSON.stringify(j.args)}</Text>
          {j.error && <Hint error>{j.error}</Hint>}
          {j.result != null && <Text selectable>{JSON.stringify(j.result)}</Text>}
          {j.status === 'awaiting_confirmation' && (
            <Button label={t('Approve action')} disabled={busy} onPress={() => void run('/action-runs/' + j.id + '/confirm')} />
          )}
          {['queued', 'running', 'awaiting_confirmation'].includes(j.status) && (
            <Button label={t('Cancel action')} disabled={busy} onPress={() => void run('/action-runs/' + j.id + '/cancel')} />
          )}
          {['failed', 'cancelled', 'interrupted'].includes(j.status) && (
            <Button
              label={t('Retry action')}
              disabled={busy}
              onPress={() =>
                Alert.alert(
                  t('Retry action'),
                  t('Check whether the previous action already changed the external service before retrying.'),
                  [
                    { text: t('Cancel') },
                    { text: t('Retry action'), onPress: () => void run('/action-runs/' + j.id + '/retry', { requestKey: String(Date.now()) }) }
                  ]
                )
              }
            />
          )}
          <Button label={t('Open action chat')} onPress={() => onChat(j.sessionId)} />
        </Panel>
      ))}
      <Text style={{ color: ink, fontSize: 20 }}>{t('Background refresh')}</Text>
      {refresh ? (
        <Panel>
          {refresh.error && <Hint error>{refresh.error}</Hint>}
          {refresh.lastSuccess && (
            <Hint>
              {t('Last successful update')}: {new Date(refresh.lastSuccess).toLocaleString()}
            </Hint>
          )}
          <Text>
            {refresh.action} · {refresh.everySeconds}s · {t(refresh.paused ? 'Paused' : 'Active')}
          </Text>
          <Hint>
            {t('Next update')}: {new Date(refresh.nextAt).toLocaleString()}
          </Hint>
          <Button
            label={t(refresh.paused ? 'Resume refresh' : 'Pause refresh')}
            disabled={busy}
            onPress={() => void run('/refresh', { ...refresh, paused: !refresh.paused }, 'PUT')}
          />
          <Button label={t('Refresh now')} disabled={busy} onPress={() => void run('/refresh/run', { requestKey: String(Date.now()) })} />
        </Panel>
      ) : (
        <Hint>{t('No background refresh configured. Ask Go Bot to configure one.')}</Hint>
      )}
      <Text style={{ color: ink, fontSize: 20 }}>{t('Versions and recovery')}</Text>
      {versions
        .filter((v) => v.revision !== row.revision)
        .map((v) => (
          <Button
            key={v.revision}
            label={t('Restore this interface') + ' v' + v.revision}
            disabled={busy}
            onPress={() => void run('/rollback', { targetRevision: v.revision })}
          />
        ))}
      <Button label={t('Back up and export')} disabled={busy} onPress={() => void exportBackup()} />
      {backups.map((b) => (
        <Button
          key={b.id}
          label={t('Restore backup') + ' ' + new Date(b.createdAt).toLocaleString()}
          disabled={busy}
          onPress={() =>
            Alert.alert(
              t('Restore backup'),
              t('Restore data and interface from this backup? A recovery backup will be kept and refresh paused.'),
              [{ text: t('Cancel') }, { text: t('Restore backup'), onPress: () => void run('/backups/' + b.id + '/restore', {}) }]
            )
          }
        />
      ))}
    </ScrollView>
  )
}
