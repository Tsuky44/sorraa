import { useQuery } from '@tanstack/react-query'
import { useEffect, useId, useRef } from 'react'

import { type Media, type Unit, searchReleases } from '../api/client'
import { t } from '../i18n'
import { unitCode } from '../search'
import { problemText } from './problem'
import { ReleaseResults } from './ReleaseSearchPanel'

/**
 * The interactive search of a film, a season or an episode, in a window over
 * the page: it asks the indexers as it opens and shows every release with its
 * decision, to pick one by hand.
 */
export function InteractiveSearch({ media, unit, onClose }: { media: Media; unit: Unit | undefined; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  // Each opening asks the indexers anew: nothing is kept once the window closes.
  const search = useQuery({
    queryKey: ['release-search', media.id, unit?.id],
    queryFn: () => searchReleases({ mediaId: media.id, unitId: unit?.id }),
    retry: false,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  const what = unit === undefined || unit.kind === 'movie' ? '' : ` · ${unitCode(unit)}${unit.kind === 'episode' ? ` · ${unit.title}` : ''}`

  return (
    <dialog ref={dialog} className="search-dialog" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>
          {t('search.interactive')} : {media.title}
          {what}
        </h2>
        <div className="actions">
          <button type="button" className="quiet" disabled={search.isFetching} onClick={() => void search.refetch()}>
            {search.isFetching ? t('search.pending') : t('search.again')}
          </button>
          <button type="button" onClick={() => dialog.current?.close()}>
            {t('search.close')}
          </button>
        </div>
      </header>
      <div className="dialog-body">
        <p role="status" className="notice">
          {search.isFetching ? t('search.pending') : ''}
        </p>
        <p role="alert" className="error">
          {search.isError && !search.isFetching ? problemText(search.error) : ''}
        </p>
        {/* A new answer forgets how the previous one was ordered, filtered and grabbed from. */}
        {search.data !== undefined && <ReleaseResults key={search.dataUpdatedAt} mediaId={media.id} result={search.data} />}
      </div>
    </dialog>
  )
}
