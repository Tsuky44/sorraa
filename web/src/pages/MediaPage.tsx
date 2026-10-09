import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'

import { type Media, type Unit, getMedia } from '../api/client'
import { formatDate, plural, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { Monitored } from '../layout/Monitored'
import { Poster } from '../layout/Poster'
import { type Season, seasonsOf } from '../library'
import { LIBRARY } from './LibraryPage'
import { problemText } from './problem'

export function MediaPage() {
  const mediaId = Number(useParams().mediaId)
  const media = useQuery({
    queryKey: [...LIBRARY, 'detail', mediaId],
    queryFn: () => getMedia(mediaId),
    retry: false,
  })

  const back = (
    <Link to="/" className="back">
      <Icon name="back" />
      {t('media.back')}
    </Link>
  )

  if (media.isPending) {
    return (
      <Page title={t('media.loading')} toolbar={back}>
        <p>{t('media.loading')}</p>
      </Page>
    )
  }
  if (media.isError) {
    return (
      <Page title={t('library.title')} toolbar={back}>
        <p role="alert" className="error">
          {problemText(media.error)}
        </p>
      </Page>
    )
  }

  return (
    <Page title={media.data.title} toolbar={back}>
      <Summary media={media.data} />
      {media.data.kind === 'series' && <Seasons seasons={seasonsOf(media.data.units)} />}
    </Page>
  )
}

function Summary({ media }: { media: Media }) {
  const film = media.units.find(unit => unit.kind === 'movie')
  const facts = [t(`library.kind.${media.kind}`), String(media.year ?? t('library.year.unknown'))]
  if (media.originalTitle !== '' && media.originalTitle !== media.title) facts.push(media.originalTitle)

  return (
    <section className="summary with-poster">
      <Poster path={media.posterPath} title={media.title} />
      <div>
        <p className="facts">
          <Monitored monitored={media.monitored} /> {facts.join(' · ')}
        </p>
        <p>{media.overview === '' ? t('media.overview.none') : media.overview}</p>
        <dl>
          {film?.releaseDate !== undefined && (
            <>
              <dt>{t('media.release')}</dt>
              <dd>{formatDate(film.releaseDate)}</dd>
            </>
          )}
          <dt>{t('media.versions')}</dt>
          <dd>{media.versions.map(version => version.name).join(', ')}</dd>
          <dt>{t('library.column.added')}</dt>
          <dd>{formatDate(media.addedAt)}</dd>
        </dl>
      </div>
    </section>
  )
}

function Seasons({ seasons }: { seasons: Season[] }) {
  // The latest season first, the specials last: what is being watched now
  // sits on top.
  const ordered = [...seasons].sort((a, b) => order(b.unit) - order(a.unit))

  return (
    <section aria-labelledby="seasons-title">
      <h2 id="seasons-title">{t('media.seasons')}</h2>
      {ordered.length === 0 && <p className="empty">{t('media.seasons.none')}</p>}
      {ordered.map((season, index) => (
        <details key={season.unit.id} className="season" open={index === 0}>
          <summary>
            <Monitored monitored={season.unit.monitored} />
            <span className="title">{season.unit.title}</span>
            <span className="meta">
              {season.episodes.length} {plural(season.episodes.length, 'library.episodes')}
            </span>
          </summary>
          {season.episodes.length === 0 ? (
            <p className="empty">{t('media.episodes.none')}</p>
          ) : (
            <table>
              <thead>
                <tr>
                  <th scope="col" className="narrow">
                    <span className="visually-hidden">{t('monitored.yes')}</span>
                  </th>
                  <th scope="col" className="narrow">
                    {t('media.column.number')}
                  </th>
                  <th scope="col">{t('media.column.title')}</th>
                  <th scope="col">{t('media.column.date')}</th>
                </tr>
              </thead>
              <tbody>
                {season.episodes.map(episode => (
                  <tr key={episode.id}>
                    <td className="narrow">
                      <Monitored monitored={episode.monitored} />
                    </td>
                    <td className="narrow">{episode.episodeNumber}</td>
                    <th scope="row">{episode.title}</th>
                    <td>{episode.releaseDate === undefined ? t('media.date.unknown') : formatDate(episode.releaseDate)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </details>
      ))}
    </section>
  )
}

function order(season: Unit): number {
  return season.seasonNumber === 0 ? -1 : (season.seasonNumber ?? 0)
}
