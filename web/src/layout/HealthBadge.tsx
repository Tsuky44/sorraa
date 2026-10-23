import { useQuery } from '@tanstack/react-query'

import { getSystemHealth } from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { HEALTH_REFRESH, SYSTEM_HEALTH, describe, healthTone, problemCount } from '../visibility'

/**
 * A dot beside the System entry of the menu: absent while all is well, amber
 * for something to look at, red for something broken. The text is for those
 * who do not see the colour.
 */
export function HealthBadge() {
  const health = useQuery({ queryKey: SYSTEM_HEALTH, queryFn: getSystemHealth, refetchInterval: HEALTH_REFRESH, retry: false })
  const tone = healthTone(health.data)
  const count = problemCount(health.data)
  if (tone === 'ok') return null

  const text = `${t('health.badge')} : ${describe('health.status', health.data?.status ?? 'degraded')} ${fill(t('health.badge.problems'), { count: String(count) })}`

  return (
    <span className="health-dot" data-tone={tone} role="img" aria-label={text} title={text}>
      {count}
    </span>
  )
}
