import { useQuery } from '@tanstack/react-query'
import { type KeyboardEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { useNavigate } from 'react-router'

import { type MediaKind, listLibraryItems } from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { LIBRARY } from '../library'
import { ADMIN, MAIN, SETTINGS_SECTIONS, matches } from '../navigation'
import { Icon, type IconName } from './Icon'
import { Poster } from './Poster'

/** How long the palette waits for the next keystroke before asking the library. */
const SEARCH_DELAY_MS = 150

/** How many titles of the library the palette lists at most. */
const TITLES = 8

/** One line of the palette: where it leads, under which heading. */
interface Option {
  key: string
  group: 'pages' | 'titles' | 'add'
  to: string
  label: string
  hint?: string
  icon?: IconName
  poster?: { path: string; title: string }
}

/** Whether the platform names its command key ⌘ rather than Ctrl. */
export const APPLE = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent)

/** The keys that open the palette, as the platform writes them. */
export const SHORTCUT = APPLE ? '⌘ K' : 'Ctrl K'

/**
 * Goes anywhere from the keyboard: a screen, a part of the settings, a title
 * of the library, or the search for a new one. Opens over the page and closes
 * once something is chosen.
 */
export function CommandPalette({ onClose }: { onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const navigate = useNavigate()
  const listId = useId()
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const typed = text.trim()

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  useEffect(() => {
    const timer = setTimeout(() => setQuery(typed), SEARCH_DELAY_MS)

    return () => clearTimeout(timer)
  }, [typed])

  const titles = useQuery({
    queryKey: [...LIBRARY, 'palette', query],
    queryFn: () => listLibraryItems({ q: query, limit: TITLES }),
    enabled: query !== '',
    staleTime: 30000,
  })

  const options: Option[] = [
    ...[...MAIN, ...ADMIN]
      .filter(page => matches(t(page.label), typed))
      .map(page => ({ key: page.to, group: 'pages' as const, to: page.to, label: t(page.label), icon: page.icon })),
    ...(typed === ''
      ? []
      : SETTINGS_SECTIONS.filter(section => matches(`${t('nav.settings')} ${t(section.label)}`, typed)).map(section => ({
          key: `settings-${section.slug}`,
          group: 'pages' as const,
          to: `/settings/${section.slug}`,
          label: t(section.label),
          hint: t('nav.settings'),
          icon: 'settings' as const,
        }))),
    ...(query === '' || typed === ''
      ? []
      : (titles.data?.items ?? []).slice(0, TITLES).map(media => ({
          key: `media-${media.id}`,
          group: 'titles' as const,
          to: `/media/${media.id}`,
          label: media.title,
          hint: [t(`library.kind.${media.kind}`), media.year].filter(Boolean).join(' · '),
          poster: { path: media.posterPath, title: media.title },
        }))),
    ...(typed === '' ? [] : (['movie', 'series'] as const).map(kind => addOption(kind, typed))),
  ]
  const current = Math.min(active, options.length - 1)

  function choose(option: Option | undefined) {
    if (option === undefined) return
    dialog.current?.close()
    void navigate(option.to)
  }

  function onKeyDown(event: KeyboardEvent) {
    const moves: Record<string, number> = { ArrowDown: 1, ArrowUp: -1 }
    const move = moves[event.key]
    if (move !== undefined && options.length > 0) {
      event.preventDefault()
      setActive((current + move + options.length) % options.length)
    } else if (event.key === 'Enter') {
      event.preventDefault()
      choose(options[current])
    }
  }

  const optionId = (index: number) => `${listId}-${index}`
  const lines: ReactNode[] = []
  options.forEach((option, index) => {
    if (index === 0 || options[index - 1]?.group !== option.group) {
      lines.push(
        <li key={`group-${option.group}`} role="presentation" className="palette-group">
          {t(`palette.group.${option.group}`)}
        </li>,
      )
    }
    lines.push(
      <li
        key={option.key}
        id={optionId(index)}
        role="option"
        tabIndex={-1}
        aria-selected={index === current}
        className="palette-option"
        onMouseMove={() => setActive(index)}
        onMouseDown={event => event.preventDefault()}
        onClick={() => choose(option)}
        onKeyDown={onKeyDown}
      >
        {option.poster === undefined ? (
          <Icon name={option.icon ?? 'forward'} />
        ) : (
          <Poster path={option.poster.path} title={option.poster.title} />
        )}
        <span>{option.label}</span>
        {option.hint !== undefined && <span className="meta">{option.hint}</span>}
      </li>,
    )
  })

  return (
    <dialog ref={dialog} className="palette" aria-label={t('palette.label')} onClose={onClose}>
      <div className="palette-input">
        <Icon name="search" />
        <input
          type="text"
          role="combobox"
          aria-label={t('palette.label')}
          aria-expanded="true"
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={options.length === 0 ? undefined : optionId(current)}
          placeholder={t('palette.placeholder')}
          spellCheck={false}
          autoComplete="off"
          value={text}
          onChange={event => {
            setText(event.target.value)
            setActive(0)
          }}
          onKeyDown={onKeyDown}
        />
        <kbd>Esc</kbd>
      </div>
      <ul id={listId} role="listbox" aria-label={t('palette.label')} className="palette-list">
        {lines}
      </ul>
      {options.length === 0 && <p className="palette-empty">{t('palette.none')}</p>}
      <div className="palette-foot" aria-hidden="true">
        <span>
          <kbd>↑</kbd> <kbd>↓</kbd> {t('palette.hint.move')}
        </span>
        <span>
          <kbd>↵</kbd> {t('palette.hint.open')}
        </span>
      </div>
    </dialog>
  )
}

/** The line that looks a new title up, to add it. */
function addOption(kind: MediaKind, query: string): Option {
  return {
    key: `add-${kind}`,
    group: 'add',
    to: `/add?${new URLSearchParams({ kind, q: query }).toString()}`,
    label: fill(t(`palette.add.${kind}`), { query }),
    icon: kind === 'movie' ? 'movie' : 'series',
  }
}
