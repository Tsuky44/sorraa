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
        <section className="summary">
          <dl>
            <dt>{t('system.status')}</dt>
            <dd>{t(`system.status.${health.data.status}`)}</dd>
            <dt>{t('system.version')}</dt>
            <dd>{health.data.version}</dd>
          </dl>
        </section>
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
