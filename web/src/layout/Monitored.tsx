import { t } from '../i18n'

/** Whether a media or a unit is monitored: a mark, with its meaning in words. */
export function Monitored({ monitored }: { monitored: boolean }) {
  const label = t(monitored ? 'monitored.yes' : 'monitored.no')

  return (
    <span className="monitored" data-monitored={monitored} title={label}>
      <span className="visually-hidden">{label}</span>
    </span>
  )
}

/** The same mark as a switch: pressing it asks for the other state of what name names. */
export function MonitorToggle({
  monitored,
  name,
  onToggle,
}: {
  monitored: boolean
  name: string
  onToggle: (monitored: boolean) => void
}) {
  return (
    <button
      type="button"
      className="monitor-toggle"
      aria-pressed={monitored}
      aria-label={`${t('monitored.yes')} : ${name}`}
      title={t(monitored ? 'monitored.yes' : 'monitored.no')}
      onClick={() => onToggle(!monitored)}
    >
      <span className="monitored" data-monitored={monitored} />
    </button>
  )
}
