import { useInfiniteQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'

import { type Media, type MediaKind, listMedia } from '../api/client'
import { formatDate, plural, t } from '../i18n'
import { Page } from '../layout/Layout'
import { Monitored } from '../layout/Monitored'
import { Poster } from '../layout/Poster'
import { countUnits } from '../library'

/** Every query on the content of the library starts with this key. */
export const LIBRARY = ['media'] as const

const FILTERS = ['all', 'movie', 'series'] as const
const VIEWS = ['grid', 'list'] as const
type View = (typeof VIEWS)[number]

function kindOf(value: string | null): MediaKind | undefined {
  return value === 'movie' || value === 'series' ? value : undefined
}

/** The address of the library showing one kind of media in one view. */
function address(kind: MediaKind | undefined, view: View): string {
  const params = new URLSearchParams()
  if (kind !== undefined) params.set('kind', kind)
  if (view !== 'grid') params.set('view', view)
  const query = params.toString()

  return query === '' ? '/' : `/?${query}`
}

export function LibraryPage() {
  const [params] = useSearchParams()
  const kind = kindOf(params.get('kind'))
  const view: View = params.get('view') === 'list' ? 'list' : 'grid'
  const library = useInfiniteQuery({
    queryKey: [...LIBRARY, 'list', kind ?? 'all'],
    queryFn: ({ pageParam }) => listMedia({ kind, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
  })
  const items = library.data?.pages.flatMap(page => page.items) ?? []

  const toolbar = (
    <div className="toolbar">
      <nav className="segmented" aria-label={t('library.filter.label')}>
        {FILTERS.map(filter => (
          <Link
            key={filter}
            to={address(filter === 'all' ? undefined : filter, view)}
            aria-current={(kind ?? 'all') === filter ? 'true' : undefined}
          >
            {t(`library.filter.${filter}`)}
          </Link>
        ))}
      </nav>
      <nav className="segmented" aria-label={t('library.view.label')}>
        {VIEWS.map(option => (
          <Link key={option} to={address(kind, option)} aria-current={view === option ? 'true' : undefined}>
            {t(`library.view.${option}`)}
          </Link>
        ))}
      </nav>
    </div>
  )

  return (
    <Page title={t('library.title')} toolbar={toolbar}>
      {library.isPending && <p>{t('library.loading')}</p>}
      {library.isError && (
        <p role="alert" className="error">
          {t('library.error')}
        </p>
      )}
      {library.isSuccess && items.length === 0 && (
        <p className="empty">
          {t('library.empty')} <Link to="/add">{t('library.empty.add')}</Link>
        </p>
      )}
      {items.length > 0 && (view === 'grid' ? <Grid items={items} /> : <List items={items} />)}
      {library.hasNextPage && (
        <p>
          <button type="button" disabled={library.isFetchingNextPage} onClick={() => void library.fetchNextPage()}>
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

function Grid({ items }: { items: Media[] }) {
  return (
    <ul className="grid">
      {items.map(media => (
        <li key={media.id}>
          <Link to={`/media/${media.id}`} className="card">
            <Poster path={media.posterPath} title={media.title} />
            <span className="title">{media.title}</span>
          </Link>
          <span className="meta">
            <Monitored monitored={media.monitored} /> {t(`library.kind.${media.kind}`)} · {media.year ?? '—'}
          </span>
        </li>
      ))}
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
              <td className="wide-only">{content(media)}</td>
              <td className="wide-only">{formatDate(media.addedAt)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
