import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { type HealthIssue, getSystemHealth, runHealthCheck } from '../api/client'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { HEALTH_REFRESH, SYSTEM_HEALTH, describe, issueTitle } from '../visibility'
import { problemText } from './problem'

/** What is wrong with the installation, and a button to look again now. */
export function HealthSection() {
  const queryClient = useQueryClient()
  const health = useQuery({ queryKey: SYSTEM_HEALTH, queryFn: getSystemHealth, refetchInterval: HEALTH_REFRESH })
  const check = useMutation({ mutationFn: runHealthCheck, onSuccess: checked => queryClient.setQueryData(SYSTEM_HEALTH, checked) })

  return (
    <section aria-labelledby="health-title">
      <h2 id="health-title">{t('health.title')}</h2>
      <p role="alert" className="error">
        {health.isError ? problemText(health.error) : check.isError ? problemText(check.error) : ''}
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
        </button>
      </p>
    </section>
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
