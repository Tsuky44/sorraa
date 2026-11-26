import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type CSSProperties, useId, useState } from 'react'
import { Link } from 'react-router'

import {
  type CustomFormat,
  type Decision,
  type FormatLadder,
  type MediaKind,
  type QualityProfile,
  type QualityProfileDraft,
  listQualities,
  replaceQualityProfile,
  simulateQualityProfiles,
} from '../api/client'
import { fill, rejectionValues, releaseFacts } from '../decision'
import { type MessageKey, formatDateTime, t } from '../i18n'
import { LANGUAGES, MULTI, languageName } from '../languages'
import { QUALITY_PROFILES } from '../profiles'
import {
  type Effect,
  type Effects,
  type ScoringEdit,
  type SimulatorRow,
  type Thresholds,
  changed,
  draftOf,
  editOf,
  heldLanguages,
  highest,
  isScored,
  scoreOf,
  scoreParts,
  simulated,
  standalone,
  strength,
} from '../scoring'
import { problemText } from './problem'

const KINDS = ['series', 'movie'] as const satisfies readonly MediaKind[]

/** How many profiles are compared at once: the simulation takes no more. */
const MAX_COMPARED = 8

/** The scores of one profile: a group per ladder it counts, the formats on their own, the ladders it does not count folded away. */
export function ScoreGroups({
  formats,
  ladders,
  effects,
  onChange,
}: {
  formats: CustomFormat[]
  ladders: FormatLadder[]
  effects: Effects
  onChange: (id: number, effect: Effect) => void
}) {
  // The ladders shown: those the profile counts when it is opened, and those opened since.
  const [opened, setOpened] = useState<number[]>(() => ladders.filter(ladder => isScored(ladder.tiers, effects)).map(ladder => ladder.id))
  const alone = standalone(formats)
  const shown = ladders.filter(ladder => opened.includes(ladder.id))
  const folded = ladders.filter(ladder => !opened.includes(ladder.id))

  if (alone.length === 0 && ladders.length === 0) {
    return (
      <p className="empty">
        {t('scoring.formats.none')} <Link to="/settings/formats">{t('settings.formats.title')}</Link>
      </p>
    )
  }

  return (
    <>
      {shown.map(ladder => (
        <div key={ladder.id} className="score-group">
          <h4>
            {ladder.name} <span className="meta">{t(ladder.perEpisode ? 'scoring.ladder.per_episode' : 'scoring.ladder.hint')}</span>
          </h4>
          <div className="tiles">
            {ladder.tiers.map(tier => (
              <EffectInput
                key={tier.id}
                label={tier.name}
                effect={effects[tier.id]}
                top={highest(ladder.tiers, effects)}
                onChange={effect => onChange(tier.id, effect)}
              />
            ))}
          </div>
        </div>
      ))}
      {alone.length > 0 && (
        <div className="score-group">
          <h4>
            {t('scoring.formats.alone')} <span className="meta">{t('scoring.formats.hint')}</span>
          </h4>
          <div className="tiles">
            {alone.map(format => (
              <EffectInput
                key={format.id}
                label={format.name}
                effect={effects[format.id]}
                top={highest(alone, effects)}
                onChange={effect => onChange(format.id, effect)}
              />
            ))}
          </div>
        </div>
      )}
      {folded.map(ladder => (
        <div key={ladder.id} className="score-group folded">
          <span>
            <strong>{ladder.name}</strong>{' '}
            <span className="meta">{fill(t('scoring.ladder.unused'), { tiers: String(ladder.tiers.length) })}</span>
          </span>
          <button type="button" className="quiet" onClick={() => setOpened([...opened, ladder.id])}>
            {t('scoring.ladder.use')}
          </button>
        </div>
      ))}
    </>
  )
}

/** The three thresholds of a profile, on the axis of the scores a release can reach. */
export function ThresholdsCard({ thresholds, onChange, best }: { thresholds: Thresholds; onChange: (thresholds: Thresholds) => void; best: number }) {
  const minimum = Number(thresholds.minimum) || 0
  const cutoff = Number(thresholds.cutoff) || 0
  const scale = Math.max(best, cutoff, minimum, 1)
  const share = (value: number) => Math.min(Math.max(value / scale, 0), 1) * 100
  const taken = share(cutoff > 0 ? cutoff : scale) - share(minimum)

  return (
    <div className="score-group thresholds">
      <h4>{t('scoring.thresholds')}</h4>
      <div className="axis" aria-hidden="true">
        <span className="axis-refused" style={{ width: `${share(minimum)}%` }} />
        <span className="axis-taken" style={{ width: `${Math.max(taken, 0)}%` }} />
        {cutoff > 0 && <span className="axis-kept" style={{ width: `${100 - share(cutoff)}%` }} />}
      </div>
      <ul className="axis-legend">
        <li className="refused">{fill(t('scoring.thresholds.legend.refused'), { minimum: String(minimum) })}</li>
        <li className="taken">
          {cutoff > 0
            ? fill(t('scoring.thresholds.legend.taken'), { minimum: String(minimum), cutoff: String(cutoff) })
            : fill(t('scoring.thresholds.legend.taken.open'), { minimum: String(minimum) })}
        </li>
        {cutoff > 0 && <li className="kept">{fill(t('scoring.thresholds.legend.kept'), { cutoff: String(cutoff) })}</li>}
        <li className="best">{fill(t('scoring.thresholds.best'), { best: String(best) })}</li>
      </ul>
      {cutoff > best && <p className="warning">{t('scoring.thresholds.unreachable')}</p>}
      <div className="threshold-fields">
        {(['minimum', 'cutoff', 'gain'] as const).map(name => (
          <label key={name} className="field">
            <span>{t(`scoring.thresholds.${name}`)}</span>
            <input
              type="number"
              step={1}
              placeholder={name === 'cutoff' ? t('scoring.thresholds.cutoff.none') : ''}
              value={thresholds[name]}
              onChange={event => onChange({ ...thresholds, [name]: event.target.value })}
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
      <span className="tile-label" title={label}>
        {label}
      </span>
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

/**
 * Releases typed by hand, weighed against the profiles as they are being
 * edited, with what is already held: what each profile decides, why, and what
 * sorraa reads in each name. Nothing is searched, grabbed or saved.
 */
export function Simulator({ drafts, names, multiLanguages }: { drafts: QualityProfileDraft[]; names: string[]; multiLanguages: string[] }) {
  const [rows, setRows] = useState<SimulatorRow[]>(EXAMPLES)
  const [heldQuality, setHeldQuality] = useState('')
  const [heldScore, setHeldScore] = useState('')
  const [heldLanguage, setHeldLanguage] = useState('')
  const [originalLanguage, setOriginalLanguage] = useState('')
  const heldId = useId()
  const heldScoreId = useId()
  const heldLanguageId = useId()
  const originalId = useId()
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const releases = simulated(rows)
  // A profile being written may have no name yet; the simulation needs one.
  const profiles = drafts.map(draft => (draft.name.trim() === '' ? { ...draft, name: t('profile.new') } : draft))
  const held = heldLanguages(heldLanguage, multiLanguages)
  const request = {
    profiles,
    releases,
    multiLanguages,
    ...(originalLanguage === '' ? {} : { originalLanguage }),
    ...(heldQuality === '' ? {} : { heldQuality, heldFormatScore: Number(heldScore) || 0, ...(held.length === 0 ? {} : { heldLanguages: held }) }),
  }
  const simulation = useQuery({
    queryKey: ['quality-profile-simulation', request],
    queryFn: () => simulateQualityProfiles(request),
    // A profile with no accepted quality yet decides nothing.
    enabled: releases.length > 0 && drafts.length > 0 && drafts.every(draft => draft.qualities.length > 0),
    placeholderData: keepPreviousData,
  })
  const change = (index: number, patch: Partial<SimulatorRow>) => setRows(rows.map((row, i) => (i === index ? { ...row, ...patch } : row)))
  const nameOf = (id: string | undefined) => qualities.data?.find(quality => quality.id === id)?.name ?? id ?? ''
  const reasons = (decision: Decision) =>
    decision.rejections.map(rejection =>
      fill(t(`reject.${rejection.reason}`), rejectionValues(rejection, nameOf, formatDateTime, reason => t(`pause.${reason}` as MessageKey))),
    )
  const scale = Math.max(1, ...(simulation.data ?? []).flatMap(entry => entry.decisions.map(decision => decision.formatScore)))
  // The answer to a row: the simulation leaves out the rows that name no release.
  const resultOf = (index: number) =>
    rows[index]?.name.trim() === '' ? undefined : simulation.data?.[rows.slice(0, index).filter(row => row.name.trim() !== '').length]

  return (
    <aside className="card-box simulator" aria-label={t('scoring.simulator')}>
      <h3>{t('scoring.simulator')}</h3>
      <p className="meta">{t('scoring.simulator.hint')}</p>
      <div className="sim-held">
        <div className="field">
          <label htmlFor={heldId}>{t('scoring.simulator.held')}</label>
          <select id={heldId} value={heldQuality} onChange={event => setHeldQuality(event.target.value)}>
            <option value="">{t('scoring.simulator.held.none')}</option>
            {qualities.data?.map(quality => (
              <option key={quality.id} value={quality.id}>
                {quality.name}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={heldScoreId}>{t('scoring.simulator.held.score')}</label>
          <input
            id={heldScoreId}
            type="number"
            step={1}
            disabled={heldQuality === ''}
            value={heldScore}
            onChange={event => setHeldScore(event.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor={heldLanguageId}>{t('tester.held.language')}</label>
          <select id={heldLanguageId} value={heldLanguage} disabled={heldQuality === ''} onChange={event => setHeldLanguage(event.target.value)}>
            <option value="">{t('tester.held.language.unknown')}</option>
            {[...LANGUAGES, MULTI].map(code => (
              <option key={code} value={code}>
                {languageName(code)}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={originalId}>{t('tester.original')}</label>
          <select id={originalId} value={originalLanguage} title={t('tester.original.hint')} onChange={event => setOriginalLanguage(event.target.value)}>
            <option value="">{t('tester.held.language.unknown')}</option>
            {LANGUAGES.map(code => (
              <option key={code} value={code}>
                {languageName(code)}
              </option>
            ))}
          </select>
        </div>
      </div>
      <ul className="sim-results">
        {rows.map((row, index) => {
          const entry = resultOf(index)

          return (
            // Rows have no identity of their own: their place is their key.
            <li key={index}>
              <div className="sim-row">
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
                <button
                  type="button"
                  className="ghost"
                  aria-label={`${t('settings.folders.remove')} ${index + 1}`}
                  title={t('settings.folders.remove')}
                  onClick={() => setRows(rows.filter((_, i) => i !== index))}
                >
                  ×
                </button>
              </div>
              <div className="sim-row">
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
              </div>
              {entry?.decisions.map((decision, at) => (
                <div key={at} className={`sim-decision${decision.accepted ? '' : ' refused'}`}>
                  <div className="sim-head">
                    <span>
                      <span className="status" data-verdict={decision.accepted ? 'accepted' : 'rejected'}>
                        {t(decision.accepted ? 'tester.accepted' : 'tester.rejected')}
                      </span>
                      {names.length > 1 && <span className="sim-profile">{names[at]}</span>}
                    </span>
                    <strong>{decision.formatScore}</strong>
                  </div>
                  <p className="meta">
                    {nameOf(decision.quality)}
                    {decision.qualityRank !== undefined &&
                      ` · ${fill(t('tester.rank'), { rank: String(decision.qualityRank), count: String(decision.qualityCount) })}`}
                  </p>
                  <div className="parts" aria-hidden="true">
                    {scoreParts(decision).map((part, i) => (
                      <span key={i} className={`part part-${i % 5}`} style={{ width: `${(Math.max(part.score, 0) / scale) * 100}%` }} />
                    ))}
                  </div>
                  {decision.formats.length > 0 && (
                    <p className="meta">
                      {decision.formats
                        .map(match => `${match.name} ${match.forbidden === true ? t('scoring.forbidden') : (match.score > 0 ? '+' : '') + match.score}`)
                        .join(', ')}
                    </p>
                  )}
                  {decision.language !== undefined && <p className="meta">{t(`tester.language.${decision.language}`)}</p>}
                  {reasons(decision).map((reason, i) => (
                    <p key={i} className="sim-reason">
                      {reason}
                    </p>
                  ))}
                  {decision.accepted && decision.upgrade && <p className="sim-upgrade">{t('scoring.simulator.replaces')}</p>}
                </div>
              ))}
              {entry !== undefined && (
                <details className="sim-facts">
                  <summary>{t('scoring.simulator.reads')}</summary>
                  <dl>
                    {releaseFacts(entry.release).map(([fact, value]) => (
                      <div key={fact}>
                        <dt>{t(`fact.${fact}`)}</dt>
                        <dd>{value}</dd>
                      </div>
                    ))}
                  </dl>
                </details>
              )}
            </li>
          )
        })}
      </ul>
      <p>
        <button type="button" className="quiet" onClick={() => setRows([...rows, { name: '', size: '', freeleech: false, episodes: '' }])}>
          {t('scoring.simulator.add')}
        </button>
      </p>
      <p role="alert" className="error">
        {simulation.isError ? problemText(simulation.error) : ''}
      </p>
    </aside>
  )
}

/** Several profiles side by side: the same scores, the same releases. */
export function ProfilesCompare({ profiles, formats, ladders }: { profiles: QualityProfile[]; formats: CustomFormat[]; ladders: FormatLadder[] }) {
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
    { key: 'formats', name: t('scoring.formats.alone'), formats: kept(standalone(formats)) },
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
