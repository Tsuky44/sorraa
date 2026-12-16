import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useMemo, useState } from 'react'

import {
  type FoundRelease,
  type Grab,
  type IndexerAnswer,
  type Media,
  type EpisodeVerdict,
  type Rejection,
  type ReleaseSearch,
  grabRelease,
  listGrabs,
  listQualities,
  searchMedia,
  searchReleases,
} from '../api/client'
import { fileScoreText } from '../choice'
import { episodeRuns, fill, rankingNotes, rejectionValues } from '../decision'
import { type MessageKey, formatDateTime, plural, t } from '../i18n'
import { seasonsOf } from '../library'
import { type ReleaseSort, BEST_FIRST, ageOf, filterReleases, formatSize, nextOrder, percent, searchChoices, sortReleases } from '../search'
import { GrabStatus } from './ActivityPage'
import { problemText } from './problem'

/** What one indexer answered, in a few words. */
function answerText(answer: IndexerAnswer): string {
  if (answer.failure === undefined) return `${answer.name} : ${answer.releases} ${plural(answer.releases, 'search.releases')}`
  const until = answer.retryAt === undefined ? '' : ` (${fill(t('search.retry'), { at: formatDateTime(answer.retryAt) })})`

  return `${answer.name} : ${t(`indexer.failure.${answer.failure}`)}${until}`
}

/** The missing episodes a season pack brings, written as runs. */
function missingText(missing: readonly number[]): string {
  return fill(t('decision.missingEpisodes'), {
    episodes: episodeRuns(missing, (from, to) => fill(t('decision.episodeRange'), { from: String(from), to: String(to) })),
  })
}

/** Asks the indexers for a media, or a part of it, and shows every release with its decision. */
export function ReleaseSearchPanel({ media }: { media: Media }) {
  const [unitId, setUnitId] = useState<number>()
  const choiceId = useId()
  const search = useMutation({ mutationFn: searchReleases })
  const automatic = useMutation({ mutationFn: searchMedia })
  const choices = media.kind === 'series' ? searchChoices(seasonsOf(media.units)) : []

  return (
    <section aria-labelledby="release-search-title">
      <h2 id="release-search-title">{t('search.title')}</h2>
      <p className="meta">{t('search.hint')}</p>
      <div className="search">
        {choices.length > 0 && (
          <>
            <label htmlFor={choiceId}>{t('search.what')}</label>
            <select
              id={choiceId}
              value={unitId ?? ''}
              onChange={event => setUnitId(event.target.value === '' ? undefined : Number(event.target.value))}
            >
              <option value="">{t('search.what.all')}</option>
              {choices.map(choice => (
                <option key={choice.unitId} value={choice.unitId}>
                  {choice.label}
                </option>
              ))}
            </select>
          </>
        )}
        <button type="button" disabled={search.isPending} onClick={() => search.mutate({ mediaId: media.id, unitId })}>
          {search.isPending ? t('search.pending') : t('search.submit')}
        </button>
        <button type="button" className="quiet" disabled={automatic.isPending} title={t('search.automatic.hint')} onClick={() => automatic.mutate(media.id)}>
          {t('search.automatic')}
        </button>
      </div>
      <p role="status" className="notice">
        {automatic.isSuccess ? t('search.automatic.queued') : ''}
      </p>
      <p role="alert" className="error">
        {search.isError ? problemText(search.error) : ''}
        {automatic.isError ? problemText(automatic.error) : ''}
      </p>
      {/* A new search forgets how the previous one was ordered, filtered and grabbed from. */}
      {search.isSuccess && <ReleaseResults key={search.submittedAt} mediaId={media.id} result={search.data} />}
      <MediaGrabs mediaId={media.id} />
    </section>
  )
}

const grabsKey = (mediaId: number) => ['grabs', mediaId] as const

/** The columns of the releases a search found; those with `sort` can order them. */
const COLUMNS = [
  { key: 'verdict', sort: 'best' },
  { key: 'release', sort: 'name' },
  { key: 'quality', sort: 'quality' },
  { key: 'score', sort: 'score' },
  { key: 'size', sort: 'size' },
  { key: 'peers', sort: 'peers' },
  { key: 'age', sort: 'age' },
  { key: 'indexer', sort: 'indexer' },
] as const satisfies readonly { key: string; sort: ReleaseSort }[]

/**
 * What a search found: what each indexer answered, then every release with its
 * decision, to order by any column, to filter, and to grab.
 */
export function ReleaseResults({ mediaId, result }: { mediaId: number; result: ReleaseSearch }) {
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const queryClient = useQueryClient()
  const id = useId()
  const [order, setOrder] = useState(BEST_FIRST)
  const [text, setText] = useState('')
  const [acceptedOnly, setAcceptedOnly] = useState(false)
  const [grabbed, setGrabbed] = useState<Readonly<Record<string, Grab>>>({})
  const grab = useMutation({
    mutationFn: grabRelease,
    onSuccess: (made, releaseId) => {
      setGrabbed(current => ({ ...current, [releaseId]: made }))

      return queryClient.invalidateQueries({ queryKey: grabsKey(mediaId) })
    },
  })
  // The age of a release is counted from when its search was shown.
  const [now] = useState(() => new Date())
  const shown = useMemo(() => {
    const best = qualities.data?.map(quality => quality.id) ?? []

    return sortReleases(filterReleases(result.releases, text, acceptedOnly), order, best)
  }, [result.releases, text, acceptedOnly, order, qualities.data])

  const nameOf = (qualityId: string | undefined) => qualities.data?.find(quality => quality.id === qualityId)?.name ?? qualityId ?? ''
  const reasonText = (rejection: Rejection) =>
    fill(t(`reject.${rejection.reason}`), rejectionValues(rejection, nameOf, formatDateTime, reason => t(`pause.${reason}` as MessageKey)))
  const episodeText = (verdict: EpisodeVerdict) =>
    fill(t(`decision.episode.${verdict.change}`), {
      episode: String(verdict.episode),
      quality: nameOf(verdict.heldQuality),
      reason: verdict.reason === undefined ? '' : t(`reject.${verdict.reason}`),
    })
  const accepted = result.releases.filter(found => found.decision.accepted).length
  const places = useMemo(() => new Map(result.releases.map((found, place) => [found, place])), [result.releases])

  return (
    <>
      <p role="alert" className="error">
        {grab.isError ? problemText(grab.error) : ''}
      </p>
      <div role="status">
        {result.indexers.length === 0 ? (
          <p className="empty">{t('search.indexers.none')}</p>
        ) : (
          <p className="meta">
            {fill(t('search.asked'), { text: result.query.text })} {result.indexers.map(answerText).join(' · ')}
          </p>
        )}
        {result.indexers.length > 0 && result.releases.length === 0 && <p className="empty">{t('search.none')}</p>}
      </div>
      {result.releases.length > 0 && (
        <>
          <div className="search filter">
            <label htmlFor={`${id}-filter`}>{t('search.filter')}</label>
            <input
              id={`${id}-filter`}
              type="search"
              value={text}
              spellCheck={false}
              autoComplete="off"
              placeholder={t('search.filter.placeholder')}
              onChange={event => setText(event.target.value)}
            />
            <span className="checks">
              <label>
                <input type="checkbox" checked={acceptedOnly} onChange={event => setAcceptedOnly(event.target.checked)} />
                {t('search.filter.accepted')}
              </label>
            </span>
            <span role="status" className="meta">
              {fill(t('search.shown'), { shown: String(shown.length), total: String(result.releases.length), accepted: String(accepted) })}
            </span>
          </div>
          <div className="table-wrap">
            <table className="releases">
              <thead>
                <tr>
                  {COLUMNS.map(column => (
                    <th
                      key={column.key}
                      scope="col"
                      aria-sort={order.by !== column.sort ? undefined : order.descending ? 'descending' : 'ascending'}
                    >
                      <button
                        type="button"
                        className="sort"
                        title={t('search.sort')}
                        onClick={() => setOrder(current => nextOrder(current, column.sort))}
                      >
                        {t(`search.column.${column.key}`)}
                        <span aria-hidden="true">{order.by !== column.sort ? '' : order.descending ? ' ▼' : ' ▲'}</span>
                      </button>
                    </th>
                  ))}
                  <th scope="col" className="narrow">
                    {t('search.column.grab')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {shown.map(found => (
                  // An indexer may offer the same release twice: its place in the answer is the key.
                  <ReleaseRow
                    key={places.get(found)}
                    found={found}
                    quality={nameOf(found.decision.quality)}
                    age={ageOf(found.publishedAt, now)}
                    reasonText={reasonText}
                    episodeText={episodeText}
                    grabbed={grabbed[found.id]}
                    grabbing={grab.isPending && grab.variables === found.id}
                    busy={grab.isPending}
                    onGrab={() => grab.mutate(found.id)}
                  />
                ))}
              </tbody>
            </table>
          </div>
          {shown.length === 0 && <p className="empty">{t('search.filter.none')}</p>}
        </>
      )}
    </>
  )
}

/** The statuses whose progress is worth showing. */
const ACTIVE_WITH_PROGRESS: ReadonlySet<Grab['status']> = new Set(['queued', 'downloading', 'paused', 'stalled'])

/** The releases already grabbed for a media, the latest first. */
function MediaGrabs({ mediaId }: { mediaId: number }) {
  const grabs = useQuery({ queryKey: grabsKey(mediaId), queryFn: () => listGrabs({ mediaId }), refetchInterval: 15000 })

  if (grabs.data === undefined || grabs.data.length === 0) return null

  return (
    <>
      <h3>{t('grabs.title')}</h3>
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th scope="col">{t('grabs.column.release')}</th>
              <th scope="col">{t('grabs.column.indexer')}</th>
              <th scope="col">{t('grabs.column.client')}</th>
              <th scope="col">{t('grabs.column.date')}</th>
              <th scope="col">{t('grabs.column.status')}</th>
            </tr>
          </thead>
          <tbody>
            {grabs.data.map(made => (
              <tr key={made.id}>
                <th scope="row" className="path">
                  {made.releaseName}
                </th>
                <td>{made.indexer}</td>
                <td>{made.downloadClient}</td>
                <td>{formatDateTime(made.grabbedAt)}</td>
                <td>
                  <GrabStatus grab={made} />
                  {ACTIVE_WITH_PROGRESS.has(made.status) && <span className="meta"> {percent(made.progress)}</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  )
}

function ReleaseRow({
  found,
  quality,
  age,
  reasonText,
  episodeText,
  grabbed,
  grabbing,
  busy,
  onGrab,
}: {
  found: FoundRelease
  quality: string
  /** How long ago the release was published, when its indexer says. */
  age: ReturnType<typeof ageOf>
  reasonText: (rejection: Rejection) => string
  episodeText: (verdict: EpisodeVerdict) => string
  /** The grab made of this release since the search, if any. */
  grabbed: Grab | undefined
  grabbing: boolean
  busy: boolean
  onGrab: () => void
}) {
  const { decision } = found

  return (
    <tr>
      <td>
        <span className="status" data-verdict={decision.accepted ? 'accepted' : 'rejected'}>
          {t(decision.accepted ? 'tester.accepted' : 'tester.rejected')}
        </span>
      </td>
      <th scope="row" className="path">
        {found.infoUrl === undefined ? (
          found.name
        ) : (
          <a href={found.infoUrl} target="_blank" rel="noreferrer noopener">
            {found.name}
          </a>
        )}
        {decision.rejections.length > 0 && (
          <ul className="reasons meta">
            {decision.rejections.map(rejection => (
              <li key={rejection.reason}>{reasonText(rejection)}</li>
            ))}
          </ul>
        )}
        {decision.episodes !== undefined && decision.episodes.length > 0 && (
          <>
            <span className="meta">{t('decision.episodes')}</span>
            <ul className="reasons meta">
              {decision.episodes.map(verdict => (
                <li key={verdict.episode}>
                  {episodeText(verdict)}
                </li>
              ))}
              {decision.missingEpisodes !== undefined && decision.missingEpisodes.length > 0 && (
                <li>{missingText(decision.missingEpisodes)}</li>
              )}
            </ul>
          </>
        )}
        {decision.formats.length > 0 && (
          <span className="meta">
            <br />
            {t('tester.formats')} {decision.formats.map(format => `${format.name} (${format.score})`).join(', ')}
            {fileScoreText(decision) !== undefined && ` · ${fileScoreText(decision)}`}
          </span>
        )}
        {rankingNotes(decision).length > 0 && (
          <span className="meta">
            <br />
            {t('decision.ranking')} {rankingNotes(decision).map(([key, values]) => fill(t(key), values)).join(', ')}
          </span>
        )}
      </th>
      <td>
        {quality}
        {decision.language !== undefined && (
          <>
            <br />
            <span className="meta">
              {t(`search.language.${decision.language}`)}
              {decision.multilingual === true && `, ${t('search.multilingual')}`}
            </span>
          </>
        )}
      </td>
      <td>{decision.formatScore}</td>
      <td>{formatSize(found.size)}</td>
      <td>{found.seeders === undefined ? '' : `${found.seeders} / ${found.leechers ?? 0}`}</td>
      <td title={found.publishedAt === undefined ? undefined : formatDateTime(found.publishedAt)}>
        {age === undefined ? '' : fill(t(`search.age.${age.unit}`), { count: String(age.count) })}
      </td>
      <td>{found.indexer}</td>
      <td className="narrow">
        {grabbed === undefined ? (
          <button
            type="button"
            className="quiet"
            disabled={busy}
            aria-label={`${t(decision.accepted ? 'search.grab' : 'search.grab.anyway')} : ${found.name}`}
            onClick={onGrab}
          >
            {grabbing ? t('search.grab.pending') : t(decision.accepted ? 'search.grab' : 'search.grab.anyway')}
          </button>
        ) : (
          <span className="meta">{fill(t('search.grab.sent'), { client: grabbed.downloadClient })}</span>
        )}
      </td>
    </tr>
  )
}
