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
