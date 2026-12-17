import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { Link } from 'react-router'

import { type EpisodeJoin, type Media, listEpisodeJoins, setEpisodeJoin } from '../api/client'
import { fill } from '../decision'
import { plural, t } from '../i18n'
import { LIBRARY } from '../library'
import { formatSize } from '../search'
import { problemText } from './problem'

/** Asks for a season to be joined by per (1 keeps its numbering), its files relinked or not. */
type SetJoin = (join: EpisodeJoin, per: number, relink: boolean) => void

/**
 * The seasons of a series whose releases number one episode for several of
 * TMDb (ADR 0080): those joined, and those the files held show a join for,
 * with what applying it does. Nothing is applied without the user.
 */
export function EpisodeJoins({ mediaId, onChanged }: { mediaId: number; onChanged: (media: Media) => Promise<unknown> }) {
  const queryClient = useQueryClient()
  const titleId = useId()
  const key = [...LIBRARY, 'joins', mediaId]
  const joins = useQuery({ queryKey: key, queryFn: () => listEpisodeJoins(mediaId) })
  // Whether files were relinked here: their names are then to be renamed.
  const [relinked, setRelinked] = useState(false)
  const set = useMutation({
    mutationFn: setEpisodeJoin,
    onSuccess: async (media, change) => {
      if (change.relink) setRelinked(true)
      await onChanged(media)
      await queryClient.invalidateQueries({ queryKey: key })
    },
  })
  const shown = (joins.data ?? []).filter(join => join.state !== 'kept')
  if (shown.length === 0 && !relinked && set.error === null) return null

  const onSet: SetJoin = (join, per, relink) => set.mutate({ mediaId, season: join.seasonNumber, per, relink })

  return (
    <section className="summary episode-joins" aria-labelledby={titleId}>
      <h2 id={titleId}>{t('media.joins.title')}</h2>
      <p role="alert" className="error">
        {set.error === null ? '' : problemText(set.error)}
      </p>
      {relinked && (
        <p role="status" className="notice">
          {t('media.joins.relinked')} <Link to={`/maintenance?tab=rename&mediaId=${mediaId}`}>{t('media.order.rename')}</Link>
        </p>
      )}
      {shown.map(join => (
        <SeasonJoin key={join.seasonNumber} join={join} pending={set.isPending} onSet={onSet} />
      ))}
    </section>
  )
}

function SeasonJoin({ join, pending, onSet }: { join: EpisodeJoin; pending: boolean; onSet: SetJoin }) {
  const blocked = join.kept.length > 0
  const pendingWork = join.links.length > 0 || join.duplicates.length > 0
  const trashed = join.duplicates.reduce((total, file) => total + file.size, 0)

  return (
    <div className="season-join">
      <p>
        <strong>
          {fill(t('media.joins.season'), {
            season: String(join.seasonNumber),
            per: String(join.per),
            releases: String(join.episodes / join.per),
            episodes: String(join.episodes),
          })}
        </strong>{' '}
        <span className="meta">{join.state === 'proposed' ? t('media.joins.proposed') : t('media.joins.joined')}</span>
      </p>
      {blocked ? (
        <>
          <p className="meta">{t('media.joins.kept')}</p>
          <FileList paths={join.kept.map(file => file.path)} />
        </>
      ) : (
        pendingWork && (
          <>
            <p className="meta">
              {join.links.length > 0 && fill(plural(join.links.length, 'media.joins.links'), { count: String(join.links.length) })}{' '}
              {join.duplicates.length > 0 &&
                fill(plural(join.duplicates.length, 'media.joins.duplicates'), {
                  count: String(join.duplicates.length),
                  size: formatSize(trashed),
                })}
            </p>
            <details>
              <summary>{t('media.joins.details')}</summary>
              <ul className="join-files">
                {join.links.map(link => (
                  <li key={link.path}>
                    {fill(t('media.joins.link'), { path: link.path, from: episodes(link.from), to: episodes(link.to) })}
                  </li>
                ))}
                {join.duplicates.map(file => (
                  <li key={file.path}>{fill(t('media.joins.duplicate'), { path: file.path, size: formatSize(file.size) })}</li>
                ))}
              </ul>
            </details>
          </>
        )
      )}
      <div className="toolbar">
        {join.state === 'proposed' && (
          <>
            <button type="button" disabled={pending || blocked} onClick={() => onSet(join, join.per, true)}>
              {t('media.joins.apply')}
            </button>
            <button type="button" className="quiet" disabled={pending} onClick={() => onSet(join, 1, false)}>
              {t('media.joins.ignore')}
            </button>
          </>
        )}
        {join.state === 'joined' && (
          <>
            {pendingWork && (
              <button type="button" disabled={pending || blocked} onClick={() => onSet(join, join.per, true)}>
                {t('media.joins.relink')}
              </button>
            )}
            <button type="button" className="quiet" disabled={pending} onClick={() => onSet(join, 1, false)}>
              {t('media.joins.undo')}
            </button>
          </>
        )}
      </div>
    </div>
  )
}

function FileList({ paths }: { paths: readonly string[] }) {
  return (
    <ul className="join-files">
      {paths.map(path => (
        <li key={path}>{path}</li>
      ))}
    </ul>
  )
}

/** Episode numbers as a release writes them: E03, or E03-E04 for a run. */
function episodes(numbers: readonly number[]): string {
  const code = (n: number) => `E${String(n).padStart(2, '0')}`
  const first = numbers[0]
  const last = numbers[numbers.length - 1]
  if (first === undefined || last === undefined) return ''

  return first === last ? code(first) : `${code(first)}-${code(last)}`
}
