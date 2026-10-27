import { useQuery } from '@tanstack/react-query'

import { type Grab, listGrabs } from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { formatSize, percent } from '../search'
import { problemText } from './problem'

/** How often the imports are read again while one runs. */
const RUNNING_REFRESH = 3000
const IDLE_REFRESH = 30000

/** A download being imported, or whose import failed, has something to show. */
function worthShowing(grab: Grab): boolean {
  return grab.importProgress !== undefined && (grab.status === 'completed' || grab.status === 'import_failed')
}

/** How far the import of the downloads of a media has come: what is copied and what is left. */
export function ImportProgressSection({ mediaId }: { mediaId: number }) {
  const grabs = useQuery({
    queryKey: ['grabs', 'media', mediaId],
    queryFn: () => listGrabs({ mediaId }),
    refetchInterval: query => (query.state.data?.some(grab => grab.status === 'completed') ? RUNNING_REFRESH : IDLE_REFRESH),
  })
  const shown = grabs.data?.filter(worthShowing) ?? []
  if (grabs.isError) {
    return (
      <p role="alert" className="error">
        {problemText(grabs.error)}
      </p>
    )
  }
  if (shown.length === 0) return null

  return (
    <section aria-labelledby="import-progress-title">
      <h2 id="import-progress-title">{t('importprogress.title')}</h2>
      <ul className="import-list">
        {shown.map(grab => {
          const progress = grab.importProgress
          if (progress === undefined) return null
          const share = progress.bytes > 0 ? progress.bytesDone / progress.bytes : 0
          const failed = grab.status === 'import_failed'

          return (
            <li key={grab.id}>
              <span className="path">{grab.releaseName}</span>
              <br />
              <progress max={1} value={share} aria-label={`${grab.releaseName} : ${percent(share)}`} /> {percent(share)}{' '}
              <span className="meta">
                {fill(t('importprogress.files'), { done: String(progress.filesDone), total: String(progress.files) })}
                {' · '}
                {fill(t('importprogress.bytes'), { done: formatSize(progress.bytesDone), total: formatSize(progress.bytes) })}
                {' · '}
                {fill(t('importprogress.left'), { left: formatSize(progress.bytes - progress.bytesDone) })}
              </span>
              {progress.current !== undefined && (
                <>
                  <br />
                  <span className="meta">{fill(t('importprogress.current'), { file: progress.current })}</span>
                </>
              )}
              {failed && grab.message !== undefined && (
                <>
                  <br />
                  <span className="status" data-verdict="rejected">
                    {t('grab.status.import_failed')}
                  </span>{' '}
                  <span className="meta">{grab.message}</span>
                </>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
