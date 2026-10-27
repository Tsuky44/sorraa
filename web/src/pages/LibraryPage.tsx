import { useInfiniteQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { type Media, type MediaKind, listMedia } from '../api/client'
import { fill } from '../decision'
import { formatDate, plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { Monitored } from '../layout/Monitored'
import { Poster } from '../layout/Poster'
import { LIBRARY, availability, countUnits } from '../library'

const FILTERS = ['all', 'movie', 'series'] as const
const VIEWS = ['grid', 'list'] as const
type View = (typeof VIEWS)[number]

function kindOf(value: string | null): MediaKind | undefined {
  return value === 'movie' || value === 'series' ? value : undefined
}

/** How long the search waits for the next keystroke before asking the server. */
const SEARCH_DELAY_MS = 250

/** The parameters of the library showing one kind of media, matching a search, in one view. */
function parameters(kind: MediaKind | undefined, view: View, q: string): URLSearchParams {
  const params = new URLSearchParams()
  if (kind !== undefined) params.set('kind', kind)
  if (q !== '') params.set('q', q)
  if (view !== 'grid') params.set('view', view)

  return params
}

/** The address of the library showing one kind of media, matching a search, in one view. */
function address(kind: MediaKind | undefined, view: View, q: string): string {
  const query = parameters(kind, view, q).toString()

  return query === '' ? '/' : `/?${query}`
}

export function LibraryPage() {
  const [params, setParams] = useSearchParams()
  const kind = kindOf(params.get('kind'))
  const view: View = params.get('view') === 'list' ? 'list' : 'grid'
  const q = params.get('q') ?? ''
  const [text, setText] = useState(q)
  const search = text.trim()

  useEffect(() => {
    if (search === q) return
    const timer = setTimeout(() => setParams(parameters(kind, view, search), { replace: true }), SEARCH_DELAY_MS)

    return () => clearTimeout(timer)
  }, [search, q, kind, view, setParams])
  const library = useInfiniteQuery({
    queryKey: [...LIBRARY, 'list', kind ?? 'all', q],
    queryFn: ({ pageParam }) => listMedia({ kind, q: q === '' ? undefined : q, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
  })
  const items = library.data?.pages.flatMap(page => page.items) ?? []

  const toolbar = (
    <div className="toolbar">
      <search className="library-search">
        <label htmlFor="library-search" className="visually-hidden">
          {t('library.search.label')}
        </label>
        <Icon name="search" size={16} />
        <input
          id="library-search"
          type="search"
          value={text}
          spellCheck={false}
          autoComplete="off"
          placeholder={t('library.search.placeholder')}
          onChange={event => setText(event.target.value)}
        />
      </search>
      <nav className="segmented" aria-label={t('library.filter.label')}>
        {FILTERS.map(filter => (
          <Link
            key={filter}
            to={address(filter === 'all' ? undefined : filter, view, q)}
            aria-current={(kind ?? 'all') === filter ? 'true' : undefined}
          >
            {t(`library.filter.${filter}`)}
          </Link>
        ))}
      </nav>
      <nav className="segmented" aria-label={t('library.view.label')}>
        {VIEWS.map(option => (
          <Link
            key={option}
            to={address(kind, option, q)}
            aria-current={view === option ? 'true' : undefined}
            aria-label={t(`library.view.${option}`)}
            title={t(`library.view.${option}`)}
          >
            <Icon name={option} size={16} />
          </Link>
        ))}
      </nav>
      <Link to="/add" className="button">
        <Icon name="add" size={16} />
        {t('library.add')}
      </Link>
    </div>
  )

  return (
    <Page
      title={t('library.title')}
      count={library.isSuccess && !library.hasNextPage && items.length > 0 ? items.length : undefined}
      toolbar={toolbar}
    >
      {library.isPending && <p className="meta">{t('library.loading')}</p>}
      {library.isError && (
        <p role="alert" className="error">
          {t('library.error')}
        </p>
      )}
      {library.isSuccess && items.length === 0 && q !== '' && <p className="empty">{t('library.search.none')}</p>}
      {library.isSuccess && items.length === 0 && q === '' && (
        <div className="empty">
          <p>{t('library.empty')}</p>
          <Link to="/add" className="button">
            <Icon name="add" size={16} />
            {t('library.empty.add')}
          </Link>
        </div>
      )}
      {items.length > 0 && (view === 'grid' ? <Grid items={items} /> : <List items={items} />)}
      {library.hasNextPage && (
        <p className="more">
          <button
            type="button"
            className="quiet"
            disabled={library.isFetchingNextPage}
            onClick={() => void library.fetchNextPage()}
          >
            {library.isFetchingNextPage ? t('library.more.loading') : t('library.more')}
          </button>
        </p>
      )}
    </Page>
  )
}

function content(media: Media): string {
  if (media.kind !== 'series') return ''
  const { seasons, episodes } = countUnits(media.units)

  return `${seasons} ${plural(seasons, 'library.seasons')} · ${episodes} ${plural(episodes, 'library.episodes')}`
}

/** How much of a media is on disk, as a bar; nothing while nothing came out. */
function Progress({ media }: { media: Media }) {
  const { held, aired } = availability(media.units)
  if (aired === 0) return null

  return (
    <span className="bar" data-complete={held === aired} aria-hidden="true">
      <span style={{ width: `${(held / aired) * 100}%` }} />
    </span>
  )
}

/** How much of a media is on disk, in words. */
function heldText(media: Media): string {
  const { held, aired } = availability(media.units)

  return fill(t('library.held'), { held: String(held), aired: String(aired) })
}

function Grid({ items }: { items: Media[] }) {
  return (
    <ul className="grid">
      {items.map(media => {
        const { aired } = availability(media.units)

        return (
          <li key={media.id} data-monitored={media.monitored}>
            <Link to={`/media/${media.id}`} className="card">
              <span className="poster-frame">
                <Poster path={media.posterPath} title={media.title} />
                <Progress media={media} />
                <span className="poster-flag" data-monitored={media.monitored} aria-hidden="true">
                  <Icon name="bookmark" size={14} />
                </span>
              </span>
              <span className="title">{media.title}</span>
            </Link>
            <span className="meta">
              <Monitored monitored={media.monitored} />
              {t(`library.kind.${media.kind}`)} · {media.year ?? '—'}
              {media.kind === 'series' && aired > 0 && (
                <span className="ratio" title={heldText(media)}>
                  <span className="visually-hidden">{heldText(media)}</span>
                  <span aria-hidden="true">
                    {availability(media.units).held}/{aired}
                  </span>
                </span>
              )}
            </span>
          </li>
        )
      })}
    </ul>
  )
}

function List({ items }: { items: Media[] }) {
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th scope="col" className="narrow">
              <span className="visually-hidden">{t('monitored.yes')}</span>
            </th>
            <th scope="col">{t('library.column.title')}</th>
            <th scope="col">{t('library.column.kind')}</th>
            <th scope="col">{t('library.column.year')}</th>
            <th scope="col">{t('library.column.held')}</th>
            <th scope="col" className="wide-only">
              {t('library.column.content')}
            </th>
            <th scope="col" className="wide-only">
              {t('library.column.added')}
            </th>
          </tr>
        </thead>
        <tbody>
          {items.map(media => (
            <tr key={media.id}>
              <td className="narrow">
                <Monitored monitored={media.monitored} />
              </td>
              <th scope="row">
                <Link to={`/media/${media.id}`}>{media.title}</Link>
              </th>
              <td>{t(`library.kind.${media.kind}`)}</td>
              <td>{media.year ?? '—'}</td>
              <td>
                <span className="list-progress">
                  <Progress media={media} />
                  <span className="ratio">{heldText(media)}</span>
                </span>
              </td>
              <td className="wide-only">{content(media)}</td>
              <td className="wide-only nowrap">{formatDate(media.addedAt)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
