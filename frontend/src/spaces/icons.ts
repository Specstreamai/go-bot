import type { SpaceType } from './bridge'

const icons = { dashboard: 'dashboard', travel: 'map', shopping: 'cart', reading: 'book', work: 'briefcase', finance: 'wallet', health: 'heart', game: 'chess', other: 'layers' } as const satisfies Record<SpaceType, string>

export function spaceIconName(type?: string) {
  return type && Object.hasOwn(icons, type) ? icons[type as SpaceType] : icons.other
}
