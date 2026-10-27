import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { type HealthIssue, type LibraryRescan, getSystemHealth, rescanLibrary, runHealthCheck } from '../api/client'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { HEALTH_REFRESH, SYSTEM_HEALTH, describe, issueTitle } from '../visibility'
import { problemText } from './problem'

/** What is wrong with the installation, and a button to look again now. */
export function HealthSection() {
  const queryClient = useQueryClient()
  const health = useQuery({ queryKey: SYSTEM_HEALTH, queryFn: getSystemHealth, refetchInterval: HEALTH_REFRESH })
  const check = useMutation({ mutationFn: runHealthCheck, onSuccess: checked => queryClient.setQueryData(SYSTEM_HEALTH, checked) })

  const [preview, setPreview] = useState<LibraryRescan | undefined>()
  const [done, setDone] = useState<LibraryRescan | undefined>()
  const rescan = useMutation({
    mutationFn: rescanLibrary,
    onSuccess: (result, apply) => {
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

  return (
    <section aria-labelledby="health-title">
      <h2 id="health-title">{t('health.title')}</h2>
      <p role="alert" className="error">
        {health.isError ? problemText(health.error) : check.isError ? problemText(check.error) : rescan.isError ? problemText(rescan.error) : ''}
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
        <button type="button" className="quiet" disabled={rescan.isPending} onClick={() => rescan.mutate(false)}>
          {rescan.isPending ? t('health.rescan.pending') : t('health.rescan')}
        </button>
      </p>
      {preview !== undefined && <RescanPreview preview={preview} pending={rescan.isPending} onApply={() => rescan.mutate(true)} onCancel={() => setPreview(undefined)} />}
      {done !== undefined && (
        <p role="status">{fill(t('health.rescan.done'), { files: String(done.filesGone), linked: String(done.filesLinked), media: String(done.mediaRemoved.length) })}</p>
      )}
    </section>
  )
}

function RescanPreview({ preview, pending, onApply, onCancel }: { preview: LibraryRescan; pending: boolean; onApply: () => void; onCancel: () => void }) {
  const nothing = preview.filesGone === 0 && preview.filesLinked === 0 && preview.mediaRemoved.length === 0

  return (
    <div className="issues">
      <p>
        {nothing
          ? t('health.rescan.nothing')
          : fill(t('health.rescan.summary'), { files: String(preview.filesGone), linked: String(preview.filesLinked), media: String(preview.mediaRemoved.length) })}
      </p>
      {preview.mediaLinked.length > 0 && (
        <ul>
          {preview.mediaLinked.map(media => (
            <li key={media.id}>
              {media.order === undefined
                ? fill(t('health.rescan.linked'), { title: media.title, count: String(media.files) })
                : fill(t('health.rescan.order'), { title: media.title, count: String(media.files), order: media.order })}
            </li>
          ))}
        </ul>
      )}
      {preview.mediaRemoved.length > 0 && (
        <ul>
          {preview.mediaRemoved.map(media => (
            <li key={media.id}>
              {media.title}
              {media.year !== undefined && media.year !== 0 ? ` (${media.year})` : ''}
            </li>
          ))}
        </ul>
      )}
      {preview.skippedRoots.length > 0 && <p className="meta">{fill(t('health.rescan.skipped'), { roots: preview.skippedRoots.join(', ') })}</p>}
      <p>
        {!nothing && (
          <button type="button" disabled={pending} onClick={onApply}>
            {t('health.rescan.apply')}
          </button>
        )}{' '}
        <button type="button" className="quiet" onClick={onCancel}>
          {t('health.rescan.cancel')}
        </button>
      </p>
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
      {issue.detail !== undefined && issue.detail !== '' && <p className="meta">{issue.detail}</p>}
      <p className="meta">{fill(t('health.since'), { date: formatDateTime(issue.since) })}</p>
    </li>
  )
}
