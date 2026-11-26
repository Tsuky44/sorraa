import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'

import {
  ApiError,
  type LibraryCriteria,
  type LibraryFilter,
  type Quality,
  type QualityProfile,
  type RootFolder,
  addLibraryFilter,
  removeLibraryFilter,
  replaceLibraryFilter,
} from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { LANGUAGES, languageName } from '../languages'
import { Icon } from '../layout/Icon'
import { LIBRARY_STATES, normalizeCriteria, sameCriteria, toggleValue, withoutCriterion } from '../library'

/** The query of the saved filters of the library. */
export const LIBRARY_FILTERS = ['library-filters'] as const

const GIB = 1024 ** 3
const DAY_MS = 24 * 60 * 60 * 1000
/** How long a typed number waits for the next keystroke before it applies. */
const NUMBER_DELAY_MS = 400

/** The qualities of one resolution, in the order the server lists them, best first. */
function qualityRows(qualities: readonly Quality[]): { label: string; items: { id: string; name: string }[] }[] {
  const rows = [2160, 1080, 720].map(resolution => ({
    label: `${resolution}p`,
    items: qualities
      .filter(quality => quality.resolution === resolution)
      .map(quality => ({ id: quality.id, name: quality.name.replace(new RegExp(`\\s*${resolution}p$`), '') })),
  }))
  rows.push({
    label: t('library.filter.quality.other'),
    items: qualities
      .filter(quality => quality.resolution === undefined || ![2160, 1080, 720].includes(quality.resolution))
      .map(quality => ({ id: quality.id, name: quality.name })),
  })

  return rows.filter(row => row.items.length > 0)
}

/** The day of a moment of the API, for a date input. */
function dayOf(value: string | undefined, shift = 0): string {
  if (value === undefined) return ''
  const time = new Date(value).getTime()

  return Number.isNaN(time) ? '' : new Date(time + shift).toISOString().slice(0, 10)
}

/** The start of a day of a date input, as a moment of the API; undefined for no day. */
function startOf(day: string, shift = 0): string | undefined {
  if (day === '') return undefined
  const time = new Date(`${day}T00:00:00Z`).getTime()

  return Number.isNaN(time) ? undefined : new Date(time + shift).toISOString()
}

/**
 * A number typed in a field, applied a moment after the last keystroke.
 * scale turns what is typed into the value of the criterion: 1024³ for
 * gigabytes typed and bytes kept.
 */
function NumberField({
  label,
  value,
  scale = 1,
  max,
  onCommit,
}: {
  label: string
  value: number | undefined
  scale?: number
  max?: number
  onCommit: (value: number | undefined) => void
}) {
  const shown = (n: number | undefined) => (n === undefined ? '' : String(Math.round((n / scale) * 10) / 10))
  const [text, setText] = useState(shown(value))
  const [seen, setSeen] = useState(value)
  if (value !== seen) {
    setSeen(value)
    setText(shown(value))
  }

  useEffect(() => {
    const trimmed = text.trim().replace(',', '.')
    const typed = trimmed === '' ? undefined : Number(trimmed)
    if (typed !== undefined && (!Number.isFinite(typed) || typed < 0)) return
    const next = typed === undefined ? undefined : Math.round(typed * scale)
    if (next === value) return
    const timer = setTimeout(() => onCommit(next), NUMBER_DELAY_MS)

    return () => clearTimeout(timer)
  }, [text, value, scale, onCommit])

  return (
    <input
      type="number"
      inputMode="decimal"
      min={0}
      max={max}
      step="any"
      aria-label={label}
      value={text}
      onChange={event => setText(event.target.value)}
    />
  )
}

/** A range of two numbers, "from … to …". */
function RangeFields({
  low,
  high,
  labels,
  unit,
  scale,
  max,
  onChange,
}: {
  low: number | undefined
  high: number | undefined
  labels: [string, string]
  unit?: string
  scale?: number
  max?: number
  onChange: (low: number | undefined, high: number | undefined) => void
}) {
  return (
    <div className="range-fields">
      <span className="faint">{t('library.filter.from')}</span>
      <NumberField label={labels[0]} value={low} scale={scale} max={max} onCommit={next => onChange(next, high)} />
      <span className="faint">{t('library.filter.to')}</span>
      <NumberField label={labels[1]} value={high} scale={scale} max={max} onCommit={next => onChange(low, next)} />
      {unit !== undefined && <span className="faint">{unit}</span>}
    </div>
  )
}

/** Languages chosen, each a chip to take it out, and a list to add one. */
function LanguagePicker({ label, chosen, onChange }: { label: string; chosen: string[]; onChange: (codes: string[]) => void }) {
  const left = LANGUAGES.filter(code => !chosen.includes(code)).sort((a, b) => languageName(a).localeCompare(languageName(b)))

  return (
    <div className="language-picker">
      {chosen.length > 0 && (
        <div className="toggles">
          {chosen.map(code => (
            <button
              key={code}
              type="button"
              aria-pressed="true"
              aria-label={fill(t('library.filter.language.remove'), { language: languageName(code) })}
              onClick={() => onChange(chosen.filter(item => item !== code))}
            >
              {languageName(code)}
              <Icon name="close" size={12} />
            </button>
          ))}
        </div>
      )}
      <select
        aria-label={`${label} : ${t('library.filter.language.add')}`}
        value=""
        onChange={event => {
          if (event.target.value !== '') onChange([...chosen, event.target.value])
        }}
      >
        <option value="">{t('library.filter.language.add')}</option>
        {left.map(code => (
          <option key={code} value={code}>
            {languageName(code)}
          </option>
        ))}
      </select>
    </div>
  )
}

/** One saved filter: applied with a click, renamed in place, removed after a confirmation. */
function SavedFilterRow({
  filter,
  current,
  onApply,
}: {
  filter: LibraryFilter
  current: boolean
  onApply: (criteria: LibraryCriteria) => void
}) {
  const queryClient = useQueryClient()
  const [renaming, setRenaming] = useState<string | undefined>()
  const [removing, setRemoving] = useState(false)
  const settled = () => queryClient.invalidateQueries({ queryKey: LIBRARY_FILTERS })
  const rename = useMutation({
    mutationFn: (name: string) => replaceLibraryFilter(filter.id, { name, criteria: filter.criteria }),
    onSuccess: async () => {
      setRenaming(undefined)
      await settled()
    },
  })
  const remove = useMutation({ mutationFn: () => removeLibraryFilter(filter.id), onSuccess: settled })

  if (renaming !== undefined) {
    return (
      <li className="saved-row">
        <form
          className="saved-rename"
          onSubmit={event => {
            event.preventDefault()
            if (renaming.trim() !== '') rename.mutate(renaming.trim())
          }}
        >
          <input
            aria-label={t('library.filters.save.name')}
            value={renaming}
            maxLength={100}
            onChange={event => setRenaming(event.target.value)}
          />
          <button type="submit" disabled={rename.isPending}>
            {t('library.filters.saved.ok')}
          </button>
          <button type="button" className="ghost" onClick={() => setRenaming(undefined)}>
            {t('library.filters.saved.cancel')}
          </button>
        </form>
        {rename.isError && (
          <p role="alert" className="error">
            {fill(t('library.filters.error'), { detail: rename.error instanceof ApiError ? rename.error.message : '' })}
          </p>
        )}
      </li>
    )
  }

  return (
    <li className="saved-row" aria-current={current ? 'true' : undefined}>
      <button type="button" className="saved-apply" onClick={() => onApply(filter.criteria)}>
        {filter.name}
      </button>
      {removing ? (
        <>
          <button type="button" className="danger" disabled={remove.isPending} onClick={() => remove.mutate()}>
            {t('library.filters.saved.confirm')}
          </button>
          <button type="button" className="ghost" onClick={() => setRemoving(false)}>
            {t('library.filters.saved.cancel')}
          </button>
        </>
      ) : (
        <>
          <button
            type="button"
            className="icon-button"
            aria-label={fill(t('library.filters.saved.rename'), { name: filter.name })}
            title={fill(t('library.filters.saved.rename'), { name: filter.name })}
            onClick={() => setRenaming(filter.name)}
          >
            <Icon name="rename" size={14} />
          </button>
          <button
            type="button"
            className="icon-button"
            aria-label={fill(t('library.filters.saved.remove'), { name: filter.name })}
            title={fill(t('library.filters.saved.remove'), { name: filter.name })}
            onClick={() => setRemoving(true)}
          >
            <Icon name="trash" size={14} />
          </button>
        </>
      )}
    </li>
  )
}

/** The filters of the library, in a panel at the side: every change applies at once (UI-03). */
export function LibraryFiltersPanel({
  criteria,
  saved,
  qualities,
  profiles,
  folders,
  onChange,
  onClose,
}: {
  criteria: LibraryCriteria
  saved: LibraryFilter[]
  qualities: Quality[]
  profiles: QualityProfile[]
  folders: RootFolder[]
  onChange: (criteria: LibraryCriteria) => void
  onClose: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const queryClient = useQueryClient()
  const current = saved.find(filter => sameCriteria(filter.criteria, criteria))
  const [name, setName] = useState(current?.name ?? '')
  const existing = saved.find(filter => filter.name.toLocaleLowerCase() === name.trim().toLocaleLowerCase())
  const save = useMutation({
    mutationFn: () => {
      const draft = { name: name.trim(), criteria: normalizeCriteria(criteria) }

      return existing === undefined ? addLibraryFilter(draft) : replaceLibraryFilter(existing.id, draft)
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: LIBRARY_FILTERS }),
  })
  const [addedRange, setAddedRange] = useState(criteria.addedFrom !== undefined || criteria.addedTo !== undefined)

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  const set = (next: Partial<LibraryCriteria>) => onChange({ ...criteria, ...next })
  const added: 'any' | 'week' | 'month' | 'range' = addedRange
    ? 'range'
    : criteria.addedWithinDays === 7
      ? 'week'
      : criteria.addedWithinDays === 30
        ? 'month'
        : 'any'

  return (
    <dialog ref={dialog} className="drawer" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <div>
          <h2 id={titleId}>{t('library.filters.title')}</h2>
          <p className="meta">{t('library.filters.help')}</p>
        </div>
        <button
          type="button"
          className="icon-button"
          aria-label={t('library.filters.close')}
          title={t('library.filters.close')}
          onClick={() => dialog.current?.close()}
        >
          <Icon name="close" size={16} />
        </button>
      </header>
      <div className="drawer-body">
        <section aria-labelledby={`${titleId}-saved`}>
          <h3 id={`${titleId}-saved`}>{t('library.filters.saved')}</h3>
          {saved.length === 0 ? (
            <p className="meta">{t('library.filters.saved.none')}</p>
          ) : (
            <ul className="saved-list">
              {saved.map(filter => (
                <SavedFilterRow key={filter.id} filter={filter} current={filter.id === current?.id} onApply={onChange} />
              ))}
            </ul>
          )}
        </section>

        <fieldset>
          <legend>{t('library.filter.monitored')}</legend>
          <div className="segmented" role="radiogroup" aria-label={t('library.filter.monitored')}>
            {(['any', 'yes', 'no'] as const).map(option => (
              <button
                key={option}
                type="button"
                role="radio"
                aria-checked={(criteria.monitored === undefined ? 'any' : criteria.monitored ? 'yes' : 'no') === option}
                onClick={() => set({ monitored: option === 'any' ? undefined : option === 'yes' })}
              >
                {t(`library.filter.monitored.${option}`)}
              </button>
            ))}
          </div>
        </fieldset>

        <fieldset>
          <legend>
            {t('library.filter.state')} <span className="hint">{t('library.filter.state.hint')}</span>
          </legend>
          <div className="toggles">
            {LIBRARY_STATES.map(state => (
              <button
                key={state}
                type="button"
                aria-pressed={criteria.state?.includes(state) ?? false}
                onClick={() => onChange(toggleValue(criteria, 'state', state))}
              >
                {t(`library.state.${state}`)}
              </button>
            ))}
          </div>
        </fieldset>

        {profiles.length > 0 && (
          <fieldset>
            <legend>{t('library.filter.profile')}</legend>
            <div className="check-list">
              {profiles.map(profile => (
                <label key={profile.id}>
                  <input
                    type="checkbox"
                    checked={criteria.qualityProfileId?.includes(profile.id) ?? false}
                    onChange={() => onChange(toggleValue(criteria, 'qualityProfileId', profile.id))}
                  />
                  {profile.name}
                </label>
              ))}
            </div>
          </fieldset>
        )}

        <fieldset>
          <legend>
            {t('library.filter.quality')} <span className="hint">{t('library.filter.quality.hint')}</span>
          </legend>
          {qualityRows(qualities).map(row => (
            <div key={row.label} className="quality-row">
              <span className="quality-resolution">{row.label}</span>
              <div className="toggles">
                {row.items.map(item => (
                  <button
                    key={item.id}
                    type="button"
                    aria-pressed={criteria.quality?.includes(item.id) ?? false}
                    aria-label={qualities.find(quality => quality.id === item.id)?.name ?? item.name}
                    onClick={() => onChange(toggleValue(criteria, 'quality', item.id))}
                  >
                    {item.name}
                  </button>
                ))}
              </div>
            </div>
          ))}
        </fieldset>

        {folders.length > 0 && (
          <fieldset>
            <legend>{t('library.filter.root')}</legend>
            <div className="check-list">
              {folders.map(folder => (
                <label key={folder.id}>
                  <input
                    type="checkbox"
                    checked={criteria.rootFolderId?.includes(folder.id) ?? false}
                    onChange={() => onChange(toggleValue(criteria, 'rootFolderId', folder.id))}
                  />
                  <span className="mono">{folder.path}</span>
                </label>
              ))}
            </div>
          </fieldset>
        )}

        <fieldset>
          <legend>{t('library.filter.size')}</legend>
          <RangeFields
            low={criteria.sizeMin}
            high={criteria.sizeMax}
            labels={[t('library.filter.size.min'), t('library.filter.size.max')]}
            unit={t('library.size.gb')}
            scale={GIB}
            onChange={(sizeMin, sizeMax) => set({ sizeMin, sizeMax })}
          />
        </fieldset>

        <fieldset>
          <legend>{t('library.filter.year')}</legend>
          <RangeFields
            low={criteria.yearFrom}
            high={criteria.yearTo}
            labels={[t('library.filter.year.min'), t('library.filter.year.max')]}
            max={3000}
            onChange={(yearFrom, yearTo) => set({ yearFrom, yearTo })}
          />
        </fieldset>

        <fieldset>
          <legend>{t('library.filter.originalLanguage')}</legend>
          <LanguagePicker
            label={t('library.filter.originalLanguage')}
            chosen={criteria.originalLanguage ?? []}
            onChange={codes => set({ originalLanguage: codes.length > 0 ? codes : undefined })}
          />
        </fieldset>

        <fieldset>
          <legend>
            {t('library.filter.audioLanguage')} <span className="hint">{t('library.filter.audioLanguage.hint')}</span>
          </legend>
          <LanguagePicker
            label={t('library.filter.audioLanguage')}
            chosen={criteria.audioLanguage ?? []}
            onChange={codes => set({ audioLanguage: codes.length > 0 ? codes : undefined })}
          />
        </fieldset>

        <fieldset>
          <legend>{t('library.filter.added')}</legend>
          <div className="segmented" role="radiogroup" aria-label={t('library.filter.added')}>
            {(['any', 'week', 'month', 'range'] as const).map(option => (
              <button
                key={option}
                type="button"
                role="radio"
                aria-checked={added === option}
                onClick={() => {
                  setAddedRange(option === 'range')
                  const without = withoutCriterion(criteria, 'addedWithinDays', 'addedFrom', 'addedTo')
                  if (option === 'week') onChange({ ...without, addedWithinDays: 7 })
                  else if (option === 'month') onChange({ ...without, addedWithinDays: 30 })
                  else onChange(without)
                }}
              >
                {t(`library.filter.added.${option}`)}
              </button>
            ))}
          </div>
          {added === 'range' && (
            <div className="range-fields">
              <label>
                <span className="faint">{t('library.filter.added.from')}</span>
                <input
                  type="date"
                  value={dayOf(criteria.addedFrom)}
                  onChange={event => set({ addedFrom: startOf(event.target.value) })}
                />
              </label>
              <label>
                <span className="faint">{t('library.filter.added.to')}</span>
                {/* The day chosen is included: the bound is the start of the next one. */}
                <input
                  type="date"
                  value={dayOf(criteria.addedTo, -DAY_MS)}
                  onChange={event => set({ addedTo: startOf(event.target.value, DAY_MS) })}
                />
              </label>
            </div>
          )}
        </fieldset>

        <fieldset>
          <legend>
            {t('library.filter.runtime')} <span className="hint">{t('library.filter.runtime.hint')}</span>
          </legend>
          <RangeFields
            low={criteria.runtimeMin}
            high={criteria.runtimeMax}
            labels={[t('library.filter.runtime.min'), t('library.filter.runtime.max')]}
            unit="min"
            max={10000}
            onChange={(runtimeMin, runtimeMax) => set({ runtimeMin, runtimeMax })}
          />
        </fieldset>
      </div>
      <footer>
        <form
          className="save-filter"
          onSubmit={event => {
            event.preventDefault()
            if (name.trim() !== '') save.mutate()
          }}
        >
          <label htmlFor={`${titleId}-name`} className="visually-hidden">
            {t('library.filters.save.name')}
          </label>
          <input
            id={`${titleId}-name`}
            placeholder={t('library.filters.save.name')}
            value={name}
            maxLength={100}
            onChange={event => setName(event.target.value)}
          />
          <button type="submit" disabled={name.trim() === '' || save.isPending}>
            {existing === undefined ? t('library.filters.save') : t('library.filters.save.update')}
          </button>
          <button type="button" className="ghost" onClick={() => onChange({ kind: criteria.kind, q: criteria.q })}>
            {t('library.filters.clear')}
          </button>
        </form>
        {save.isError && (
          <p role="alert" className="error">
            {fill(t('library.filters.error'), { detail: save.error instanceof ApiError ? save.error.message : '' })}
          </p>
        )}
      </footer>
    </dialog>
  )
}
