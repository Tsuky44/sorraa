import { useInfiniteQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'

import { type Media, type MediaKind, listMedia } from '../api/client'
import { formatDate, plural, t } from '../i18n'
import { Page } from '../layout/Layout'
import { Monitored } from '../layout/Monitored'
import { countUnits } from '../library'

/** Every query on the content of the library starts with this key. */
export const LIBRARY = ['media'] as const

const FILTERS = ['all', 'movie', 'series'] as const

function kindOf(value: string | null): MediaKind | undefined {
  return value === 'movie' || value === 'series' ? value : undefined
}

export function LibraryPage() {
  const [params] = useSearchParams()
  const kind = kindOf(params.get('kind'))
  const library = useInfiniteQuery({
    queryKey: [...LIBRARY, 'list', kind ?? 'all'],
    queryFn: ({ pageParam }) => listMedia({ kind, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
  })
  const items = library.data?.pages.flatMap(page => page.items) ?? []

  const filters = (
    <nav className="segmented" aria-label={t('library.filter.label')}>
      {FILTERS.map(filter => (
        <Link
          key={filter}
          to={filter === 'all' ? '/' : `/?kind=${filter}`}
          aria-current={(kind ?? 'all') === filter ? 'true' : undefined}
        >
          {t(`library.filter.${filter}`)}
        </Link>
      ))}
    </nav>
  )

  return (
    <Page title={t('library.title')} toolbar={filters}>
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
      {items.length > 0 && (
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
                <MediaRow key={media.id} media={media} />
              ))}
            </tbody>
          </table>
        </div>
      )}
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

function MediaRow({ media }: { media: Media }) {
  const { seasons, episodes } = countUnits(media.units)

  return (
    <tr>
      <td className="narrow">
        <Monitored monitored={media.monitored} />
      </td>
      <th scope="row">
        <Link to={`/media/${media.id}`}>{media.title}</Link>
      </th>
      <td>{t(`library.kind.${media.kind}`)}</td>
      <td>{media.year ?? '—'}</td>
      <td className="wide-only">
        {media.kind === 'series' &&
          `${seasons} ${plural(seasons, 'library.seasons')} · ${episodes} ${plural(episodes, 'library.episodes')}`}
      </td>
      <td className="wide-only">{formatDate(media.addedAt)}</td>
    </tr>
  )
}
