import { useSpaceCache, useCachedSpace } from '../../frontend/src/spaces/cacheContext'
import { SpaceDocument } from './SpaceDocument'
import { SpaceManager } from './SpaceManager'
import { useEffect, useMemo, useRef, useState } from 'react'
import { BackHandler, Keyboard, Pressable, ScrollView, Text, View } from 'react-native'
import { WebView } from 'react-native-webview'
import { useSafeAreaInsets } from 'react-native-safe-area-context'
import { ArrowLeft, Ellipsis } from 'lucide-react-native'
import type { Controller } from './api'
import { Button, Hint, ink, Panel, type PageChrome } from './ui'
import { useLocale } from './locale'
import { handleSpaceMessage, spacePath, type SpaceRow, type SpaceRelease } from '../../frontend/src/spaces/bridge'

export function Spaces({
  api,
  active,
  openChat,
  onExit,
  header,
  navigation,
  bottomInset,
  selectedId,
  sidebar
}: PageChrome & { api: Controller; active: boolean; openChat: (id: string) => void; onExit: () => void; selectedId?: string; sidebar?: boolean }) {
  const cache = useSpaceCache()
  const [, redraw] = useState(0)
  useEffect(() => {
    if (!selectedId) return
    const unsubscribe = cache.subscribe(selectedId, () => redraw(n => n + 1))
    void cache.ensure(selectedId).catch(() => {})
    return unsubscribe
  }, [cache, selectedId])
  const inset = useSafeAreaInsets()
  const { t } = useLocale(),
    [rows, setRows] = useState<SpaceRow[]>([]),
    [localSelected, setSelected] = useState<SpaceRow>(),
    [html, setHTML] = useState(''),
    [documentKey, setDocumentKey] = useState(''),
    [error, setError] = useState(''),
    [all, setAll] = useState(false),
    [version, setVersion] = useState(0)
  const selected = selectedId ? cache.get(selectedId).view?.space ?? rows.find(row => row.id === selectedId) : localSelected
  const [manage, setManage] = useState(false),
    [preview, setPreview] = useState<string>()
  useEffect(() => {
    setManage(false)
    setPreview(undefined)
  }, [selected?.id])
  const web = useRef<WebView<{}>>(null),
    generation = useRef(0),
    inflight = useRef(0)
  const documentSource = useMemo(() => ({ html }), [html])
  useEffect(() => {
    if (!active) return
    const listener = BackHandler.addEventListener('hardwareBackPress', () => {
      if (Keyboard.isVisible()) {
        web.current?.injectJavaScript('if(document.activeElement)document.activeElement.blur();true;')
        Keyboard.dismiss()
        return true
      }
      if (!selected) {
        onExit()
        return true
      }
      if (preview) {
        setPreview(undefined)
        setManage(true)
        return true
      }
      if (manage) {
        setManage(false)
        return true
      }
      if (sidebar) onExit()
      else setSelected(undefined)
      return true
    })
    return () => listener.remove()
  }, [active, selected?.id, manage, preview, onExit, sidebar])
  const request = cache.request
  useEffect(() => {
    if (!active) return
    let live = true
    async function load() {
      try {
        const result = await request<SpaceRow[]>('/v1/spaces')
        if (live) {
          setRows(result)
          setSelected((current) => (current ? result.find((row) => row.id === current.id) : undefined))
          setError('')
        }
      } catch {
        if (live) setError('Could not load spaces.')
      }
    }
    void load()
    const timer = setInterval(load, 10000)
    return () => {
      live = false
      clearInterval(timer)
    }
  }, [active, request, version])
  useEffect(() => {
    setHTML('')
    generation.current++
    if (!selected || !active || !preview) return
    let live = true
    void request<SpaceRelease>(spacePath(selected.id) + (preview ? '/builds/' + encodeURIComponent(preview) : '/release')).then(
      (r) => {
        if (live) {
          setHTML(r.html)
          setDocumentKey(selected.id + ':' + selected.revision + ':' + (preview ?? 'live'))
        }
      },
      () => {
        if (live) setError('Could not open space.')
      }
    )
    return () => {
      live = false
      generation.current++
    }
  }, [selected?.id, selected?.revision, active, request, preview])
  async function update(row: SpaceRow, changes: Partial<SpaceRow>) {
    try {
      const next = await request<SpaceRow>(spacePath(row.id), {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...row, ...changes })
      })
      setRows((r) => r.map((v) => (v.id === next.id ? next : v)))
      if (selected?.id === row.id) setSelected(next)
      void cache.refresh(row.id).catch(() => {})
      setVersion((v) => v + 1)
    } catch {
      setError('Could not update. Please retry.')
    }
  }
  async function message(raw: string) {
    if (!selected || raw.length > 3 * 1024 * 1024 || inflight.current >= 8) return
    const g = generation.current
    inflight.current++
    try {
      const reply = await handleSpaceMessage(JSON.parse(raw), selected.id, request, !!preview)
      if (reply && g === generation.current)
        web.current?.injectJavaScript('window.goBotSpaceReceive(' + JSON.stringify(reply).replace(/</g, '\\u003c') + ');true;')
    } catch {
    } finally {
      inflight.current--
    }
  }
  return (
    <View style={{ flex: 1, paddingBottom: selected ? bottomInset : 0 }}>
      {selected ? (
        <>
          <View style={{ paddingTop: inset.top + 10, paddingHorizontal: 16, paddingBottom: 12, borderBottomWidth: .5, borderBottomColor: '#e9e9e9', backgroundColor: '#fff' }}>
            <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 44 }}>
              {sidebar ? <View style={{ width: 44, height: 44 }} /> : <Pressable accessibilityRole="button" accessibilityLabel={t('Back')}
                onPress={() => { setSelected(undefined); setError('') }}
                style={({ pressed }) => ({ width: 40, height: 40, borderRadius: 20, alignItems: 'center', justifyContent: 'center', backgroundColor: pressed ? '#f1f1f1' : '#f6f6f6' })}>
                <ArrowLeft size={22} color={ink} strokeWidth={1.65} />
              </Pressable>}
              <Text numberOfLines={1} style={{ flex: 1, color: ink, fontSize: 17, fontWeight: '500', letterSpacing: -.25 }}>{selected.title}</Text>
              <Pressable accessibilityRole="button" accessibilityLabel={t(manage ? 'Use space' : 'Manage space')} onPress={() => { setManage(!manage); setPreview(undefined) }}
                style={({ pressed }) => ({ width: 40, height: 40, borderRadius: 20, alignItems: 'center', justifyContent: 'center', backgroundColor: pressed || manage ? '#ededed' : 'transparent' })}>
                <Ellipsis size={23} color={ink} strokeWidth={1.7} />
              </Pressable>
            </View>
            {preview && <Hint>{t('Read-only preview')}</Hint>}
            {manage && <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: 8, paddingTop: 10 }}>
              <Button label={t(selected.pinned ? 'Unpin' : 'Pin')} onPress={() => void update(selected, { pinned: !selected.pinned })} />
              <Button label={t(selected.hidden ? 'Show' : 'Hide')} onPress={() => void update(selected, { hidden: !selected.hidden })} />
              <Button
                label={t(selected.archived ? 'Restore' : 'Archive')}
                onPress={() => void update(selected, { archived: !selected.archived })}
              />
              {!!selected.sessionId && <Button label={t('Edit in chat')} onPress={() => openChat(selected.sessionId)} />}
            </View>}
            <Hint error>{t(error)}</Hint>
          </View>
          {manage && active && !selected.archived ? (
            <SpaceManager
              api={api}
              row={selected}
              onPreview={(key) => {
                setPreview(key)
                setManage(false)
              }}
              onChat={openChat}
              onChanged={() => { setVersion((v) => v + 1); void cache.refresh(selected.id).catch(() => {}) }}
            />
          ) : selected.archived ? (
            <Hint>{t('Restore this space to use it.')}</Hint>
          ) : !selected.revision ? (
            <Hint>{t('This space is waiting for its first publication.')}</Hint>
          ) : !preview && active ? (
            <CachedDocument id={selected.id} />
          ) : html && active && documentKey === selected.id + ':' + selected.revision + ':' + (preview ?? 'live') ? (
            <WebView<{}>
              key={selected.id + ':' + selected.revision + ':' + (preview ?? 'live')}
              ref={web}
              source={documentSource}
              originWhitelist={['*']}
              onMessage={(e) => void message(e.nativeEvent.data)}
              onShouldStartLoadWithRequest={(r) => r.url === 'about:blank' || r.url === 'about:srcdoc'}
              javaScriptCanOpenWindowsAutomatically={false}
              setSupportMultipleWindows={false}
              allowFileAccess={false}
              allowFileAccessFromFileURLs={false}
              allowUniversalAccessFromFileURLs={false}
              sharedCookiesEnabled={false}
              thirdPartyCookiesEnabled={false}
              domStorageEnabled={false}
              onError={() => setError('Could not open space.')}
              style={{ flex: 1, backgroundColor: '#fff' }}
            />
          ) : (
            <Hint>{t('Loading…')}</Hint>
          )}
        </>
      ) : selectedId ? (
        <View style={{ flex: 1, paddingTop: inset.top + 12, paddingHorizontal: 20, gap: 18 }}>
          {sidebar && <View style={{ width: 44, height: 44 }} />}
          <Hint error={!!error}>{t(error || 'Loading…')}</Hint>
        </View>
      ) : (
        <ScrollView contentContainerStyle={{ paddingBottom: bottomInset }}>
          {header}
          {navigation}
          <View style={{ padding: 20, gap: 14 }}>
            <Text style={{ color: ink, fontSize: 22, fontWeight: '600' }}>{t('Spaces')}</Text>
            <Hint>{t('Ask Go Bot to build a space for you, then return here to use it.')}</Hint>
            <Button label={t('Reload')} onPress={() => setVersion((v) => v + 1)} />
            <Button label={t(all ? 'Show active spaces' : 'Show hidden and archived')} onPress={() => setAll(!all)} />
            <Hint error>{t(error)}</Hint>
            {!rows.length && <Hint>{t('No spaces yet.')}</Hint>}
            {rows
              .filter((r) => all || (!r.archived && !r.hidden && r.visibleNow !== false))
              .map((row) => (
                <Pressable key={row.id} accessibilityRole="button" accessibilityLabel={row.title} onPress={() => { setSelected(row); void cache.refresh(row.id).catch(() => {}) }}>
                  <Panel>
                    <Text style={{ color: ink, fontSize: 18 }}>
                      {row.pinned ? '★ ' : ''}
                      {row.title}
                    </Text>
                    <Hint>{t(row.archived ? 'Archived' : row.revision ? 'Published' : 'Draft')}</Hint>
                  </Panel>
                </Pressable>
              ))}
          </View>
        </ScrollView>
      )}
    </View>
  )
}

function CachedDocument({ id }: { id: string }) {
  const cache = useSpaceCache()
  const entry = useCachedSpace(id), { t } = useLocale()
  const request = useMemo(() => cache.pageRequest(id), [cache, id, entry.generation])
  return entry.view?.html ? <SpaceDocument key={id + ':' + entry.generation} id={id} html={entry.view.html} request={request} /> : <View><Hint error={entry.error}>{t(entry.error ? 'Could not open space.' : 'Loading…')}</Hint>{entry.error && <Button label={t('Retry')} onPress={() => void cache.refresh(id).catch(() => {})} />}</View>
}
