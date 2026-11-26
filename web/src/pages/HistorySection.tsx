import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router'

import { type Event, deleteEvents, listEvents } from '../api/client'
import { failureText, replacementText } from '../choice'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { ChoiceDisclosure, SelectAllBox, SelectBar, SelectBox, useQualityNames, useSelection } from './ChoiceView'
import { problemText } from './problem'

const BAD: ReadonlySet<Event['kind']> = new Set(['download_failed', 'import_failed'])
const GOOD: ReadonlySet<Event['kind']> = new Set(['imported', 'upgraded'])

/** What happened: to one media, or to the whole library when no media is given. */
export function HistorySection({ mediaId }: { mediaId?: number }) {
  const queryKey = ['events', mediaId ?? 'all']
  const events = useQuery({
    queryKey,
    queryFn: () => listEvents(mediaId),
    refetchInterval: 30000,
  })
  const nameOf = useQualityNames()
  const queryClient = useQueryClient()
  const selection = useSelection(events.data?.map(event => event.id) ?? [])
  const remove = useMutation({
    mutationFn: deleteEvents,
    onSuccess: () => {
      selection.clear()

      return queryClient.invalidateQueries({ queryKey: ['events'] })
    },
  })

  return (
    <section aria-labelledby="history-section-title">
      <h2 id="history-section-title" className="visually-hidden">
        {t('history.title')}
      </h2>
      {(events.isError || remove.isError) && (
        <p role="alert" className="error">
          {problemText(events.error ?? remove.error)}
        </p>
      )}
      <p role="status" className="notice">
        {remove.isSuccess ? fill(t('history.removed'), { count: String(remove.data) }) : ''}
      </p>
      <SelectBar selection={selection}>
        <button
          type="button"
          className="quiet"
          title={t('history.action.remove.hint')}
          disabled={remove.isPending}
          onClick={() => remove.mutate(selection.ids)}
        >
          {t('history.action.remove')}
        </button>
      </SelectBar>
      {events.data?.length === 0 && <p className="empty">{t('history.none')}</p>}
      {events.data !== undefined && events.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col" className="pick">
                  <SelectAllBox selection={selection} />
                </th>
                <th scope="col">{t('history.column.date')}</th>
                <th scope="col">{t('history.column.event')}</th>
                <th scope="col">{t('history.column.detail')}</th>
              </tr>
            </thead>
            <tbody>
              {events.data.map(event => (
                <tr key={event.id} data-selected={selection.selected.has(event.id) || undefined}>
                  <td className="pick">
                    <SelectBox selection={selection} id={event.id} name={`${t(`event.${event.kind}`)} ${event.releaseName ?? event.mediaTitle}`} />
                  </td>
                  <td className="nowrap">{formatDateTime(event.at)}</td>
                  <td>
                    <span className="status" data-verdict={BAD.has(event.kind) ? 'rejected' : GOOD.has(event.kind) ? 'accepted' : undefined}>
                      {t(`event.${event.kind}`)}
                    </span>
                  </td>
                  <th scope="row" className="path">
                    {mediaId === undefined && (
                      <>
                        <Link to={`/media/${event.mediaId}`}>{event.mediaTitle}</Link>
                        <br />
                      </>
                    )}
                    {event.releaseName ?? ''}
                    {event.message !== undefined && (
                      <>
                        {event.releaseName !== undefined && <br />}
                        <span className="meta">{event.message}</span>
                      </>
                    )}
                    {(event.indexer !== undefined || event.downloadClient !== undefined) && (
                      <>
                        <br />
                        <span className="meta">{[event.indexer, event.downloadClient].filter(Boolean).join(' → ')}</span>
                      </>
                    )}
                    {event.choice !== undefined && <ChoiceDisclosure choice={event.choice} nameOf={nameOf} />}
                    {event.replacement !== undefined && <span className="because">{replacementText(event.replacement, nameOf)}</span>}
                    {event.failure !== undefined && <span className="because">{failureText(event.failure)}</span>}
                  </th>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
