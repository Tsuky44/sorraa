import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'

import { type HealthIssue, type LibraryRescan, getSystemHealth, readLibraryNames, rescanLibrary, runHealthCheck } from '../api/client'
import { fill } from '../decision'
import { formatDateTime, plural, t } from '../i18n'
import { HEALTH_REFRESH, SYSTEM_HEALTH, describe, issueTitle } from '../visibility'
import { problemText } from './problem'

/**
 * What is wrong with the installation, and buttons to look again now, to rescan the library, to import everything on disk or to
 * read the names of the files held again.
 */
export function HealthSection() {
  const queryClient = useQueryClient()
  const health = useQuery({ queryKey: SYSTEM_HEALTH, queryFn: getSystemHealth, refetchInterval: HEALTH_REFRESH })
  const check = useMutation({ mutationFn: runHealthCheck, onSuccess: checked => queryClient.setQueryData(SYSTEM_HEALTH, checked) })
  const names = useMutation({ mutationFn: readLibraryNames, onSuccess: () => void queryClient.invalidateQueries() })

  const [preview, setPreview] = useState<LibraryRescan | undefined>()
  const [done, setDone] = useState<LibraryRescan | undefined>()
  // A full import is applied as it was previewed.
  const [full, setFull] = useState(false)
  const rescan = useMutation({
    mutationFn: rescanLibrary,
    onSuccess: (result, { apply }) => {
      if (apply) {
        setPreview(undefined)
        setDone(result)
        void queryClient.invalidateQueries()
      } else {
        setDone(undefined)
        setPreview(result)
      }
    },
  })
  const look = (addTitles: boolean) => {
    setFull(addTitles)
    rescan.mutate({ apply: false, addTitles })
  }
  const pending = (addTitles: boolean) => rescan.isPending && full === addTitles

  return (
    <section aria-labelledby="health-title">
      <h2 id="health-title">{t('health.title')}</h2>
      <p role="alert" className="error">
        {health.isError
          ? problemText(health.error)
          : check.isError
            ? problemText(check.error)
            : rescan.isError
              ? problemText(rescan.error)
              : names.isError
                ? problemText(names.error)
                : ''}
      </p>
      {health.data !== undefined && (
        <>
          <p>
            <span className="status" data-health={health.data.status}>
              {describe('health.status', health.data.status)}
            </span>{' '}
            <span className="meta">
              {health.data.checkedAt === undefined ? t('health.never') : fill(t('health.checked'), { date: formatDateTime(health.data.checkedAt) })}
            </span>
          </p>
          {health.data.issues.length === 0 ? (
            <p className="empty">{t('health.none')}</p>
          ) : (
            <ul className="issues">
              {health.data.issues.map(issue => (
                <Issue key={`${issue.code}-${issue.subjectKind ?? ''}-${issue.subjectId ?? 0}`} issue={issue} />
              ))}
            </ul>
          )}
        </>
      )}
      <p>
        <button type="button" className="quiet" disabled={check.isPending} onClick={() => check.mutate()}>
          {check.isPending ? t('health.check.pending') : t('health.check')}
        </button>{' '}
        <button type="button" className="quiet" disabled={rescan.isPending} onClick={() => look(false)}>
          {pending(false) ? t('health.rescan.pending') : t('health.rescan')}
        </button>{' '}
        <button type="button" className="quiet" disabled={rescan.isPending} onClick={() => look(true)} title={t('health.import.hint')}>
          {pending(true) ? t('health.import.pending') : t('health.import')}
        </button>{' '}
        <button type="button" className="quiet" disabled={names.isPending} onClick={() => names.mutate()} title={t('health.names.hint')}>
          {names.isPending ? t('health.names.pending') : t('health.names')}
        </button>
      </p>
      {names.data !== undefined && (
        <p role="status" className="notice">
          {fill(t('health.names.done'), {
            read: String(names.data.read),
            noun: plural(names.data.read, 'rename.file'),
            changed: String(names.data.changed),
            probed: String(names.data.probed),
          })}
        </p>
      )}
      {preview !== undefined && (
        <RescanReport
          report={preview}
          pending={rescan.isPending}
          onApply={() => rescan.mutate({ apply: true, addTitles: full })}
          onCancel={() => setPreview(undefined)}
        />
      )}
      {done !== undefined && <RescanReport report={done} />}
    </section>
  )
}

/** What a rescan would do, with the buttons to apply it, or what it did. */
function RescanReport({ report, pending, onApply, onCancel }: { report: LibraryRescan; pending?: boolean; onApply?: () => void; onCancel?: () => void }) {
  const nothing =
    report.filesGone === 0 && report.filesLinked === 0 && report.mediaRemoved.length === 0 && report.titlesAdded.length === 0
  const counts = { files: String(report.filesGone), linked: String(report.filesLinked), media: String(report.mediaRemoved.length) }
  const guessed = report.titlesAdded.filter(title => !title.exact).length

  return (
    <div className="issues" role={report.applied ? 'status' : undefined}>
      <p>
        {report.applied
          ? fill(t('health.rescan.done'), counts)
          : nothing
            ? t('health.rescan.nothing')
            : fill(t('health.rescan.summary'), counts)}
      </p>
      <p>
        <strong>{fill(t(report.applied ? 'health.rescan.titles.done' : 'health.rescan.titles'), { movies: String(report.titles.movies), series: String(report.titles.series) })}</strong>
      </p>
      {report.titlesAdded.length > 0 && (
        <details>
          <summary>{fill(t('health.import.added'), { count: String(report.titlesAdded.length), guessed: String(guessed) })}</summary>
          <ul>
            {report.titlesAdded.map(title => (
              <li key={`${title.kind}-${title.tmdbId}`}>
                {title.title}
                {title.year !== undefined ? ` (${title.year})` : ''} <span className="meta">{title.folders.join(', ')}</span>
                {title.files !== undefined && <span className="meta"> · {fill(t('health.import.files'), { count: String(title.files) })}</span>}
                {!title.exact && <span className="status" data-severity="warning"> {t('health.import.guess')}</span>}
              </li>
            ))}
          </ul>
        </details>
      )}
      {report.mediaLinked.length > 0 && (
        <details>
          <summary>{fill(t('health.rescan.linked.title'), { count: String(report.mediaLinked.length) })}</summary>
          <ul>
            {report.mediaLinked.map(media => (
              <li key={media.id}>
                {media.order === undefined
                  ? fill(t('health.rescan.linked'), { title: media.title, count: String(media.files) })
                  : fill(t('health.rescan.order'), { title: media.title, count: String(media.files), order: media.order })}
                {media.order !== undefined && report.applied && (
                  <>
                    {' '}
                    <Link to={`/maintenance?tab=rename&mediaId=${media.id}`}>{t('media.order.rename')}</Link>
                  </>
                )}
              </li>
            ))}
          </ul>
        </details>
      )}
      {report.mediaRemoved.length > 0 && (
        <details>
          <summary>{fill(t('health.rescan.removed.title'), { count: String(report.mediaRemoved.length) })}</summary>
          <ul>
            {report.mediaRemoved.map(media => (
              <li key={media.id}>
                {media.title}
                {media.year !== undefined && media.year !== 0 ? ` (${media.year})` : ''}
              </li>
            ))}
          </ul>
        </details>
      )}
      {report.mediaUnmatched.length > 0 && (
        <details>
          <summary>{fill(t('health.rescan.unmatched.title'), { count: String(report.mediaUnmatched.length) })}</summary>
          <ul>
            {report.mediaUnmatched.map(folder => (
              <li key={`${folder.mediaId}-${folder.folder}`}>
                <strong>{folder.title}</strong> <span className="meta">{folder.folder}</span>
                <p className="meta">
                  {folder.error !== undefined
                    ? fill(t('health.rescan.unmatched.error'), { error: folder.error })
                    : fill(t('health.rescan.unmatched.videos'), { count: String(folder.videos), examples: folder.examples.join(' · ') })}
                </p>
              </li>
            ))}
          </ul>
        </details>
      )}
      {report.foldersUnresolved.length > 0 && (
        <details>
          <summary>{fill(t('health.import.unresolved.title'), { count: String(report.foldersUnresolved.length) })}</summary>
          <ul>
            {report.foldersUnresolved.map(folder => (
              <li key={`${folder.rootFolderId}-${folder.folder}`}>
                <Link to={`/root-folders/${folder.rootFolderId}/import`}>{folder.folder}</Link>{' '}
                <span className="meta">
                  {describe('health.import.reason', folder.reason)}
                  {folder.likely !== undefined ? ` ${fill(t('health.import.likely'), { title: folder.likely })}` : ''}
                  {folder.error !== undefined ? ` ${folder.error}` : ''}
                </span>
              </li>
            ))}
          </ul>
        </details>
      )}
      {report.skippedRoots.length > 0 && <p className="meta">{fill(t('health.rescan.skipped'), { roots: report.skippedRoots.join(', ') })}</p>}
      {onApply !== undefined && onCancel !== undefined && (
        <p>
          {!nothing && (
            <button type="button" disabled={pending} onClick={onApply}>
              {pending ? t('health.rescan.applying') : t('health.rescan.apply')}
            </button>
          )}{' '}
          <button type="button" className="quiet" onClick={onCancel}>
            {t('health.rescan.cancel')}
          </button>
        </p>
      )}
    </div>
  )
}

function Issue({ issue }: { issue: HealthIssue }) {
  return (
    <li data-severity={issue.severity}>
      <span className="status" data-severity={issue.severity}>
        {describe('health.severity', issue.severity)}
      </span>{' '}
      <strong>{issueTitle(issue)}</strong>
      {issue.code === 'files_orphaned' && (
        <>
          {' '}
          <Link to="/maintenance?tab=tidy">{t('health.tidy.link')}</Link>
        </>
      )}
      {issue.detail !== undefined && issue.detail !== '' && <p className="meta">{issue.detail}</p>}
      <p className="meta">{fill(t('health.since'), { date: formatDateTime(issue.since) })}</p>
    </li>
  )
}
