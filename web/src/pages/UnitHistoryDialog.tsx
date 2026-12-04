import { useQuery } from '@tanstack/react-query'
import { useEffect, useId, useRef } from 'react'

import { type Event, listUnitEvents } from '../api/client'
import { failureText, replacementText } from '../choice'
import { formatDateTime, t } from '../i18n'
import { ChoiceDisclosure, useQualityNames } from './ChoiceView'
import { problemText } from './problem'

const BAD: ReadonlySet<Event['kind']> = new Set(['download_failed', 'download_stuck', 'import_failed'])
const GOOD: ReadonlySet<Event['kind']> = new Set(['imported', 'upgraded'])

/** The film, season or episode whose history is asked for, named for the title bar. */
export interface HistoryTarget {
  mediaId: number
  unitId: number
  /** Whether the unit is an episode: its history holds that of its season. */
  episode: boolean
  label: string
}

/**
 * What happened to one film, season or episode, in a window over the page:
 * grabs with why they were taken (ADR 0039), imports, upgrades and
 * failures, the latest first (ADR 0046).
 */
export function UnitHistoryDialog({ target, onAll, onClose }: { target: HistoryTarget; onAll: () => void; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const events = useQuery({
    queryKey: ['events', target.mediaId, 'unit', target.unitId],
    queryFn: () => listUnitEvents({ mediaId: target.mediaId, unitId: target.unitId }),
    refetchInterval: 30000,
  })
  const nameOf = useQualityNames()

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  return (
    <dialog ref={dialog} className="search-dialog unit-history" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>
          {t('history.title')} <span className="meta">· {target.label}</span>
        </h2>
        <div className="actions">
          <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
            {t('why.close')}
          </button>
        </div>
      </header>
      <div className="dialog-body">
        <p role="status" className="notice">
          {events.isPending ? t('files.history.loading') : ''}
        </p>
        {events.isError && (
          <p role="alert" className="error">
            {problemText(events.error)}
          </p>
        )}
        {events.data?.length === 0 && <p className="empty">{t('history.none')}</p>}
        {events.data !== undefined && events.data.length > 0 && (
          <>
            <p className="meta">{t(target.episode ? 'files.history.scope.episode' : 'files.history.scope')}</p>
            <ol className="unit-events">
              {events.data.map(event => (
                <li key={event.id}>
                  <time dateTime={event.at}>{formatDateTime(event.at)}</time>
                  <div className="unit-event">
                    <p className="unit-event-head">
                      <span className="status" data-verdict={BAD.has(event.kind) ? 'rejected' : GOOD.has(event.kind) ? 'accepted' : undefined}>
                        {t(`event.${event.kind}`)}
                      </span>
                      {event.quality !== undefined && <span className="file-quality">{nameOf(event.quality)}</span>}
                      {(event.indexer !== undefined || event.downloadClient !== undefined) && (
                        <span className="meta">{[event.indexer, event.downloadClient].filter(Boolean).join(' → ')}</span>
                      )}
                    </p>
                    {event.releaseName !== undefined && <p className="path">{event.releaseName}</p>}
                    {event.message !== undefined && <p className="meta path">{event.message}</p>}
                    {event.choice !== undefined && <ChoiceDisclosure choice={event.choice} nameOf={nameOf} />}
                    {event.kind === 'grabbed' && event.choice === undefined && <span className="because">{t('files.history.unkept')}</span>}
                    {event.replacement !== undefined && <span className="because">{replacementText(event.replacement, nameOf)}</span>}
                    {event.failure !== undefined && <span className="because">{failureText(event.failure)}</span>}
                  </div>
                </li>
              ))}
            </ol>
          </>
        )}
        <p className="unit-history-foot">
          <button
            type="button"
            className="quiet"
            onClick={() => {
              dialog.current?.close()
              onAll()
            }}
          >
            {t('files.history.all')}
          </button>
        </p>
      </div>
    </dialog>
  )
}
