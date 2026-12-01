import React, { useEffect, useRef, useState } from 'react'
import { space } from '@go-bot/spaces'
type Item = { id: string; value: { title: string; note?: string; status?: string } }
export default function App() {
  const [items, setItems] = useState<Item[]>([]),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [title, setTitle] = useState(''),
    [note, setNote] = useState(''),
    [selected, setSelected] = useState<Item>()
  const dirty = useRef(false)
  async function load() {
    if (dirty.current) return
    try {
      const {value} = await space.data.read()
      setItems(value.itinerary ?? [])
      setError('')
    } catch {
      setError('Could not load itinerary. Please reload.')
    }
  }
  useEffect(() => {
    void load()
    return space.subscribe(() => void load())
  }, [])
  async function save() {
    if (busy) return
    setBusy(true)
    try {
      const {value} = await space.data.read()
      const current: Item[] = value.itinerary ?? []
      const itinerary = selected ? current.map(i => i.id===selected.id ? {...i,value:{...i.value,note}} : i) : [...current,{id:'item-'+space.newId(),value:{title:title.trim(),note:'',status:'planned'}}]
      await space.data.write({...value,itinerary})
      dirty.current=false
      await load()
      setSelected(undefined)
      setTitle('')
      setNote('')
    } catch {
      setError('Save failed. Your text is kept. Please retry.')
    } finally {
      setBusy(false)
    }
  }
  async function calendar(item: Item) {
    setBusy(true)
    try {
      const run = await space.actions.invoke('calendar', { recordId: item.id })
      const pending = await space.actionRuns.get(run.id)
      setError('Calendar action: ' + pending.status + '. Review and approve it in Manage space.')
    } catch {
      setError('Could not request calendar action.')
    } finally {
      setBusy(false)
    }
  }
  return (
    <main>
      <style>{`body{background:#f3f6fa}main{max-width:780px;padding:24px;background:white;border:1px solid #e0e7ef;border-radius:18px}h1{margin-top:0;letter-spacing:-.7px}button{background:#edf3fa;border:1px solid #ccd9e8;border-radius:9px;padding:10px;margin:5px;color:#294d75}article{border-top:1px solid #e6ecf3;padding:16px 0}article strong{display:block;font-size:18px}p,small{color:#65768c}input,textarea{display:block;width:100%;padding:12px;border:1px solid #ccd9e8;border-radius:9px;margin:10px 0}button:disabled{opacity:.5}[role=alert]{padding:12px;background:#fff5e6;border-radius:10px}`}</style>
      <h1>My trip</h1>
      <p>Itinerary, personal notes and calendar actions in one place.</p>
      <button onClick={load} disabled={busy}>
        Reload itinerary
      </button>
      {error && <p role="alert">{error}</p>}
      <label>
        New stop
        <input value={title} onChange={(e) => {dirty.current=true;setTitle(e.target.value)}} disabled={busy} />
      </label>
      <button disabled={busy || !title.trim()} onClick={() => save()}>
        Add stop
      </button>
      {!items.length && <p>No stops yet. Add one to start planning.</p>}
      {items.map((item) => (
        <article key={item.id}>
          <strong>{item.value.title}</strong>
          <small>{item.value.status}</small>
          <p>{item.value.note || 'No personal note yet.'}</p>
          <button
            disabled={busy}
            onClick={() => {
              dirty.current=true
              setSelected(item)
              setNote(item.value.note ?? '')
            }}
          >
            Edit note for {item.value.title}
          </button>
          <button disabled={busy} onClick={() => calendar(item)}>
            Add {item.value.title} to calendar
          </button>
          <button
            disabled={busy}
            onClick={async () => {
              try {
                const {value}=await space.data.read()
                await space.data.write({...value,itinerary:(value.itinerary??[]).filter((i:Item)=>i.id!==item.id)})
                await load()
              } catch {
                setError('Could not delete. Please retry.')
              }
            }}
          >
            Remove {item.value.title}
          </button>
        </article>
      ))}
      {selected && (
        <section>
          <h2>Personal note</h2>
          <textarea aria-label="Personal note" value={note} onChange={(e) => setNote(e.target.value)} disabled={busy} />
          <button disabled={busy} onClick={save}>
            Save note
          </button>
          <button onClick={() => {dirty.current=false;setSelected(undefined)}}>Cancel edit</button>
        </section>
      )}
    </main>
  )
}
