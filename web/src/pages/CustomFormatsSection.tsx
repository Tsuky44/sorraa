import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'
import { Link } from 'react-router'

import {
  type Condition,
  type CustomFormat,
  type CustomFormatDraft,
  type FormatLadder,
  type FormatLadderDraft,
  type QualityProfile,
  addCustomFormat,
  addFormatLadder,
  listCustomFormats,
  listFormatLadders,
  listQualityProfiles,
  removeCustomFormat,
  removeFormatLadder,
  replaceCustomFormat,
  replaceFormatLadder,
} from '../api/client'
import { conditionText } from '../conditions'
import { t } from '../i18n'
import { CUSTOM_FORMATS, QUALITY_PROFILES } from '../profiles'
import { FORMAT_LADDERS, type Mark, type SizeTier, isSizeLadder, sizeBounds, sizeConditions, standalone, usersOf } from '../scoring'
import { problemText } from './problem'
import { FormatImportPanel } from './ScoringSetup'

const KINDS = [
  'name',
  'source',
  'resolution',
  'video_codec',
  'audio_codec',
  'hdr',
  'language',
  'group',
  'edition',
  'size',
  'indexer',
  'indexer_flag',
  'streaming_service',
  'bit_depth',
  'release_type',
  'french_variant',
] as const satisfies readonly Condition['kind'][]

/** What the editor is open on: a new format, an existing one, or nothing. */
type Editing = { format: CustomFormat | null } | null

/** A mark as a profile gives it: a signed score, or the ban. */
function markText(mark: Mark): string {
  if (mark === 'forbidden') return t('scoring.forbidden')

  return mark > 0 ? `+${mark}` : String(mark)
}

/** The profiles that count a format, or the tiers of a ladder, with what they make of them; each leads to its profile. */
function UsedBy({ profiles, formats }: { profiles: readonly QualityProfile[] | undefined; formats: readonly CustomFormat[] }) {
  const users = usersOf(profiles ?? [], formats)
  if (users.length === 0) return <span className="meta">{t('settings.formats.unused')}</span>

  return (
    <span className="used-by">
      {users.map(({ profile, marks }) => {
        const first = marks[0]
        const last = marks.at(-1)
        const range = first === undefined || last === undefined ? '' : marks.length === 1 ? markText(first) : `${markText(first)} → ${markText(last)}`

        return (
          <Link key={profile.id} className="chip" to={`/settings/profiles?profile=${profile.id}`}>
            {profile.name} · {range}
          </Link>
        )
      })}
    </span>
  )
}

/** The custom formats and the format ladders: what each recognises, and which profiles count it (ADR 0038). */
export function CustomFormatsSection() {
  const [importing, setImporting] = useState(false)

  return (
    <div className="formats-page">
      <section aria-labelledby="custom-formats-page-title">
        <div className="profile-head">
          <div>
            <h2 id="custom-formats-page-title">{t('settings.formats.title')}</h2>
            <p className="meta">{t('settings.formats.hint')}</p>
          </div>
          <div className="actions">
            <button type="button" className="quiet" aria-pressed={importing} onClick={() => setImporting(!importing)}>
              {t('settings.formats.import')}
            </button>
          </div>
        </div>
        {importing && <FormatImportPanel />}
      </section>
      <FormatLaddersSection />
      <StandaloneFormatsSection />
    </div>
  )
}

/** The formats that stand on their own: each adds its score when a release has it. */
function StandaloneFormatsSection() {
  const queryClient = useQueryClient()
  const formats = useQuery({ queryKey: CUSTOM_FORMATS, queryFn: listCustomFormats })
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })
  const [editing, setEditing] = useState<Editing>(null)
  const remove = useMutation({
    mutationFn: removeCustomFormat,
    // The scores profiles gave the format went with it.
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: CUSTOM_FORMATS }),
        queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES }),
      ]),
  })
  const failure = formats.error ?? remove.error
  // The tiers of the ladders are edited with their ladder, above.
  const alone = formats.data === undefined ? undefined : standalone(formats.data)

  return (
    <section aria-labelledby="custom-formats-title">
      <h2 id="custom-formats-title">{t('scoring.formats.alone')}</h2>
      <p className="meta">{t('scoring.formats.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {alone?.length === 0 && <p className="empty">{t('settings.formats.none')}</p>}
      {alone !== undefined && alone.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.formats.conditions')}</th>
                <th scope="col">{t('settings.formats.used_by')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {alone.map(format => (
                <tr key={format.id}>
                  <th scope="row">{format.name}</th>
                  <td className="meta">
                    {format.conditions.map(conditionText).join(' ; ')}
                    {format.inFilename && ` · ${t('settings.formats.in_filename.short')}`}
                  </td>
                  <td>
                    <UsedBy profiles={profiles.data} formats={[format]} />
                  </td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${format.name}`}
                        onClick={() => setEditing({ format })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={remove.isPending}
                        aria-label={`${t('settings.folders.remove')} : ${format.name}`}
                        onClick={() => remove.mutate(format.id)}
                      >
                        {t('settings.folders.remove')}
                      </button>
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing === null ? (
        <p>
          <button type="button" onClick={() => setEditing({ format: null })}>
            {t('settings.formats.add')}
          </button>
        </p>
      ) : (
        <FormatEditor key={editing.format?.id ?? 'new'} format={editing.format} onClose={() => setEditing(null)} />
      )}
    </section>
  )
}

const EMPTY: Condition = { kind: 'name', value: '', negate: false }

/** The conditions of a format or of a tier: what each looks at, its value, and how it counts. */
function ConditionList({ conditions, onChange, label }: { conditions: Condition[]; onChange: (conditions: Condition[]) => void; label: string }) {
  const change = (index: number, patch: Partial<Condition>) =>
    onChange(conditions.map((condition, i) => (i === index ? { ...condition, ...patch } : condition)))

  return (
    <>
      <ul className="conditions">
        {conditions.map((condition, index) => (
          // Conditions have no identity of their own: their place is their key.
          <li key={index}>
            <select
              value={condition.kind}
              aria-label={`${label} ${t('settings.formats.kind')} ${index + 1}`}
              onChange={event => change(index, { kind: event.target.value as Condition['kind'] })}
            >
              {KINDS.map(kind => (
                <option key={kind} value={kind}>
                  {t(`condition.${kind}`)}
                </option>
              ))}
            </select>
            <input
              type="text"
              required
              maxLength={200}
              spellCheck={false}
              autoComplete="off"
              aria-label={`${label} ${t('settings.formats.value')} ${index + 1}`}
              placeholder={t(`condition.${condition.kind}.example`)}
              value={condition.value}
              onChange={event => change(index, { value: event.target.value })}
            />
            <label>
              <input
                type="checkbox"
                checked={condition.negate === true}
                onChange={event => change(index, { negate: event.target.checked, required: false })}
              />
              {t('settings.formats.negate')}
            </label>
            <label>
              <input
                type="checkbox"
                checked={condition.required === true}
                disabled={condition.negate === true}
                onChange={event => change(index, { required: event.target.checked })}
              />
              {t('settings.formats.required')}
            </label>
            <button
              type="button"
              className="quiet"
              disabled={conditions.length === 1}
              aria-label={`${t('settings.folders.remove')} : ${label} ${t('settings.formats.kind')} ${index + 1}`}
              onClick={() => onChange(conditions.filter((_, i) => i !== index))}
            >
              {t('settings.folders.remove')}
            </button>
          </li>
        ))}
      </ul>
      <p>
        <button type="button" className="quiet" onClick={() => onChange([...conditions, EMPTY])}>
          {t('settings.formats.condition.add')}
        </button>
      </p>
    </>
  )
}

function FormatEditor({ format, onClose }: { format: CustomFormat | null; onClose: () => void }) {
  const [name, setName] = useState(format?.name ?? '')
  const [conditions, setConditions] = useState<Condition[]>(format?.conditions ?? [EMPTY])
  const [inFilename, setInFilename] = useState(format?.inFilename ?? false)
  const nameId = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: CustomFormatDraft) =>
      format === null ? addCustomFormat(draft) : replaceCustomFormat({ customFormatId: format.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: CUSTOM_FORMATS })
    },
  })
  const complete = name.trim() !== '' && conditions.length > 0 && conditions.every(condition => condition.value.trim() !== '')

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate({ name: name.trim(), conditions, inFilename })
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.formats.editing')}>
      <div className="field">
        <label htmlFor={nameId}>{t('settings.profiles.name')}</label>
        <input id={nameId} type="text" required maxLength={100} autoComplete="off" value={name} onChange={event => setName(event.target.value)} />
      </div>
      <fieldset>
        <legend>{t('settings.formats.conditions')}</legend>
        <p className="meta">{t('settings.formats.conditions.hint')}</p>
        <ConditionList conditions={conditions} onChange={setConditions} label="" />
      </fieldset>
      <label>
        <input type="checkbox" checked={inFilename} onChange={event => setInFilename(event.target.checked)} />
        {t('settings.formats.in_filename')}
      </label>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={!complete || save.isPending}>
          {t('settings.profiles.save')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}

/** What the ladder editor is open on: a new ladder of a kind, an existing one, or nothing. */
type EditingLadder = { ladder: FormatLadder | null; sizes: boolean } | null

/** The format ladders: ordered tiers of which a release has the first that matches (ADR 0038). */
function FormatLaddersSection() {
  const queryClient = useQueryClient()
  const ladders = useQuery({ queryKey: FORMAT_LADDERS, queryFn: listFormatLadders })
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })
  const [editing, setEditing] = useState<EditingLadder>(null)
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: FORMAT_LADDERS }),
      queryClient.invalidateQueries({ queryKey: CUSTOM_FORMATS }),
      queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES }),
    ])
  const remove = useMutation({ mutationFn: removeFormatLadder, onSuccess: refresh })
  const failure = ladders.error ?? remove.error

  return (
    <section aria-labelledby="format-ladders-title">
      <h2 id="format-ladders-title">{t('settings.ladders.title')}</h2>
      <p className="meta">{t('settings.ladders.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {ladders.data?.length === 0 && <p className="empty">{t('settings.ladders.none')}</p>}
      {ladders.data !== undefined && ladders.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.ladders.tiers')}</th>
                <th scope="col">{t('settings.formats.used_by')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {ladders.data.map(ladder => (
                <tr key={ladder.id}>
                  <th scope="row">{ladder.name}</th>
                  <td className="meta">
                    {ladder.tiers.map(tier => tier.name).join(' → ')}
                    {ladder.perEpisode && ` · ${t('settings.ladders.per_episode.short')}`}
                  </td>
                  <td>
                    <UsedBy profiles={profiles.data} formats={ladder.tiers} />
                  </td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${ladder.name}`}
                        onClick={() => setEditing({ ladder, sizes: isSizeLadder(ladder.tiers) })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={remove.isPending}
                        aria-label={`${t('settings.folders.remove')} : ${ladder.name}`}
                        onClick={() => remove.mutate(ladder.id)}
                      >
                        {t('settings.folders.remove')}
                      </button>
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing === null ? (
        <p className="actions">
          <button type="button" onClick={() => setEditing({ ladder: null, sizes: true })}>
            {t('settings.ladders.add.sizes')}
          </button>
          <button type="button" className="quiet" onClick={() => setEditing({ ladder: null, sizes: false })}>
            {t('settings.ladders.add.other')}
          </button>
        </p>
      ) : (
        <LadderEditor
          key={`${editing.ladder?.id ?? 'new'}-${editing.sizes}`}
          ladder={editing.ladder}
          sizes={editing.sizes}
          onSaved={refresh}
          onClose={() => setEditing(null)}
        />
      )}
    </section>
  )
}

/** A tier of a ladder that is not a scale of sizes, as edited. */
interface Tier {
  id?: number
  name: string
  conditions: Condition[]
  inFilename: boolean
}

function LadderEditor({
  ladder,
  sizes,
  onSaved,
  onClose,
}: {
  ladder: FormatLadder | null
  sizes: boolean
  onSaved: () => Promise<unknown>
  onClose: () => void
}) {
  const [name, setName] = useState(ladder?.name ?? '')
  const [perEpisode, setPerEpisode] = useState(ladder?.perEpisode ?? false)
  const [from, setFrom] = useState(() => sizeBounds(ladder?.tiers[0]?.conditions[0]?.value ?? '0-')[0])
  const [steps, setSteps] = useState<SizeTier[]>(
    () =>
      ladder?.tiers.map(tier => ({ id: tier.id, name: tier.name, upTo: sizeBounds(tier.conditions[0]?.value ?? '')[1], inFilename: tier.inFilename })) ?? [
        { name: '', upTo: '', inFilename: false },
        { name: '', upTo: '', inFilename: false },
      ],
  )
  const [tiers, setTiers] = useState<Tier[]>(
    () =>
      ladder?.tiers.map(tier => ({ id: tier.id, name: tier.name, conditions: tier.conditions, inFilename: tier.inFilename })) ?? [
        { name: '', conditions: [EMPTY], inFilename: false },
      ],
  )
  const nameId = useId()
  const fromId = useId()
  const save = useMutation({
    mutationFn: (draft: FormatLadderDraft) =>
      ladder === null ? addFormatLadder(draft) : replaceFormatLadder({ formatLadderId: ladder.id, draft }),
    onSuccess: () => {
      onClose()

      return onSaved()
    },
  })

  const bounds = sizeConditions(steps, from)
  const drafted: FormatLadderDraft['tiers'] = sizes
    ? steps.map((step, index) => ({
        ...(step.id === undefined ? {} : { id: step.id }),
        name: step.name.trim(),
        inFilename: step.inFilename,
        conditions: [{ kind: 'size', value: bounds[index] ?? '' }],
      }))
    : tiers.map(tier => ({
        ...(tier.id === undefined ? {} : { id: tier.id }),
        name: tier.name.trim(),
        inFilename: tier.inFilename,
        conditions: tier.conditions,
      }))
  const complete =
    name.trim() !== '' &&
    drafted.length > 0 &&
    drafted.every(tier => tier.name !== '' && tier.conditions.every(condition => condition.value.trim() !== '')) &&
    (!sizes || steps.slice(0, -1).every(step => step.upTo.trim() !== ''))

  const changeStep = (index: number, patch: Partial<SizeTier>) => setSteps(steps.map((step, i) => (i === index ? { ...step, ...patch } : step)))
  const changeTier = (index: number, patch: Partial<Tier>) => setTiers(tiers.map((tier, i) => (i === index ? { ...tier, ...patch } : tier)))
  const moveTier = (index: number, delta: -1 | 1) => {
    const moved = [...tiers]
    const [tier] = moved.splice(index, 1)
    if (tier !== undefined) moved.splice(index + delta, 0, tier)
    setTiers(moved)
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate({ name: name.trim(), perEpisode, tiers: drafted })
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.ladders.editing')}>
      <div className="field">
        <label htmlFor={nameId}>{t('settings.profiles.name')}</label>
        <input id={nameId} type="text" required maxLength={100} autoComplete="off" value={name} onChange={event => setName(event.target.value)} />
      </div>
      {sizes ? (
        <fieldset>
          <legend>{t('settings.ladders.sizes')}</legend>
          <p className="meta">{t('settings.ladders.sizes.hint')}</p>
          <div className="field">
            <label htmlFor={fromId}>{t('settings.ladders.from')}</label>
            <input id={fromId} type="text" inputMode="decimal" className="sim-size" value={from} onChange={event => setFrom(event.target.value)} />
          </div>
          <ul className="conditions">
            {steps.map((step, index) => {
              const last = index === steps.length - 1

              return (
                // Steps have no identity of their own: their place is their key.
                <li key={index}>
                  <input
                    type="text"
                    required
                    maxLength={100}
                    aria-label={`${t('settings.ladders.tier')} ${index + 1}`}
                    placeholder={t('settings.ladders.tier')}
                    value={step.name}
                    onChange={event => changeStep(index, { name: event.target.value })}
                  />
                  <span className="meta">{bounds[index]?.split('-')[0]} →</span>
                  {last ? (
                    <span className="meta">{t('settings.ladders.open')}</span>
                  ) : (
                    <input
                      type="text"
                      inputMode="decimal"
                      required
                      className="sim-size"
                      aria-label={`${t('settings.ladders.up_to')} ${index + 1}`}
                      placeholder={t('settings.ladders.up_to')}
                      value={step.upTo}
                      onChange={event => changeStep(index, { upTo: event.target.value })}
                    />
                  )}
                  <button
                    type="button"
                    className="quiet"
                    disabled={steps.length <= 1}
                    aria-label={`${t('settings.folders.remove')} : ${t('settings.ladders.tier')} ${index + 1}`}
                    onClick={() => setSteps(steps.filter((_, i) => i !== index))}
                  >
                    {t('settings.folders.remove')}
                  </button>
                </li>
              )
            })}
          </ul>
          <p>
            <button type="button" className="quiet" onClick={() => setSteps([...steps, { name: '', upTo: '', inFilename: false }])}>
              {t('settings.ladders.tier.add')}
            </button>
          </p>
          <label>
            <input type="checkbox" checked={perEpisode} onChange={event => setPerEpisode(event.target.checked)} />
            {t('settings.ladders.per_episode')}
          </label>
        </fieldset>
      ) : (
        <fieldset>
          <legend>{t('settings.ladders.tiers')}</legend>
          <p className="meta">{t('settings.ladders.tiers.hint')}</p>
          {tiers.map((tier, index) => (
            // Tiers have no identity of their own: their place is their key.
            <div key={index} className="ladder-tier">
              <div className="search">
                <input
                  type="text"
                  required
                  maxLength={100}
                  aria-label={`${t('settings.ladders.tier')} ${index + 1}`}
                  placeholder={`${t('settings.ladders.tier')} ${index + 1}`}
                  value={tier.name}
                  onChange={event => changeTier(index, { name: event.target.value })}
                />
                <label>
                  <input type="checkbox" checked={tier.inFilename} onChange={event => changeTier(index, { inFilename: event.target.checked })} />
                  {t('settings.formats.in_filename.short')}
                </label>
                <button type="button" className="quiet" disabled={index === 0} onClick={() => moveTier(index, -1)}>
                  {t('settings.ladders.tier.up')}
                </button>
                <button type="button" className="quiet" disabled={index === tiers.length - 1} onClick={() => moveTier(index, 1)}>
                  {t('settings.ladders.tier.down')}
                </button>
                <button type="button" className="quiet" disabled={tiers.length <= 1} onClick={() => setTiers(tiers.filter((_, i) => i !== index))}>
                  {t('settings.folders.remove')}
                </button>
              </div>
              <ConditionList
                conditions={tier.conditions}
                onChange={conditions => changeTier(index, { conditions })}
                label={`${t('settings.ladders.tier')} ${index + 1}`}
              />
            </div>
          ))}
          <p>
            <button type="button" className="quiet" onClick={() => setTiers([...tiers, { name: '', conditions: [EMPTY], inFilename: false }])}>
              {t('settings.ladders.tier.add')}
            </button>
          </p>
        </fieldset>
      )}
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={!complete || save.isPending}>
          {t('settings.profiles.save')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}
