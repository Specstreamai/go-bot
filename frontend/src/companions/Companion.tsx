import { useState } from 'react'
import { Check } from 'lucide-react'
import { companions, companionStates, companionStateNames, type CompanionId, type CompanionState } from './catalog'
import { useCompanion } from './CompanionContext'
import './companions.css'

const images = import.meta.glob('../assets/companions/*/*.webp', { eager: true, query: '?url', import: 'default' }) as Record<string, string>
export function companionImage(id: CompanionId, state: CompanionState = 'original') {
  return images[`../assets/companions/${id}/${state}.webp`] ?? images[`../assets/companions/${id}/original.webp`]
}

export function CompanionImage({ id: explicit, state = 'original', className }: { id?: CompanionId; state?: CompanionState; className?: string }) {
  const { id: selected } = useCompanion()
  const id = explicit ?? selected
  return <img key={id + state} className={className ? className + ' companion-image' : 'companion-image'} src={companionImage(id, state)}
    alt="" width={384} height={384} data-companion-id={id} data-companion-state={state}
    onError={event => { event.currentTarget.onerror = null; event.currentTarget.src = companionImage(id) }} />
}

export function CompanionPicker({ t }: { t: (key: string) => string }) {
  const { id, select } = useCompanion()
  const [state, setState] = useState<CompanionState>('original')
  const current = companions.find(item => item.id === id)!
  return <section className="companion-settings" aria-labelledby="companion-title">
    <header><h2 id="companion-title" className="settings-section-title">{t('Companion')}</h2>
      <p className="model-muted">{t('Choose a companion. Your choice is saved only on this device.')}</p></header>
    <div className="companion-preview">
      <CompanionImage state={state} className="companion-preview-image" />
      <div className="companion-preview-copy"><span className="model-muted">{t('Current companion')}</span><h3>{t(current.name)}</h3>
        <div className="companion-state-options" aria-label={t('Preview state')}>
          {companionStates.map(value => <button type="button" key={value} aria-pressed={state === value} onClick={() => setState(value)}>{t(companionStateNames[value])}</button>)}
        </div>
      </div>
    </div>
    <div className="companion-grid" aria-label={t('Choose a companion')}>
      {companions.map(item => <button type="button" key={item.id} className="companion-option" aria-pressed={id === item.id}
        onClick={() => select(item.id)} aria-label={t(item.name)}>
        <CompanionImage id={item.id} className="companion-option-image" />
        <span>{t(item.name)}</span>{id === item.id && <Check size={17} className="companion-check" aria-hidden="true" />}
      </button>)}
    </div>
  </section>
}
