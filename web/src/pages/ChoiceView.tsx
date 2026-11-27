import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useCallback, useMemo, useState } from 'react'

import { type GrabChoice, listQualities } from '../api/client'
import {
  type NameOf,
  alternativeText,
  choiceSummary,
  formatChips,
  formatTerms,
  gainsText,
  heldText,
  languageText,
  qualityText,
  signed,
  triggerText,
} from '../choice'
import { fill, rankingNotes } from '../decision'
import { plural, t } from '../i18n'

/** The names of the qualities, to write a quality id as people read it. */
export function useQualityNames(): NameOf {
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })

  return useCallback(
    (id: string | undefined) => qualities.data?.find(quality => quality.id === id)?.name ?? id ?? '',
    [qualities.data],
  )
}

/** Why a release was taken, in a line under its name. */
export function ChoiceLine({ choice, nameOf }: { choice: GrabChoice; nameOf: NameOf }) {
  return <span className="because">{choiceSummary(choice, nameOf).join(' · ')}</span>
}

/** Why a release was taken, in full: what started it, what the profile asked, what it replaces, and the others. */
export function ChoiceDetail({ choice, nameOf }: { choice: GrabChoice; nameOf: NameOf }) {
  const { decision } = choice
  const notes = rankingNotes(decision)

  return (
    <dl className="why-detail">
      <dt>{t('choice.label.trigger')}</dt>
      <dd>{triggerText(choice)}</dd>
      <dt>{t('choice.label.quality')}</dt>
      <dd>{qualityText(choice, nameOf).join(' ')}</dd>
      <dt>{t('choice.label.language')}</dt>
      <dd>{languageText(decision)}</dd>
      <dt>{t('choice.label.formats')}</dt>
      <dd>
        {decision.formats.length === 0 ? (
          t('choice.formats.none')
        ) : (
          <span className="chips">
            {formatChips(decision).map(chip => (
              <span
                key={chip.label}
                className="chip"
                data-score={chip.forbidden || chip.score < 0 ? 'minus' : chip.score > 0 ? 'plus' : undefined}
                data-ladder={chip.ladder || undefined}
              >
                {chip.label} {chip.forbidden ? t('choice.formats.forbidden') : signed(chip.score)}
              </span>
            ))}
          </span>
        )}
        <span className="meta">{formatTerms(choice)}</span>
      </dd>
      <dt>{t('choice.label.ranking')}</dt>
      <dd>{notes.length === 0 ? t('choice.ranking.none') : notes.map(([key, values]) => fill(t(key), values)).join(' · ')}</dd>
      <dt>{t('choice.label.replaces')}</dt>
      <dd>{choice.held === undefined ? t('choice.replaces.none') : `${heldText(choice.held, nameOf)}. ${gainsText(choice.gains)}`}</dd>
      <dt>{t('choice.label.others')}</dt>
      <dd>
        {choice.trigger === 'manual' ? (
          t('choice.others.manual')
        ) : choice.others.length === 0 ? (
          t('choice.others.none')
        ) : (
          <>
            {fill(t('choice.others.count'), { weighed: String(choice.weighed), accepted: String(choice.accepted) })}
            <ul>
              {choice.others.map(other => (
                <li key={other.releaseName}>
                  <span className="path">{other.releaseName}</span>
                  {other.indexer !== undefined && <span className="meta"> ({other.indexer})</span>} : {alternativeText(other, nameOf)}
                </li>
              ))}
            </ul>
          </>
        )}
      </dd>
    </dl>
  )
}

/** Why a release was taken, folded under its line until asked for. */
export function ChoiceDisclosure({ choice, nameOf }: { choice: GrabChoice; nameOf: NameOf }) {
  return (
    <>
      <ChoiceLine choice={choice} nameOf={nameOf} />
      <details className="why-more">
        <summary>{t('choice.why')}</summary>
        <ChoiceDetail choice={choice} nameOf={nameOf} />
      </details>
    </>
  )
}

/** Which rows of a list are selected, kept to the rows that are still there. */
export interface Selection<K = number> {
  selected: ReadonlySet<K>
  /** The selected rows that are still listed. */
  ids: K[]
  all: boolean
  some: boolean
  toggle: (id: K) => void
  /** Ticks every one of the rows, or unticks them when they all are. */
  toggleMany: (ids: readonly K[]) => void
  toggleAll: () => void
  clear: () => void
}

export function useSelection<K = number>(listed: readonly K[]): Selection<K> {
  const [picked, setPicked] = useState<ReadonlySet<K>>(() => new Set())
  const ids = useMemo(() => listed.filter(id => picked.has(id)), [listed, picked])
  const all = listed.length > 0 && ids.length === listed.length

  return {
    selected: picked,
    ids,
    all,
    some: ids.length > 0 && !all,
    toggle: id =>
      setPicked(current => {
        const next = new Set(current)
        if (next.has(id)) next.delete(id)
        else next.add(id)

        return next
      }),
    toggleMany: ids =>
      setPicked(current => {
        const next = new Set(current)
        const every = ids.every(id => next.has(id))
        for (const id of ids) {
          if (every) next.delete(id)
          else next.add(id)
        }

        return next
      }),
    toggleAll: () => setPicked(all ? new Set() : new Set(listed)),
    clear: () => setPicked(new Set()),
  }
}

/** The box of a header that selects every row, half ticked when only some are. */
export function SelectAllBox<K>({ selection }: { selection: Selection<K> }) {
  return (
    <input
      type="checkbox"
      aria-label={t('select.all')}
      checked={selection.all}
      ref={box => {
        if (box !== null) box.indeterminate = selection.some
      }}
      onChange={selection.toggleAll}
    />
  )
}

/** The box of a row. */
export function SelectBox<K>({ selection, id, name }: { selection: Selection<K>; id: K; name: string }) {
  return (
    <input type="checkbox" aria-label={fill(t('select.row'), { name })} checked={selection.selected.has(id)} onChange={() => selection.toggle(id)} />
  )
}

/** What can be done to the selected rows, above the table, while some are. */
export function SelectBar<K>({ selection, children }: { selection: Selection<K>; children: ReactNode }) {
  if (selection.ids.length === 0) return null

  return (
    <div className="select-bar" role="toolbar" aria-label={t('select.actions')}>
      <span className="select-count">{fill(plural(selection.ids.length, 'select.count'), { count: String(selection.ids.length) })}</span>
      {children}
      <span className="spacer" />
      <button type="button" className="ghost" onClick={selection.clear}>
        {t('select.clear')}
      </button>
    </div>
  )
}
