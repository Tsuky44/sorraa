import { useQuery } from '@tanstack/react-query'

import { getHealth } from '../api/client'
import { t } from '../i18n'
import { Page } from '../layout/Layout'
import { HealthSection } from './HealthSection'

export function SystemPage() {
  const health = useQuery({ queryKey: ['health'], queryFn: getHealth, retry: false })

  return (
    <Page title={t('system.title')}>
      {health.isError && (
        <p role="alert" className="error">
          {t('system.status.down')}
        </p>
      )}
      {health.data && (
        <dl className="system-facts">
          <div className="stat">
            <dt className="label">{t('system.status')}</dt>
            <dd className="value">{t(`system.status.${health.data.status}`)}</dd>
          </div>
          <div className="stat">
            <dt className="label">{t('system.version')}</dt>
            <dd className="value">{health.data.version}</dd>
          </div>
        </dl>
      )}
      <HealthSection />
    </Page>
  )
}

export function NotFoundPage() {
  return (
    <Page title={t('notfound.title')}>
      <p className="empty">{t('notfound.text')}</p>
    </Page>
  )
}
