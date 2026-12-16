import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useId, useState } from 'react'
import { Link, Outlet, useLocation } from 'react-router'

import { getAuthStatus, listQueue, logout } from '../api/client'
import { t } from '../i18n'
import { forgetLists } from '../libraryCache'
import { ADMIN, type Destination, MAIN } from '../navigation'
import { THEMES, type Theme, applyTheme, storedTheme } from '../theme'
import { AUTH } from './AuthGate'
import { CommandPalette, SHORTCUT } from './CommandPalette'
import { HealthBadge } from './HealthBadge'
import { BrandMark, Icon, type IconName } from './Icon'
import { TaskCenter } from './Tasks'

/** The query of the downloads under way, shared with the activity screen. */
export const QUEUE = ['grabs', 'queue'] as const

/** How often the menu counts the downloads under way. */
const QUEUE_COUNT_REFRESH = 20000

const THEME_ICONS: Record<Theme, IconName> = { system: 'system', light: 'sun', dark: 'moon' }

/** Whether a key press lands in a field, where `/` is a character to type. */
function typing(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))
}

/** The frame of every screen: the side menu, the page beside it, and the palette over both. */
export function Layout() {
  const [open, setOpen] = useState(false)
  const [palette, setPalette] = useState(false)
  const [theme, setTheme] = useState<Theme>(storedTheme)
  const navId = useId()
  const { pathname } = useLocation()
  const close = () => setOpen(false)
  const queryClient = useQueryClient()
  const auth = useQuery({ queryKey: AUTH, queryFn: getAuthStatus })
  const signOut = useMutation({
    mutationFn: logout,
    onSuccess: () => {
      // The lists of the library kept for the next visit leave with the session.
      forgetLists()

      return queryClient.invalidateQueries()
    },
  })
  const queue = useQuery({ queryKey: QUEUE, queryFn: listQueue, refetchInterval: QUEUE_COUNT_REFRESH })

  // On a phone the menu covers the page: Escape puts it away.
  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('keydown', onKey)

    return () => document.removeEventListener('keydown', onKey)
  }, [open])

  // Ctrl K (⌘ K) opens the palette from anywhere, and / does outside a field.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const command = (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k'
      const slash = event.key === '/' && !event.ctrlKey && !event.metaKey && !event.altKey && !typing(event.target)
      if (!command && !slash) return
      event.preventDefault()
      setOpen(false)
      setPalette(true)
    }
    document.addEventListener('keydown', onKey)

    return () => document.removeEventListener('keydown', onKey)
  }, [])

  const current = (page: Destination): boolean => {
    // The page of a media belongs to the library, every part of the settings to the settings.
    if (page.to === '/') return pathname === '/' || pathname.startsWith('/media/')
    if (page.to === '/settings') return pathname.startsWith('/settings') || pathname.startsWith('/root-folders/')

    return pathname === page.to
  }
  const item = (page: Destination, extra?: ReactNode) => (
    <li key={page.to}>
      <Link to={page.to} className="nav-item" aria-current={current(page) ? 'page' : undefined} onClick={close}>
        <Icon name={page.icon} />
        {t(page.label)}
        {extra}
      </Link>
    </li>
  )
  const downloading = queue.data?.length ?? 0

  return (
    <div className="shell">
      <header className="topbar">
        <button
          type="button"
          className="icon-button"
          aria-label={t('nav.menu')}
          aria-expanded={open}
          aria-controls={navId}
          onClick={() => setOpen(!open)}
        >
          <Icon name="menu" />
        </button>
        <Link to="/" className="brand">
          <BrandMark />
          {t('app.title')}
        </Link>
        <button type="button" className="icon-button" aria-label={t('palette.open')} onClick={() => setPalette(true)}>
          <Icon name="search" />
        </button>
      </header>

      <nav id={navId} className="sidebar" data-open={open} aria-label={t('nav.label')}>
        <Link to="/" className="brand" onClick={close}>
          <BrandMark />
          {t('app.title')}
        </Link>
        <button
          type="button"
          className="quiet palette-trigger"
          aria-keyshortcuts={SHORTCUT.includes('⌘') ? 'Meta+K' : 'Control+K'}
          onClick={() => {
            close()
            setPalette(true)
          }}
        >
          <Icon name="search" size={16} />
          {t('palette.open')}
          <kbd>{SHORTCUT}</kbd>
        </button>
        <ul>
          {MAIN.map(page =>
            item(
              page,
              page.to === '/activity' && downloading > 0 ? (
                <span className="nav-count" title={t('nav.downloading')}>
                  <span className="visually-hidden">{t('nav.downloading')} : </span>
                  {downloading}
                </span>
              ) : undefined,
            ),
          )}
        </ul>
        <p className="nav-group" aria-hidden="true">
          {t('nav.group.admin')}
        </p>
        <ul>{ADMIN.map(page => item(page, page.to === '/system' ? <HealthBadge /> : undefined))}</ul>
        <div className="sidebar-foot">
          <div className="segmented" role="group" aria-label={t('theme.label')}>
            {THEMES.map(option => (
              <button
                key={option}
                type="button"
                aria-pressed={theme === option}
                aria-label={t(`theme.${option}`)}
                title={t(`theme.${option}`)}
                onClick={() => {
                  applyTheme(option)
                  setTheme(option)
                }}
              >
                <Icon name={THEME_ICONS[option]} size={16} />
              </button>
            ))}
          </div>
          {auth.data?.signedIn === true && (
            <button type="button" className="ghost" onClick={() => signOut.mutate()}>
              <Icon name="signOut" size={16} />
              {t('auth.signOut')}
            </button>
          )}
        </div>
      </nav>
      {open && <button type="button" className="scrim" aria-label={t('nav.close')} onClick={close} />}

      <div className="content">
        <main>
          <Outlet />
        </main>
        <footer>
          <small>{t('attribution.tmdb')}</small>
        </footer>
      </div>
      {palette && <CommandPalette onClose={() => setPalette(false)} />}
      <TaskCenter />
    </div>
  )
}

/**
 * One screen: its title, an optional toolbar, then its content. `back` puts
 * the screen it belongs to before the title; `count` follows the title.
 */
export function Page({
  title,
  toolbar,
  back,
  count,
  children,
}: {
  title: string
  toolbar?: ReactNode
  back?: { to: string; label: string }
  count?: ReactNode
  children: ReactNode
}) {
  return (
    <>
      <div className="page-head">
        <div className="page-title">
          {back !== undefined && (
            <Link to={back.to} className="crumb">
              {back.label}
            </Link>
          )}
          <h1>{title}</h1>
          {count !== undefined && <span className="page-count">{count}</span>}
        </div>
        {toolbar}
      </div>
      <div className="page-body">{children}</div>
    </>
  )
}
