import type { MessageKey } from './i18n'
import type { IconName } from './layout/Icon'

/** A screen the main menu and the command palette lead to. */
export interface Destination {
  to: string
  label: MessageKey
  icon: IconName
}

/** The screens of everyday use, in the order of the menu. */
export const MAIN: readonly Destination[] = [
  { to: '/', label: 'nav.library', icon: 'library' },
  { to: '/add', label: 'nav.add', icon: 'add' },
  { to: '/calendar', label: 'nav.calendar', icon: 'calendar' },
  { to: '/wanted', label: 'nav.wanted', icon: 'wanted' },
  { to: '/activity', label: 'nav.activity', icon: 'activity' },
]

/** The screens that set sorraa up and watch over it. */
export const ADMIN: readonly Destination[] = [
  { to: '/maintenance', label: 'nav.maintenance', icon: 'tidy' },
  { to: '/settings', label: 'nav.settings', icon: 'settings' },
  { to: '/system', label: 'nav.system', icon: 'system' },
]

/** The parts of the settings, each on a page of its own under `/settings/{slug}`. */
export const SETTINGS_SECTIONS = [
  { slug: 'folders', label: 'settings.folders.title' },
  { slug: 'profiles', label: 'settings.profiles.title' },
  { slug: 'formats', label: 'settings.formats.title' },
  { slug: 'indexers', label: 'settings.indexers.title' },
  { slug: 'clients', label: 'settings.clients.title' },
  { slug: 'shares', label: 'settings.shares.title' },
  { slug: 'import', label: 'settings.import.title' },
  { slug: 'naming', label: 'settings.naming.section' },
  { slug: 'apikeys', label: 'settings.apikeys.title' },
  { slug: 'notifications', label: 'settings.notifications.title' },
  { slug: 'cleanup', label: 'settings.cleanup.title' },
] as const satisfies readonly { slug: string; label: MessageKey }[]

export type SettingsSlug = (typeof SETTINGS_SECTIONS)[number]['slug']

/** Parts that were merged into another, by their old slug: their address leads there. */
const MOVED: ReadonlyMap<string, SettingsSlug> = new Map([
  // The scores and the simulator, and the release tester, are part of each quality profile.
  ['scores', 'profiles'],
  ['tester', 'profiles'],
  // The webhooks are one part of the notifications.
  ['webhooks', 'notifications'],
  // The language of titles is set at the top of the naming.
  ['metadata', 'naming'],
])

/** The section an old slug now belongs to; undefined for a slug that did not move. */
export function movedSection(slug: string | undefined): SettingsSlug | undefined {
  return slug === undefined ? undefined : MOVED.get(slug)
}

/** The section a slug of the address names; the first one for an unknown or missing slug. */
export function settingsSection(slug: string | undefined): SettingsSlug {
  const current = slug === undefined ? undefined : (MOVED.get(slug) ?? slug)

  return SETTINGS_SECTIONS.find(section => section.slug === current)?.slug ?? SETTINGS_SECTIONS[0].slug
}

/** Text as compared by a search: lower case, without accents. */
function folded(text: string): string {
  return text.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()
}

/** Whether every word of a query is found in a text, whatever the case and the accents. */
export function matches(text: string, query: string): boolean {
  const haystack = folded(text)

  return folded(query)
    .split(/\s+/)
    .filter(word => word !== '')
    .every(word => haystack.includes(word))
}
