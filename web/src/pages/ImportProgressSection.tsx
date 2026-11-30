import { useQuery } from '@tanstack/react-query'

import { type Grab, listGrabs } from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { progressOf, refreshOf, stageOf } from '../grabStage'
import { formatSize, percent } from '../search'
import { ImportLines, StageBar } from './GrabStage'
import { problemText } from './problem'

/** How often the imports are read again while a download is about to be imported. */
const WAITING_REFRESH = 3000
const IDLE_REFRESH = 30000

/** A download being imported, or whose import failed, has something to show. */
function worthShowing(grab: Grab): boolean {
  return stageOf(grab) === 'importing' || (grab.importProgress !== undefined && (grab.status === 'completed' || grab.status === 'import_failed'))
}

/** How far the import of the downloads of a media has come: what is copied and what is left. */
export function ImportProgressSection({ mediaId }: { mediaId: number }) {
  const grabs = useQuery({
    queryKey: ['grabs', 'media', mediaId],
    queryFn: () => listGrabs({ mediaId }),
    refetchInterval: query =>
      refreshOf(query.state.data, query.state.data?.some(grab => grab.status === 'completed') ? WAITING_REFRESH : IDLE_REFRESH),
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
          const stage = stageOf(grab)
          const running = stage === 'importing'
          const failed = grab.status === 'import_failed' && !running
          const { share } = progressOf(grab)

          return (
            <li key={grab.id}>
              <span className="path">{grab.releaseName}</span>
              <br />
              {running ? (
                <>
                  <StageBar grab={grab} stage={stage} />
                  <span className="meta">{progress === undefined ? t('stage.import.preparing') : <ImportLines grab={grab} />}</span>
                </>
              ) : (
                progress !== undefined && (
                  <>
                    <progress max={1} value={share} aria-label={`${grab.releaseName} : ${percent(share)}`} /> {percent(share)}{' '}
                    <span className="meta">
                      {fill(t('importprogress.files'), { done: String(progress.filesDone), total: String(progress.files) })}
                      {' · '}
                      {fill(t('importprogress.bytes'), { done: formatSize(progress.bytesDone), total: formatSize(progress.bytes) })}
                      {' · '}
                      {fill(t('importprogress.left'), { left: formatSize(progress.bytes - progress.bytesDone) })}
                    </span>
                  </>
                )
              )}
              {progress?.current !== undefined && (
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
