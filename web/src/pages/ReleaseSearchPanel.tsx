import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'

import {
  type FoundRelease,
  type Grab,
  type IndexerAnswer,
  type Media,
  type Rejection,
  grabRelease,
  listGrabs,
  listQualities,
  searchMedia,
  searchReleases,
} from '../api/client'
import { fill } from '../decision'
import { formatDateTime, plural, t } from '../i18n'
import { seasonsOf } from '../library'
import { formatSize, percent, searchChoices } from '../search'
import { GrabStatus } from './ActivityPage'
import { problemText } from './problem'

/** What one indexer answered, in a few words. */
function answerText(answer: IndexerAnswer): string {
  if (answer.failure === undefined) return `${answer.name} : ${answer.releases} ${plural(answer.releases, 'search.releases')}`
  const until = answer.retryAt === undefined ? '' : ` (${fill(t('search.retry'), { at: formatDateTime(answer.retryAt) })})`

  return `${answer.name} : ${t(`indexer.failure.${answer.failure}`)}${until}`
}

/** Asks the indexers for a media, or a part of it, and shows every release with its decision. */
export function ReleaseSearchPanel({ media }: { media: Media }) {
  const [unitId, setUnitId] = useState<number>()
  const choiceId = useId()
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const queryClient = useQueryClient()
  // A new search forgets what was grabbed from the previous one.
  const [grabbed, setGrabbed] = useState<Readonly<Record<string, Grab>>>({})
  const search = useMutation({ mutationFn: searchReleases, onMutate: () => setGrabbed({}) })
  const automatic = useMutation({ mutationFn: searchMedia })
  const grab = useMutation({
    mutationFn: grabRelease,
    onSuccess: (made, releaseId) => {
      setGrabbed(current => ({ ...current, [releaseId]: made }))

      return queryClient.invalidateQueries({ queryKey: grabsKey(media.id) })
    },
  })
  const choices = media.kind === 'series' ? searchChoices(seasonsOf(media.units)) : []

  const nameOf = (id: string | undefined) => qualities.data?.find(quality => quality.id === id)?.name ?? id ?? ''
  const reasonText = (rejection: Rejection) =>
    fill(t(`reject.${rejection.reason}`), {
      quality: nameOf(rejection.quality),
      cutoff: nameOf(rejection.cutoff),
      score: String(rejection.score ?? ''),
      minimum: String(rejection.minimum ?? ''),
    })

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
        {grab.isError ? problemText(grab.error) : ''}
        {automatic.isError ? problemText(automatic.error) : ''}
      </p>
      <div role="status">
        {search.isSuccess && (
          <>
            {search.data.indexers.length === 0 ? (
              <p className="empty">{t('search.indexers.none')}</p>
            ) : (
              <p className="meta">
                {fill(t('search.asked'), { text: search.data.query.text })} {search.data.indexers.map(answerText).join(' · ')}
              </p>
            )}
            {search.data.indexers.length > 0 && search.data.releases.length === 0 && (
              <p className="empty">{t('search.none')}</p>
            )}
          </>
        )}
      </div>
      {search.isSuccess && search.data.releases.length > 0 && (
        <div className="table-wrap">
          <table className="releases">
            <thead>
              <tr>
                <th scope="col">{t('search.column.verdict')}</th>
                <th scope="col">{t('search.column.release')}</th>
                <th scope="col">{t('search.column.quality')}</th>
                <th scope="col">{t('search.column.size')}</th>
                <th scope="col">{t('search.column.peers')}</th>
                <th scope="col">{t('search.column.indexer')}</th>
                <th scope="col" className="narrow">
                  {t('search.column.grab')}
                </th>
              </tr>
            </thead>
            <tbody>
              {search.data.releases.map((found, index) => (
                // An indexer may offer the same release twice: the place is the key.
                <ReleaseRow
                  key={index}
                  found={found}
                  quality={nameOf(found.decision.quality)}
                  reasonText={reasonText}
                  grabbed={grabbed[found.id]}
                  grabbing={grab.isPending && grab.variables === found.id}
                  busy={grab.isPending}
                  onGrab={() => grab.mutate(found.id)}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
      <MediaGrabs mediaId={media.id} />
    </section>
  )
}

const grabsKey = (mediaId: number) => ['grabs', mediaId] as const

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
  reasonText,
  grabbed,
  grabbing,
  busy,
  onGrab,
}: {
  found: FoundRelease
  quality: string
  reasonText: (rejection: Rejection) => string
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
        {decision.formats.length > 0 && (
          <span className="meta">
            <br />
            {t('tester.formats')} {decision.formats.map(format => `${format.name} (${format.score})`).join(', ')}
          </span>
        )}
      </th>
      <td>
        {quality}
        {decision.language !== undefined && (
          <>
            <br />
            <span className="meta">{t(`search.language.${decision.language}`)}</span>
          </>
        )}
      </td>
      <td>{formatSize(found.size)}</td>
      <td>{found.seeders === undefined ? '' : `${found.seeders} / ${found.leechers ?? 0}`}</td>
      <td>
        {found.indexer}
        {found.publishedAt !== undefined && (
          <>
            <br />
            <span className="meta">{formatDateTime(found.publishedAt)}</span>
          </>
        )}
      </td>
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
