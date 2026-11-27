import type { WebhookEventKind } from '../api/client'
import { t } from '../i18n'
import { EVENT_GROUPS } from '../notifications'

/**
 * The events a webhook or a connection is given, ticked in their groups: only
 * those it can take are offered. None ticked would be sent as every one, so
 * the form says so instead of letting it be saved.
 */
export function EventChoice({
  offered,
  ticked,
  hint,
  onChange,
}: {
  offered: readonly WebhookEventKind[]
  ticked: readonly WebhookEventKind[]
  hint: string
  onChange: (events: WebhookEventKind[]) => void
}) {
  const groups = EVENT_GROUPS.map(group => ({ ...group, events: group.events.filter(kind => offered.includes(kind)) })).filter(
    group => group.events.length > 0,
  )

  function tick(kind: WebhookEventKind, on: boolean) {
    onChange(on ? [...ticked, kind] : ticked.filter(other => other !== kind))
  }

  return (
    <fieldset>
      <legend>{t('notifications.events')}</legend>
      {groups.map(group => (
        <div key={group.label} className="event-group">
          <h3 className="group-label">{t(group.label)}</h3>
          <span className="checks">
            {group.events.map(kind => (
              <label key={kind}>
                <input type="checkbox" checked={ticked.includes(kind)} onChange={event => tick(kind, event.target.checked)} />
                {t(`event.${kind}`)}
              </label>
            ))}
          </span>
        </div>
      ))}
      <p className={ticked.length === 0 ? 'meta error-text' : 'meta'}>{ticked.length === 0 ? t('notifications.events.none') : hint}</p>
    </fieldset>
  )
}
