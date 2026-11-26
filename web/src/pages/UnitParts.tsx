import type { Unit } from '../api/client'
import { t } from '../i18n'
import { Icon } from '../layout/Icon'

/** Where a film or an episode stands. */
export function Status({ unit }: { unit: Unit }) {
  if (unit.status === undefined) return null

  return (
    <span className="status" data-status={unit.status}>
      {t(`status.${unit.status}`)}
    </span>
  )
}

/** Opens the interactive search of what name names: an icon in a list, a button with its label elsewhere. */
export function SearchButton({ name, onSearch, labelled = false }: { name: string; onSearch: () => void; labelled?: boolean }) {
  return (
    <button
      type="button"
      className={labelled ? 'quiet' : 'icon-button'}
      aria-label={`${t('search.interactive')} : ${name}`}
      title={t('search.interactive')}
      onClick={onSearch}
    >
      <Icon name="search" size={16} />
      {labelled && t('search.interactive')}
    </button>
  )
}

/** Opens the reason a unit is as it is: an icon in a list, a button with its label elsewhere. */
export function WhyButton({ name, onWhy, labelled = false }: { name: string; onWhy: () => void; labelled?: boolean }) {
  return (
    <button
      type="button"
      className={labelled ? 'quiet' : 'icon-button'}
      aria-label={`${t('why.open')} : ${name}`}
      title={t('why.open')}
      onClick={onWhy}
    >
      <Icon name="help" size={16} />
      {labelled && t('why.open')}
    </button>
  )
}
