import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { type FormEvent, useEffect, useId, useRef, useState } from 'react'

import { type ServerFolder, listServerFolders } from '../api/client'
import { fill } from '../decision'
import { plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { crumbsOf, separatorOf } from '../rootFolders'
import { formatSize } from '../search'
import { problemText } from './problem'

/** Without a folder asked for, the first mount point, else the first place that is not the top. */
function firstPlace(places: readonly ServerFolder[] | undefined): string | undefined {
  return (places?.find(place => place.place === 'mount') ?? places?.find(place => place.place !== 'root') ?? places?.[0])?.path
}

/**
 * A window to pick a folder of the server instead of typing its path: the
 * places to start from beside, the folders of the one open, and the path
 * to go to typed if need be (ADR 0039).
 */
export function ServerFolderPicker({ start, onPick, onClose }: { start: string; onPick: (path: string) => void; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const pathId = useId()
  const [asked, setAsked] = useState<string | undefined>(start.trim() === '' ? undefined : start.trim())
  const [typed, setTyped] = useState(start.trim())
  const places = useQuery({ queryKey: ['server-folders', 'places'], queryFn: () => listServerFolders({}), retry: false })
  const shown = asked ?? firstPlace(places.data?.items)
  const listing = useInfiniteQuery({
    queryKey: ['server-folders', 'folder', shown],
    queryFn: ({ pageParam }) => listServerFolders({ path: shown, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
    enabled: shown !== undefined,
    retry: false,
  })

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  function open(path: string) {
    setAsked(path)
    setTyped(path)
  }

  function go(event: FormEvent) {
    event.preventDefault()
    if (typed.trim() !== '') open(typed.trim())
  }

  const first = listing.data?.pages[0]
  const folders = listing.data?.pages.flatMap(page => page.items) ?? []
  const current = first?.path

  return (
    <dialog ref={dialog} className="search-dialog picker-dialog" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>{t('settings.folders.browse.title')}</h2>
        <button type="button" className="icon-button" aria-label={t('settings.folders.browse.close')} onClick={() => dialog.current?.close()}>
          <Icon name="close" size={16} />
        </button>
      </header>
      <div className="picker">
        <nav className="picker-places" aria-label={t('settings.folders.browse.places')}>
          <span className="nav-group">{t('settings.folders.browse.places')}</span>
          {places.isError && (
            <p role="alert" className="error">
              {problemText(places.error)}
            </p>
          )}
          {places.data?.items.map(place => (
            <button
              type="button"
              key={place.path}
              className="picker-place"
              aria-current={shown === place.path ? 'true' : undefined}
              onClick={() => open(place.path)}
            >
              <span className="path">{place.path}</span>
              <span className="meta">{t(`settings.folders.place.${place.place ?? 'media'}`)}</span>
            </button>
          ))}
        </nav>
        <div className="picker-main">
          {shown !== undefined && (
            <nav className="picker-crumbs" aria-label={t('settings.folders.browse.crumbs')}>
              {crumbsOf(shown).map((crumb, index, all) => (
                <span key={crumb.path} className="picker-crumb">
                  {/* The top ends with its separator; the others are written between. */}
                  {index > 1 && (
                    <span aria-hidden="true" className="picker-sep">
                      {separatorOf(shown)}
                    </span>
                  )}
                  {index === all.length - 1 ? (
                    <span aria-current="page">{crumb.name}</span>
                  ) : (
                    <button type="button" className="ghost" onClick={() => open(crumb.path)}>
                      {crumb.name}
                    </button>
                  )}
                </span>
              ))}
            </nav>
          )}
          <form className="picker-go" onSubmit={go}>
            <label htmlFor={pathId} className="visually-hidden">
              {t('settings.folders.browse.path')}
            </label>
            <input
              id={pathId}
              type="text"
              spellCheck={false}
              autoComplete="off"
              value={typed}
              placeholder={shown}
              onChange={event => setTyped(event.target.value)}
            />
            <button type="submit" className="quiet" disabled={typed.trim() === ''}>
              {t('settings.folders.browse.go')}
            </button>
          </form>
          <p role="alert" className="error">
            {listing.isError ? problemText(listing.error) : ''}
          </p>
          {listing.isPending && shown !== undefined && (
            <p role="status" className="meta">
              {t('settings.folders.browse.loading')}
            </p>
          )}
          <ul className="picker-list">
            {first?.parent !== undefined && (
              <li>
                <button type="button" className="picker-row muted" onClick={() => open(first.parent ?? '')}>
                  <Icon name="up" size={16} />
                  {t('settings.folders.browse.parent')}
                </button>
              </li>
            )}
            {folders.map(folder => (
              <li key={folder.path}>
                <button type="button" className="picker-row" onClick={() => open(folder.path)}>
                  <Icon name="folder" size={16} />
                  <span className="grow">{folder.name}</span>
                  {folder.rootFolderId !== undefined && <span className="picker-tag">{t('settings.folders.browse.root')}</span>}
                  <Icon name="chevronRight" size={14} />
                </button>
              </li>
            ))}
          </ul>
          {first !== undefined && folders.length === 0 && <p className="meta">{t('settings.folders.browse.empty')}</p>}
          {listing.hasNextPage && (
            <div className="more">
              <button type="button" className="quiet" disabled={listing.isFetchingNextPage} onClick={() => void listing.fetchNextPage()}>
                {t('settings.folders.browse.more')}
              </button>
            </div>
          )}
        </div>
      </div>
      <footer className="picker-foot">
        <span className="meta">
          {first !== undefined && current !== undefined && (
            <>
              <span className="path">{current}</span> · {first.total} {plural(first.total, 'settings.folders.browse.folders')}
              {first.freeBytes !== undefined && <> · {fill(t('settings.folders.browse.free'), { size: formatSize(first.freeBytes) || '0 B' })}</>}
            </>
          )}
        </span>
        <span className="actions">
          <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
            {t('settings.folders.browse.cancel')}
          </button>
          <button
            type="button"
            disabled={current === undefined}
            onClick={() => {
              if (current === undefined) return
              onPick(current)
              dialog.current?.close()
            }}
          >
            {t('settings.folders.browse.choose')}
          </button>
        </span>
      </footer>
    </dialog>
  )
}
