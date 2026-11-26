import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type CSSProperties, useState } from 'react'
import { Link } from 'react-router'

import {
  type CustomFormat,
  type Decision,
  type FormatLadder,
  type MediaKind,
  type QualityProfile,
  type QualityProfileDraft,
  listCustomFormats,
  listFormatLadders,
  listQualities,
  listQualityProfiles,
  replaceQualityProfile,
  simulateQualityProfiles,
} from '../api/client'
import { fill, rejectionValues } from '../decision'
import { type MessageKey, formatDateTime, t } from '../i18n'
import {
  type Effect,
  type Effects,
  FORMAT_LADDERS,
  type ScoringEdit,
  type SimulatorRow,
  bestScore,
  changed,
  draftOf,
  editOf,
  highest,
  scoreOf,
  scoreParts,
  simulated,
  standalone,
  strength,
} from '../scoring'
import { problemText } from './problem'
import { CUSTOM_FORMATS, QUALITY_PROFILES } from './QualityProfilesSection'
import { FormatImportPanel, PresetsPanel } from './ScoringSetup'

const TABS = ['profile', 'compare', 'presets', 'import'] as const
type Tab = (typeof TABS)[number]

const KINDS = ['series', 'movie'] as const satisfies readonly MediaKind[]

/** How many profiles are compared at once: the simulation takes no more. */
const MAX_COMPARED = 8

/** Scores, ladders and thresholds of the profiles, with a simulator (ADR 0038). */
export function ScoringSection() {
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })
  const formats = useQuery({ queryKey: CUSTOM_FORMATS, queryFn: listCustomFormats })
  const ladders = useQuery({ queryKey: FORMAT_LADDERS, queryFn: listFormatLadders })
  const [tab, setTab] = useState<Tab>('profile')
  const [profileId, setProfileId] = useState<number | null>(null)
  const failure = profiles.error ?? formats.error ?? ladders.error
  const current = profiles.data?.find(profile => profile.id === profileId) ?? profiles.data?.[0]

  return (
    <section aria-labelledby="scoring-title">
      <h2 id="scoring-title">{t('scoring.title')}</h2>
      <p className="meta">{t('scoring.hint')}</p>
      <div className="score-tabs" role="group" aria-label={t('scoring.title')}>
        {TABS.map(name => (
          <button key={name} type="button" className="quiet" aria-pressed={tab === name} onClick={() => setTab(name)}>
            {t(`scoring.tab.${name}`)}
          </button>
        ))}
      </div>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {tab === 'presets' && (
        <PresetsPanel
          onApplied={id => {
            setProfileId(id)
            setTab('profile')
          }}
        />
      )}
      {tab === 'import' && <FormatImportPanel />}
      {(tab === 'profile' || tab === 'compare') && profiles.data?.length === 0 && (
        <p className="empty">
          {t('scoring.profiles.none')}{' '}
          <button type="button" className="quiet" onClick={() => setTab('presets')}>
            {t('scoring.tab.presets')}
          </button>
        </p>
      )}
      {tab === 'profile' && current !== undefined && formats.data !== undefined && ladders.data !== undefined && (
        <>
          <p className="search">
            <label>
              {t('scoring.profile')}{' '}
              <select value={current.id} onChange={event => setProfileId(Number(event.target.value))}>
                {profiles.data?.map(profile => (
                  <option key={profile.id} value={profile.id}>
                    {profile.name}
                  </option>
                ))}
              </select>
            </label>
            <Link to="/settings/profiles">{t('scoring.profile.qualities')}</Link>
            <Link to="/settings/formats">{t('scoring.profile.formats')}</Link>
          </p>
          <ProfileScoring key={current.id} profile={current} formats={formats.data} ladders={ladders.data} />
        </>
      )}
      {tab === 'compare' && profiles.data !== undefined && profiles.data.length > 0 && formats.data !== undefined && ladders.data !== undefined && (
        <ProfilesCompare profiles={profiles.data} formats={formats.data} ladders={ladders.data} />
      )}
    </section>
  )
}

/** One profile: what it is used for, its thresholds, its scores, and what they do to releases. */
function ProfileScoring({ profile, formats, ladders }: { profile: QualityProfile; formats: CustomFormat[]; ladders: FormatLadder[] }) {
  const queryClient = useQueryClient()
  const [edit, setEdit] = useState<ScoringEdit>(() => editOf(profile))
  const save = useMutation({
    mutationFn: replaceQualityProfile,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES }),
  })
  const draft = draftOf(profile, edit)
  const dirty = changed(profile, edit)
  const alone = standalone(formats)
  const setEffect = (id: number, effect: Effect) => setEdit({ ...edit, effects: { ...edit.effects, [id]: effect } })
  const toggleKind = (kind: MediaKind, on: boolean) =>
    setEdit({ ...edit, defaultFor: on ? [...edit.defaultFor, kind] : edit.defaultFor.filter(other => other !== kind) })

  return (
    <div className="scoring">
      <div className="scoring-main">
        <div className="card-box score-card">
          <h3>{profile.name}</h3>
          <fieldset className="plain">
            <legend>{t('scoring.default_for')}</legend>
            <span className="checks">
              {KINDS.map(kind => (
                <label key={kind}>
                  <input type="checkbox" checked={edit.defaultFor.includes(kind)} onChange={event => toggleKind(kind, event.target.checked)} />
                  {t(`library.filter.${kind}`)}
                </label>
              ))}
            </span>
          </fieldset>
          <p className="meta">{t('scoring.default_for.hint')}</p>
        </div>

        <ThresholdsCard edit={edit} onChange={setEdit} best={bestScore(ladders, formats, edit.effects)} />

        {ladders.map(ladder => (
          <div key={ladder.id} className="card-box score-card">
            <h3>
              {ladder.name} <span className="meta">{t(ladder.perEpisode ? 'scoring.ladder.per_episode' : 'scoring.ladder.hint')}</span>
            </h3>
            <div className="tiles">
              {ladder.tiers.map(tier => (
                <EffectInput
                  key={tier.id}
                  label={tier.name}
                  effect={edit.effects[tier.id]}
                  top={highest(ladder.tiers, edit.effects)}
                  onChange={effect => setEffect(tier.id, effect)}
                />
              ))}
            </div>
          </div>
        ))}

        <div className="card-box score-card">
          <h3>
            {t('settings.formats.title')} <span className="meta">{t('scoring.formats.hint')}</span>
          </h3>
          {alone.length === 0 && ladders.length === 0 && <p className="empty">{t('scoring.formats.none')}</p>}
          <div className="tiles">
            {alone.map(format => (
              <EffectInput
                key={format.id}
                label={format.name}
                effect={edit.effects[format.id]}
                top={highest(alone, edit.effects)}
                onChange={effect => setEffect(format.id, effect)}
              />
            ))}
          </div>
        </div>

        <div className="actions">
          <button type="button" disabled={!dirty || save.isPending} onClick={() => save.mutate({ qualityProfileId: profile.id, draft })}>
            {t('settings.profiles.save')}
          </button>
          <button type="button" className="quiet" disabled={!dirty} onClick={() => setEdit(editOf(profile))}>
            {t('settings.profiles.cancel')}
          </button>
          {dirty && <span className="meta">{t('scoring.unsaved')}</span>}
        </div>
        <p role="alert" className="error">
          {save.isError ? problemText(save.error) : ''}
        </p>
      </div>
      <Simulator drafts={[draft]} names={[profile.name]} multiLanguages={profile.languages} />
    </div>
  )
}

/** The three thresholds of a profile, on the axis of the scores a release can reach. */
function ThresholdsCard({ edit, onChange, best }: { edit: ScoringEdit; onChange: (edit: ScoringEdit) => void; best: number }) {
  const set = (name: keyof ScoringEdit['thresholds'], value: string) => onChange({ ...edit, thresholds: { ...edit.thresholds, [name]: value } })
  const minimum = Number(edit.thresholds.minimum) || 0
  const cutoff = Number(edit.thresholds.cutoff) || 0
  const scale = Math.max(best, cutoff, minimum, 1)
  const share = (value: number) => `${Math.min(Math.max(value / scale, 0), 1) * 100}%`

  return (
    <div className="card-box score-card">
      <h3>{t('scoring.thresholds')}</h3>
      <div className="axis" aria-hidden="true">
        <span className="axis-refused" style={{ width: share(minimum) }} />
        <span className="axis-taken" style={{ width: share((cutoff > 0 ? cutoff : scale) - Math.max(minimum, 0)) }} />
      </div>
      <p className="meta">{fill(t('scoring.thresholds.best'), { best: String(best) })}</p>
      {cutoff > best && <p className="warning">{t('scoring.thresholds.unreachable')}</p>}
      <div className="threshold-fields">
        {(['minimum', 'cutoff', 'gain'] as const).map(name => (
          <label key={name} className="field">
            <span>{t(`scoring.thresholds.${name}`)}</span>
            <input
              type="number"
              step={1}
              placeholder={name === 'cutoff' ? t('scoring.thresholds.cutoff.none') : ''}
              value={edit.thresholds[name]}
              onChange={event => set(name, event.target.value)}
            />
            <span className="meta">{t(`scoring.thresholds.${name}.hint`)}</span>
          </label>
        ))}
      </div>
    </div>
  )
}

/** The score of one format in one profile, with the switch that forbids it. */
function EffectInput({
  label,
  effect,
  top,
  differs = false,
  onChange,
}: {
  label: string
  effect: Effect | undefined
  top: number
  differs?: boolean
  onChange: (effect: Effect) => void
}) {
  const forbidden = effect?.forbidden === true
  const style = { '--strength': strength(scoreOf(effect), top) } as CSSProperties

  return (
    <span className={`tile${forbidden ? ' forbidden' : ''}${differs ? ' differs' : ''}`} style={style}>
      <span className="tile-label">{label}</span>
      <span className="effect">
        <input
          type="number"
          step={1}
          aria-label={`${t('scoring.score')} : ${label}`}
          placeholder={forbidden ? t('scoring.forbidden') : t('scoring.ignored')}
          disabled={forbidden}
          value={forbidden ? '' : (effect?.score ?? '')}
          onChange={event => onChange({ score: event.target.value, forbidden: false })}
        />
        <button
          type="button"
          className="quiet"
          aria-pressed={forbidden}
          aria-label={`${t('scoring.forbid')} : ${label}`}
          title={t('scoring.forbid')}
          onClick={() => onChange({ score: forbidden ? '' : (effect?.score ?? ''), forbidden: !forbidden })}
        >
          <svg aria-hidden="true" width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth="1.6">
            <circle cx="7" cy="7" r="5.5" />
            <path d="M3.2 10.8l7.6-7.6" />
          </svg>
        </button>
      </span>
    </span>
  )
}

const EXAMPLES: SimulatorRow[] = [
  { name: 'Serie.S02E04.MULTi.2160p.WEB-DL.HDR.H265-GRP', size: '6.4', freeleech: false, episodes: '' },
  { name: 'Serie.S02E04.MULTi.1080p.WEB.H264-GRP', size: '3.1', freeleech: false, episodes: '' },
  { name: 'Serie.S02E04.FRENCH.1080p.WEB.x265-GRP', size: '1.4', freeleech: true, episodes: '' },
]

/** Releases typed by hand, weighed against the profiles as they are being edited: nothing is saved. */
function Simulator({ drafts, names, multiLanguages }: { drafts: QualityProfileDraft[]; names: string[]; multiLanguages: string[] }) {
  const [rows, setRows] = useState<SimulatorRow[]>(EXAMPLES)
  const [heldQuality, setHeldQuality] = useState('')
  const [heldScore, setHeldScore] = useState('')
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const releases = simulated(rows)
  const request = {
    profiles: drafts,
    releases,
    multiLanguages,
    ...(heldQuality === '' ? {} : { heldQuality, heldFormatScore: Number(heldScore) || 0 }),
  }
  const simulation = useQuery({
    queryKey: ['quality-profile-simulation', request],
    queryFn: () => simulateQualityProfiles(request),
    enabled: releases.length > 0 && drafts.length > 0,
    placeholderData: keepPreviousData,
  })
  const change = (index: number, patch: Partial<SimulatorRow>) => setRows(rows.map((row, i) => (i === index ? { ...row, ...patch } : row)))
  const nameOf = (id: string | undefined) => qualities.data?.find(quality => quality.id === id)?.name ?? id ?? ''
  const reasons = (decision: Decision) =>
    decision.rejections.map(rejection =>
      fill(t(`reject.${rejection.reason}`), rejectionValues(rejection, nameOf, formatDateTime, reason => t(`pause.${reason}` as MessageKey))),
    )
  const scale = Math.max(1, ...(simulation.data ?? []).flatMap(entry => entry.decisions.map(decision => decision.formatScore)))

  return (
    <aside className="card-box simulator" aria-label={t('scoring.simulator')}>
      <h3>{t('scoring.simulator')}</h3>
      <p className="meta">{t('scoring.simulator.hint')}</p>
      <ul className="sim-rows">
        {rows.map((row, index) => (
          // Rows have no identity of their own: their place is their key.
          <li key={index}>
            <input
              type="text"
              className="sim-name"
              spellCheck={false}
              autoComplete="off"
              aria-label={`${t('scoring.simulator.name')} ${index + 1}`}
              placeholder={t('scoring.simulator.name')}
              value={row.name}
              onChange={event => change(index, { name: event.target.value })}
            />
            <input
              type="text"
              inputMode="decimal"
              className="sim-size"
              aria-label={`${t('scoring.simulator.size')} ${index + 1}`}
              placeholder={t('scoring.simulator.size')}
              value={row.size}
              onChange={event => change(index, { size: event.target.value })}
            />
            <input
              type="text"
              inputMode="numeric"
              className="sim-size"
              aria-label={`${t('scoring.simulator.episodes')} ${index + 1}`}
              placeholder={t('scoring.simulator.episodes')}
              value={row.episodes}
              onChange={event => change(index, { episodes: event.target.value })}
            />
            <label>
              <input type="checkbox" checked={row.freeleech} onChange={event => change(index, { freeleech: event.target.checked })} />
              {t('scoring.simulator.freeleech')}
            </label>
            <button
              type="button"
              className="quiet"
              aria-label={`${t('settings.folders.remove')} ${index + 1}`}
              onClick={() => setRows(rows.filter((_, i) => i !== index))}
            >
              {t('settings.folders.remove')}
            </button>
          </li>
        ))}
      </ul>
      <p>
        <button type="button" className="quiet" onClick={() => setRows([...rows, { name: '', size: '', freeleech: false, episodes: '' }])}>
          {t('scoring.simulator.add')}
        </button>
      </p>
      <div className="search">
        <label>
          {t('scoring.simulator.held')}{' '}
          <select value={heldQuality} onChange={event => setHeldQuality(event.target.value)}>
            <option value="">{t('scoring.simulator.held.none')}</option>
            {qualities.data?.map(quality => (
              <option key={quality.id} value={quality.id}>
                {quality.name}
              </option>
            ))}
          </select>
        </label>
        {heldQuality !== '' && (
          <input
            type="number"
            step={1}
            className="sim-size"
            aria-label={t('scoring.simulator.held.score')}
            placeholder={t('scoring.simulator.held.score')}
            value={heldScore}
            onChange={event => setHeldScore(event.target.value)}
          />
        )}
      </div>
      <p role="alert" className="error">
        {simulation.isError ? problemText(simulation.error) : ''}
      </p>
      <ul className="sim-results">
        {simulation.data?.map((entry, index) => (
          <li key={index}>
            <code>{releases[index]?.name ?? entry.release.title}</code>
            {entry.decisions.map((decision, at) => (
              <div key={at} className={`sim-decision${decision.accepted ? '' : ' refused'}`}>
                <div className="sim-head">
                  {names.length > 1 && <span>{names[at]}</span>}
                  <strong>{decision.accepted ? decision.formatScore : t('scoring.simulator.refused')}</strong>
                </div>
                <div className="parts" aria-hidden="true">
                  {scoreParts(decision).map((part, i) => (
                    <span key={i} className={`part part-${i % 5}`} style={{ width: `${(Math.max(part.score, 0) / scale) * 100}%` }} />
                  ))}
                </div>
                <p className="meta">
                  {decision.formats
                    .map(match => `${match.name} ${match.forbidden === true ? t('scoring.forbidden') : (match.score > 0 ? '+' : '') + match.score}`)
                    .join(', ')}
                </p>
                {reasons(decision).map((reason, i) => (
                  <p key={i} className="sim-reason">
                    {reason}
                  </p>
                ))}
                {decision.accepted && decision.upgrade && <p className="sim-upgrade">{t('scoring.simulator.replaces')}</p>}
              </div>
            ))}
          </li>
        ))}
      </ul>
    </aside>
  )
}

/** Several profiles side by side: the same scores, the same releases. */
function ProfilesCompare({ profiles, formats, ladders }: { profiles: QualityProfile[]; formats: CustomFormat[]; ladders: FormatLadder[] }) {
  const queryClient = useQueryClient()
  const [picked, setPicked] = useState<number[]>(() => profiles.slice(0, 4).map(profile => profile.id))
  const [edits, setEdits] = useState<Record<number, ScoringEdit>>({})
  const [differencesOnly, setDifferencesOnly] = useState(false)
  const shown = profiles.filter(profile => picked.includes(profile.id))
  const editFor = (profile: QualityProfile) => edits[profile.id] ?? editOf(profile)
  const dirty = shown.filter(profile => changed(profile, editFor(profile)))
  const save = useMutation({
    mutationFn: async () => {
      for (const profile of dirty) {
        await replaceQualityProfile({ qualityProfileId: profile.id, draft: draftOf(profile, editFor(profile)) })
      }
    },
    onSuccess: () => {
      setEdits({})

      return queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES })
    },
  })
  const update = (profile: QualityProfile, edit: ScoringEdit) => setEdits({ ...edits, [profile.id]: edit })
  const setEffect = (profile: QualityProfile, id: number, effect: Effect) => {
    const edit = editFor(profile)
    update(profile, { ...edit, effects: { ...edit.effects, [id]: effect } })
  }
  const first = shown[0]
  const same = (a: Effects, b: Effects, id: number) =>
    scoreOf(a[id]) === scoreOf(b[id]) && (a[id]?.forbidden ?? false) === (b[id]?.forbidden ?? false)
  const differs = (profile: QualityProfile, id: number) =>
    first !== undefined && profile.id !== first.id && !same(editFor(profile).effects, editFor(first).effects, id)
  const kept = (list: readonly CustomFormat[]) =>
    differencesOnly ? list.filter(format => shown.some(profile => differs(profile, format.id))) : [...list]
  const groups = [
    ...ladders.map(ladder => ({ key: `ladder-${ladder.id}`, name: ladder.name, formats: kept(ladder.tiers) })),
    { key: 'formats', name: t('settings.formats.title'), formats: kept(standalone(formats)) },
  ].filter(group => group.formats.length > 0)

  return (
    <div className="scoring">
      <div className="scoring-main">
        <div className="card-box score-card">
          <h3>{t('scoring.compare.profiles')}</h3>
          <span className="checks">
            {profiles.map(profile => (
              <label key={profile.id}>
                <input
                  type="checkbox"
                  checked={picked.includes(profile.id)}
                  disabled={!picked.includes(profile.id) && picked.length >= MAX_COMPARED}
                  onChange={event => setPicked(event.target.checked ? [...picked, profile.id] : picked.filter(id => id !== profile.id))}
                />
                {profile.name}
              </label>
            ))}
          </span>
          <label>
            <input type="checkbox" checked={differencesOnly} onChange={event => setDifferencesOnly(event.target.checked)} />
            {t('scoring.compare.differences')}
          </label>
        </div>

        <div className="card-box score-card">
          <h3>{t('scoring.thresholds')}</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col">{t('scoring.profile')}</th>
                  <th scope="col">{t('scoring.thresholds.minimum')}</th>
                  <th scope="col">{t('scoring.thresholds.cutoff')}</th>
                  <th scope="col">{t('scoring.thresholds.gain')}</th>
                  <th scope="col">{t('scoring.default_for')}</th>
                </tr>
              </thead>
              <tbody>
                {shown.map(profile => {
                  const edit = editFor(profile)

                  return (
                    <tr key={profile.id}>
                      <th scope="row">{profile.name}</th>
                      {(['minimum', 'cutoff', 'gain'] as const).map(name => (
                        <td key={name}>
                          <input
                            type="number"
                            step={1}
                            className="sim-size"
                            aria-label={`${profile.name} : ${t(`scoring.thresholds.${name}`)}`}
                            value={edit.thresholds[name]}
                            onChange={event => update(profile, { ...edit, thresholds: { ...edit.thresholds, [name]: event.target.value } })}
                          />
                        </td>
                      ))}
                      <td>
                        <span className="checks">
                          {KINDS.map(kind => (
                            <label key={kind}>
                              <input
                                type="checkbox"
                                checked={edit.defaultFor.includes(kind)}
                                aria-label={`${profile.name} : ${t(`settings.folders.default.${kind}`)}`}
                                onChange={event =>
                                  update(profile, {
                                    ...edit,
                                    defaultFor: event.target.checked ? [...edit.defaultFor, kind] : edit.defaultFor.filter(other => other !== kind),
                                  })
                                }
                              />
                              {t(`library.filter.${kind}`)}
                            </label>
                          ))}
                        </span>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </div>

        {groups.map(group => (
          <div key={group.key} className="card-box score-card">
            <h3>{group.name}</h3>
            <div className="compare-scroll">
              {shown.map(profile => (
                <div key={profile.id} className="compare-row">
                  <span className="compare-name">{profile.name}</span>
                  <div className="tiles">
                    {group.formats.map(format => (
                      <EffectInput
                        key={format.id}
                        label={format.name}
                        effect={editFor(profile).effects[format.id]}
                        top={highest(group.formats, editFor(profile).effects)}
                        differs={differs(profile, format.id)}
                        onChange={effect => setEffect(profile, format.id, effect)}
                      />
                    ))}
                  </div>
                </div>
              ))}
            </div>
          </div>
        ))}
        {differencesOnly && groups.length === 0 && <p className="empty">{t('scoring.compare.same')}</p>}

        <div className="actions">
          <button type="button" disabled={dirty.length === 0 || save.isPending} onClick={() => save.mutate()}>
            {t('settings.profiles.save')}
          </button>
          <button type="button" className="quiet" disabled={dirty.length === 0} onClick={() => setEdits({})}>
            {t('settings.profiles.cancel')}
          </button>
          {dirty.length > 0 && <span className="meta">{t('scoring.unsaved')}</span>}
        </div>
        <p role="alert" className="error">
          {save.isError ? problemText(save.error) : ''}
        </p>
      </div>
      <Simulator
        drafts={shown.map(profile => draftOf(profile, editFor(profile)))}
        names={shown.map(profile => profile.name)}
        multiLanguages={[...new Set(shown.flatMap(profile => profile.languages))]}
      />
    </div>
  )
}
