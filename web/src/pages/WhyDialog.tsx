import { useMutation, useQuery } from '@tanstack/react-query'
import { useEffect, useId, useRef } from 'react'

import { getUnitDecision, listQualities, searchMedia } from '../api/client'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { describe, rejectionText } from '../visibility'
import { problemText } from './problem'

/** What the window asks about: a film, season or episode of a media, named for the title bar. */
export interface WhyTarget {
  mediaId: number
  unitId: number
  /** What the unit is called. */
  label: string
}

/**
 * "Why is it so?" for a film, a season or an episode, in a window over the
 * page: whether it is looked for at all, what the engine concluded the last
 * time, which release came closest and every reason it was refused, and when
 * the next attempt is.
 */
export function WhyDialog({ target, onInteractive, onClose }: { target: WhyTarget; onInteractive?: () => void; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const why = useQuery({
    queryKey: ['unit-decision', target.mediaId, target.unitId],
    queryFn: () => getUnitDecision(target),
    retry: false,
    refetchOnWindowFocus: false,
  })
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const search = useMutation({ mutationFn: searchMedia, onSuccess: () => why.refetch() })

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  const nameOf = (qualityId: string | undefined) => qualities.data?.find(quality => quality.id === qualityId)?.name ?? qualityId ?? ''
  const data = why.data
  const decision = data?.decision
  const candidate = decision?.candidate

  return (
    <dialog ref={dialog} className="search-dialog why-dialog" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>
          {t('why.title')} {target.label}
        </h2>
        <div className="actions">
          {onInteractive !== undefined && (
            <button
              type="button"
              className="quiet"
              onClick={() => {
                dialog.current?.close()
                onInteractive()
              }}
            >
              {t('why.interactive')}
            </button>
          )}
          <button type="button" disabled={search.isPending} onClick={() => search.mutate(target.mediaId)}>
            {search.isPending ? t('why.search.pending') : t('why.search')}
          </button>
          <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
            {t('why.close')}
          </button>
        </div>
      </header>
      <div className="dialog-body">
        <p role="status" className="notice">
          {why.isPending ? t('why.loading') : search.isSuccess ? t('why.search.queued') : ''}
        </p>
        <p role="alert" className="error">
          {why.isError ? problemText(why.error) : search.isError ? problemText(search.error) : ''}
        </p>
        {data !== undefined && (
          <dl className="why">
            <dt>{t('why.state')}</dt>
            <dd>
              <span className="status" data-status={data.status}>
                {describe('status', data.status)}
              </span>
              {!data.monitored && <span className="meta"> {t('why.monitored.no')}</span>}
            </dd>
            {decision === undefined ? (
              <dd className="meta">{t('why.never')}</dd>
            ) : (
              <>
                <dt>{t('why.last')}</dt>
                <dd>
                  <p>{describe('why.outcome', decision.outcome)}</p>
                  <p className="meta">
                    {fill(t('why.searched'), { date: formatDateTime(decision.searchedAt), count: String(decision.releases) })}
                    {data.decisionFromSeason && ` ${t('why.fromSeason')}`}
                  </p>
                </dd>
              </>
            )}
            {candidate !== undefined && (
              <>
                <dt>{t('why.candidate')}</dt>
                <dd>
                  <p className="path">{candidate.releaseName}</p>
                  <p className="meta">
                    <span className="status" data-verdict={candidate.decision.accepted ? 'accepted' : 'rejected'}>
                      {t(candidate.decision.accepted ? 'tester.accepted' : 'tester.rejected')}
                    </span>{' '}
                    {nameOf(candidate.decision.quality)}
                    {candidate.indexer !== undefined && ` · ${fill(t('why.candidate.from'), { indexer: candidate.indexer })}`}
                  </p>
                  {candidate.decision.rejections.length > 0 && (
                    <>
                      <p>{t('why.reasons')}</p>
                      <ul className="reasons">
                        {candidate.decision.rejections.map((rejection, place) => (
                          <li key={`${rejection.reason}-${place}`}>{rejectionText(rejection, nameOf)}</li>
                        ))}
                      </ul>
                    </>
                  )}
                </dd>
              </>
            )}
            <dt>{t('why.next.label')}</dt>
            <dd>
              {data.nextAttempt === undefined ? t('why.next.none') : fill(t('why.next'), { date: formatDateTime(data.nextAttempt) })}
            </dd>
          </dl>
        )}
      </div>
    </dialog>
  )
}
