import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useId, useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'

import { getAuthStatus, logout } from '../api/client'
import { t } from '../i18n'
import { THEMES, type Theme, applyTheme, storedTheme } from '../theme'
import { AUTH } from './AuthGate'
import { Icon, type IconName } from './Icon'

// Sections of the product that are not built yet: shown so the menu keeps
// its shape, but not reachable.
const SOON = [
  { key: 'nav.wanted', icon: 'wanted' },
] as const satisfies readonly { key: string; icon: IconName }[]

/** The frame of every screen: the side menu and the page beside it. */
export function Layout() {
  const [open, setOpen] = useState(false)
  const [theme, setTheme] = useState<Theme>(storedTheme)
  const navId = useId()
  const themeId = useId()
  const { pathname } = useLocation()
  // The page of a media belongs to the library.
  const inLibrary = pathname === '/' || pathname.startsWith('/media/')
  const close = () => setOpen(false)
  const queryClient = useQueryClient()
  const auth = useQuery({ queryKey: AUTH, queryFn: getAuthStatus })
  const signOut = useMutation({ mutationFn: logout, onSuccess: () => queryClient.invalidateQueries() })

  // On a phone the menu covers the page: Escape puts it away.
  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('keydown', onKey)

    return () => document.removeEventListener('keydown', onKey)
  }, [open])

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
        <span className="brand">{t('app.title')}</span>
      </header>

      <nav id={navId} className="sidebar" data-open={open} aria-label={t('nav.label')}>
        <Link to="/" className="brand" onClick={close}>
          {t('app.title')}
        </Link>
        <ul>
          <li>
            <Link to="/" className="nav-item" aria-current={inLibrary ? 'page' : undefined} onClick={close}>
              <Icon name="library" />
              {t('nav.library')}
            </Link>
            <ul>
              <li>
                <NavLink to="/add" className="nav-item sub" onClick={close}>
                  <Icon name="add" />
                  {t('nav.add')}
                </NavLink>
              </li>
            </ul>
          </li>
          <li>
            <NavLink to="/calendar" className="nav-item" onClick={close}>
              <Icon name="calendar" />
              {t('nav.calendar')}
            </NavLink>
          </li>
          {SOON.map(item => (
            <li key={item.key}>
              <span className="nav-item soon" aria-disabled="true">
                <Icon name={item.icon} />
                {t(item.key)}
                <span className="badge">{t('nav.soon')}</span>
              </span>
            </li>
          ))}
          <li>
            <NavLink to="/activity" className="nav-item" onClick={close}>
              <Icon name="activity" />
              {t('nav.activity')}
            </NavLink>
          </li>
          <li>
            <NavLink to="/settings" className="nav-item" onClick={close}>
              <Icon name="settings" />
              {t('nav.settings')}
            </NavLink>
          </li>
          <li>
            <NavLink to="/system" className="nav-item" onClick={close}>
              <Icon name="system" />
              {t('nav.system')}
            </NavLink>
          </li>
        </ul>
        <div className="sidebar-foot">
          <label htmlFor={themeId}>{t('theme.label')}</label>
          <select
            id={themeId}
            value={theme}
            onChange={event => {
              const next = event.target.value as Theme
              applyTheme(next)
              setTheme(next)
            }}
          >
            {THEMES.map(option => (
              <option key={option} value={option}>
                {t(`theme.${option}`)}
              </option>
            ))}
          </select>
          {auth.data?.signedIn === true && (
            <button type="button" className="quiet" onClick={() => signOut.mutate()}>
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
    </div>
  )
}

/** One screen: its title, an optional toolbar, then its content. */
export function Page({ title, toolbar, children }: { title: string; toolbar?: ReactNode; children: ReactNode }) {
  return (
    <>
      <div className="page-head">
        <h1>{title}</h1>
        {toolbar}
      </div>
      <div className="page-body">{children}</div>
    </>
  )
}
