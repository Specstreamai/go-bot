import { useEffect, useRef, useState } from 'react'
import { BookOpen, Briefcase, ChessKnight, HeartPulse, Layers2, LayoutDashboard, Map, ShoppingCart, Wallet } from 'lucide-react'
import { spaceIconName } from './icons'
import type { SpacePresentation } from './bridge'
import { useCachedSpace, useSpaceCache } from './cacheContext'
import { SpaceDocument } from './SpaceDocument'
import './space-card.css'

const icons = { book: BookOpen, cart: ShoppingCart, dashboard: LayoutDashboard, layers: Layers2, map: Map, chess: ChessKnight, briefcase: Briefcase, wallet: Wallet, heart: HeartPulse }
export function SpaceCard({ space, onOpen, t }: {
  space: SpacePresentation
  onOpen: (id: string) => void
  t: (key: string, values?: Record<string, string | number>) => string
}) {
  const cache = useSpaceCache(), entry = useCachedSpace(space.id)
  const preview = useRef<HTMLSpanElement>(null)
  const [width, setWidth] = useState(288), [near, setNear] = useState(false)
  useEffect(() => {
    const node = preview.current
    if (!node) return
    const resize = new ResizeObserver(() => setWidth(node.clientWidth))
    const observer = new IntersectionObserver(([row]) => setNear(row.isIntersecting), { rootMargin: '180px' })
    resize.observe(node); observer.observe(node)
    return () => { resize.disconnect(); observer.disconnect() }
  }, [])
  const view = entry.view, title = view?.space.title ?? t('Space')
  const Icon = icons[spaceIconName(view?.space.type)]
  return <button type="button" className="chat-space-card" onClick={() => onOpen(space.id)} aria-label={t('Open space: {title}', { title })}>
    <span ref={preview} className="chat-space-preview" aria-hidden="true" inert>
      {view?.html && near ? <span className="chat-space-document" style={{ transform: `scale(${width / 390})` }}>
        <SpaceDocument key={entry.generation + ":" + view.data.updatedAt} id={space.id} title={title} html={view.html} request={cache.previewRequest} readOnly />
      </span> : <span className="chat-space-placeholder"><Icon size={32} strokeWidth={1.35} />{entry.error && <span>{t('Preview unavailable')}</span>}</span>}
    </span>
    <span className="chat-space-info"><Icon size={29} strokeWidth={1.65} aria-hidden="true" /><span className="chat-space-label"><strong>{title}</strong><span>{t('Space')}</span></span></span>
  </button>
}
