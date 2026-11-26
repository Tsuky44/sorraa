import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import {
  type DownloadProtocol,
  type MediaKind,
  type PackForEpisode,
  type Quality,
  type QualityProfile,
  type QualityProfileDraft,
  addQualityProfile,
  listQualities,
  listCustomFormats,
  listQualityProfiles,
  removeQualityProfile,
  replaceQualityProfile,
} from '../api/client'
import { plural, t } from '../i18n'
import { LANGUAGES, languageName } from '../languages'
import { PACK_FOR_EPISODE, cutoffOf, editorRows, limitRows, limitsFromRows, moveQuality, toggleQuality, wholeNumber } from '../profiles'
import { problemText } from './problem'

/** The query key of the quality profiles, shared by every screen that lists them. */
export const QUALITY_PROFILES = ['quality-profiles'] as const
/** The query key of the custom formats, shared by every screen that lists them. */
export const CUSTOM_FORMATS = ['custom-formats'] as const
const QUALITIES = ['qualities'] as const

const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]

/** What the editor is open on: a new profile, an existing one, or nothing. */
type Editing = { profile: QualityProfile | null } | null

export function QualityProfilesSection() {
  const queryClient = useQueryClient()
  const profiles = useQuery({
    queryKey: QUALITY_PROFILES,
    queryFn: listQualityProfiles,
  })
  // The qualities never change while the service runs.
  const qualities = useQuery({
    queryKey: QUALITIES,
    queryFn: listQualities,
    staleTime: Infinity,
  })
  const [editing, setEditing] = useState<Editing>(null)
  const onSuccess = () => queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES })
  const replace = useMutation({ mutationFn: replaceQualityProfile, onSuccess })
  const remove = useMutation({ mutationFn: removeQualityProfile, onSuccess })
  const failure = profiles.error ?? qualities.error ?? replace.error ?? remove.error

  const nameOf = (id: string) => qualities.data?.find(quality => quality.id === id)?.name ?? id

  function toggleDefault(profile: QualityProfile, kind: MediaKind, on: boolean) {
    const defaultFor = on ? [...profile.defaultFor, kind] : profile.defaultFor.filter(other => other !== kind)
    replace.mutate({
      qualityProfileId: profile.id,
      draft: { ...profile, defaultFor },
    })
  }

  return (
    <section aria-labelledby="quality-profiles-title">
      <h2 id="quality-profiles-title">{t('settings.profiles.title')}</h2>
      <p className="meta">{t('settings.profiles.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {profiles.data?.length === 0 && <p className="empty">{t('settings.profiles.none')}</p>}
      {profiles.data !== undefined && profiles.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.profiles.cutoff')}</th>
                <th scope="col">{t('settings.profiles.languages')}</th>
                <th scope="col">{t('settings.profiles.qualities')}</th>
                <th scope="col">{t('settings.folders.default')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {profiles.data.map(profile => (
                <tr key={profile.id}>
                  <th scope="row">{profile.name}</th>
                  <td>{nameOf(profile.cutoff)}</td>
                  <td>
                    {profile.languages.length === 0
                      ? t('settings.profiles.languages.any')
                      : profile.languages.map(languageName).join(', ')}
                    {profile.languageRequired && <span className="meta"> · {t('settings.profiles.languages.required.short')}</span>}
                    {profile.delayHours > 0 && (
                      <span className="meta"> · {t('settings.profiles.delay.short')} {profile.delayHours} h</span>
                    )}
                  </td>
                  <td className="meta">{profile.qualities.map(nameOf).join(', ')}</td>
                  <td>
                    <span className="checks">
                      {KINDS.map(kind => (
                        <label key={kind}>
                          <input
                            type="checkbox"
                            checked={profile.defaultFor.includes(kind)}
                            disabled={replace.isPending}
                            aria-label={`${profile.name} : ${t(`settings.folders.default.${kind}`)}`}
                            onChange={event => toggleDefault(profile, kind, event.target.checked)}
                          />
                          {t(`library.filter.${kind}`)}
                        </label>
                      ))}
                    </span>
                  </td>
                  <td className="narrow">
                    <span className="actions">
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`${t('settings.profiles.edit')} : ${profile.name}`}
                        onClick={() => setEditing({ profile })}
                      >
                        {t('settings.profiles.edit')}
                      </button>
                      <button
                        type="button"
                        className="quiet"
                        disabled={remove.isPending}
                        aria-label={`${t('settings.folders.remove')} : ${profile.name}`}
                        onClick={() => remove.mutate(profile.id)}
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
          <button type="button" disabled={qualities.data === undefined} onClick={() => setEditing({ profile: null })}>
            {t('settings.profiles.add')}
          </button>
        </p>
      ) : (
        qualities.data !== undefined && (
          <ProfileEditor
            // A fresh editor for each profile opened.
            key={editing.profile?.id ?? 'new'}
            profile={editing.profile}
            qualities={qualities.data}
            onClose={() => setEditing(null)}
          />
        )
      )}
    </section>
  )
}

function ProfileEditor({
  profile,
  qualities,
  onClose,
}: {
  profile: QualityProfile | null
  qualities: readonly Quality[]
  onClose: () => void
}) {
  const [name, setName] = useState(profile?.name ?? '')
  const [accepted, setAccepted] = useState<string[]>(profile?.qualities ?? [])
  const [cutoff, setCutoff] = useState(profile?.cutoff ?? '')
  const [upgradesAllowed, setUpgradesAllowed] = useState(profile?.upgradesAllowed ?? true)
  const [languages, setLanguages] = useState<string[]>(profile?.languages ?? [])
  const [languageRequired, setLanguageRequired] = useState(profile?.languageRequired ?? false)
  // Scores as typed, by format; an empty one means the format is not counted.
  const [scores, setScores] = useState<Record<number, string>>(
    Object.fromEntries((profile?.formatScores ?? []).filter(score => score.forbidden !== true).map(score => [score.formatId, String(score.score)])),
  )
  const [minScore, setMinScore] = useState(String(profile?.minFormatScore ?? 0))
  const minScoreId = useId()
  const seedersId = useId()
  const packId = useId()
  const pauseId = useId()
  const rules = profile?.rules
  const [limits, setLimits] = useState(limitRows(rules?.sizeLimits ?? []))
  const [minSeeders, setMinSeeders] = useState(String(rules?.minSeeders ?? 0))
  const [rejectUndersized, setRejectUndersized] = useState(rules?.rejectUndersized ?? false)
  const [packEpisodes, setPackEpisodes] = useState(String(rules?.packUpgradeMinEpisodes ?? 2))
  const [pauseHours, setPauseHours] = useState(String(rules?.upgradePauseHours ?? 24))
  const [packForEpisode, setPackForEpisode] = useState<PackForEpisode>(rules?.packForEpisode ?? 'after_episodes')
  const [protocol, setProtocol] = useState<DownloadProtocol | ''>(rules?.preferredProtocol ?? '')
  const packForEpisodeId = useId()
  const protocolId = useId()
  const [delayHours, setDelayHours] = useState(String(profile?.delayHours ?? 0))
  const delayId = useId()
  const formats = useQuery({ queryKey: CUSTOM_FORMATS, queryFn: listCustomFormats })
  const nameId = useId()
  const cutoffId = useId()
  const listId = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (draft: QualityProfileDraft) =>
      profile === null ? addQualityProfile(draft) : replaceQualityProfile({ qualityProfileId: profile.id, draft }),
    onSuccess: () => {
      onClose()

      return queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES })
    },
  })

  const nameOf = (id: string) => qualities.find(quality => quality.id === id)?.name ?? id
  const rows = editorRows(
    accepted,
    qualities.map(quality => quality.id),
  )
  const target = cutoffOf(accepted, cutoff)

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate({
      name: name.trim(),
      qualities: accepted,
      cutoff: target,
      upgradesAllowed,
      languages,
      // Without a wanted language there is nothing to wait for.
      languageRequired: languageRequired && languages.length > 0,
      formatScores: (formats.data ?? []).flatMap(format => {
        const score = Number(scores[format.id])
        // What the scores screen forbids stays forbidden unless a score is typed here.
        const forbidden = profile?.formatScores.find(entry => entry.formatId === format.id && entry.forbidden === true)
        if ((scores[format.id] ?? '').trim() === '' || !Number.isInteger(score)) return forbidden === undefined ? [] : [forbidden]

        return [{ formatId: format.id, score }]
      }),
      minFormatScore: Number.isInteger(Number(minScore)) ? Number(minScore) : 0,
      // The cutoff and the gain are set on the scores screen: they are kept as they are.
      formatScoreCutoff: profile?.formatScoreCutoff ?? 0,
      minFormatScoreGain: profile?.minFormatScoreGain ?? 1,
      rules: {
        sizeLimits: limitsFromRows(limits, accepted),
        minSeeders: wholeNumber(minSeeders, 0, 100000, 0),
        rejectUndersized,
        packUpgradeMinEpisodes: wholeNumber(packEpisodes, 1, 500, 2),
        upgradePauseHours: wholeNumber(pauseHours, 0, 2160, 24),
        packForEpisode,
        ...(protocol === '' ? {} : { preferredProtocol: protocol }),
      },
      delayHours: Number.isInteger(Number(delayHours)) ? Math.min(Math.max(Number(delayHours), 0), 720) : 0,
      defaultFor: profile?.defaultFor ?? [],
    })
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.profiles.editing')}>
      <div className="field">
        <label htmlFor={nameId}>{t('settings.profiles.name')}</label>
        <input
          id={nameId}
          type="text"
          required
          maxLength={100}
          autoComplete="off"
          value={name}
          onChange={event => setName(event.target.value)}
        />
      </div>
      <fieldset>
        <legend id={listId}>{t('settings.profiles.qualities')}</legend>
        <p className="meta">{t('settings.profiles.order.hint')}</p>
        <ol className="qualities" aria-labelledby={listId}>
          {rows.map((row, index) => (
            <li key={row.id} data-accepted={row.accepted}>
              <label>
                <input
                  type="checkbox"
                  checked={row.accepted}
                  onChange={event => setAccepted(toggleQuality(accepted, row.id, event.target.checked))}
                />
                {nameOf(row.id)}
              </label>
              {row.accepted && (
                <span className="actions">
                  <button
                    type="button"
                    className="quiet"
                    disabled={index === 0}
                    aria-label={`${t('settings.profiles.up')} : ${nameOf(row.id)}`}
                    onClick={() => setAccepted(moveQuality(accepted, row.id, -1))}
                  >
                    ↑
                  </button>
                  <button
                    type="button"
                    className="quiet"
                    disabled={index === accepted.length - 1}
                    aria-label={`${t('settings.profiles.down')} : ${nameOf(row.id)}`}
                    onClick={() => setAccepted(moveQuality(accepted, row.id, 1))}
                  >
                    ↓
                  </button>
                </span>
              )}
            </li>
          ))}
        </ol>
      </fieldset>
      <div className="field">
        <label htmlFor={cutoffId}>{t('settings.profiles.cutoff')}</label>
        <select
          id={cutoffId}
          value={target}
          disabled={accepted.length === 0}
          onChange={event => setCutoff(event.target.value)}
        >
          {accepted.map(id => (
            <option key={id} value={id}>
              {nameOf(id)}
            </option>
          ))}
        </select>
        <span className="meta">{t('settings.profiles.cutoff.hint')}</span>
      </div>
      <span className="checks">
        <label>
          <input
            type="checkbox"
            checked={upgradesAllowed}
            onChange={event => setUpgradesAllowed(event.target.checked)}
          />
          {t('settings.profiles.upgrades')}
        </label>
      </span>
      <fieldset>
        <legend>{t('settings.profiles.languages')}</legend>
        <p className="meta">{t('settings.profiles.languages.hint')}</p>
        <span className="checks languages">
          {LANGUAGES.map(code => (
            <label key={code}>
              <input
                type="checkbox"
                checked={languages.includes(code)}
                onChange={event =>
                  setLanguages(event.target.checked ? [...languages, code] : languages.filter(other => other !== code))
                }
              />
              {languageName(code)}
            </label>
          ))}
        </span>
        <span className="checks languages">
          <label>
            <input
              type="checkbox"
              checked={languageRequired && languages.length > 0}
              disabled={languages.length === 0}
              onChange={event => setLanguageRequired(event.target.checked)}
            />
            {t('settings.profiles.languages.required')}
          </label>
        </span>
      </fieldset>
      <fieldset>
        <legend>{t('settings.formats.title')}</legend>
        <p className="meta">{t('settings.profiles.scores.hint')}</p>
        {formats.data?.length === 0 && <p className="empty">{t('settings.formats.none')}</p>}
        <ul className="scores">
          {formats.data?.map(format => (
            <li key={format.id}>
              <label>
                <span>{format.name}</span>
                <input
                  type="number"
                  step={1}
                  min={-1000000}
                  max={1000000}
                  placeholder="—"
                  value={scores[format.id] ?? ''}
                  onChange={event => setScores({ ...scores, [format.id]: event.target.value })}
                />
              </label>
            </li>
          ))}
        </ul>
        <div className="field">
          <label htmlFor={minScoreId}>{t('settings.profiles.scores.minimum')}</label>
          <input
            id={minScoreId}
            type="number"
            step={1}
            min={-1000000}
            max={1000000}
            value={minScore}
            onChange={event => setMinScore(event.target.value)}
          />
        </div>
      </fieldset>
      <fieldset>
        <legend>{t('settings.profiles.rules')}</legend>
        <p className="meta">{t('settings.profiles.rules.hint')}</p>
        {accepted.length > 0 && (
          <table>
            <caption className="meta">{t('settings.profiles.rules.size')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.qualities')}</th>
                <th scope="col">{t('settings.profiles.rules.min')}</th>
                <th scope="col">{t('settings.profiles.rules.max')}</th>
                <th scope="col">{t('settings.profiles.rules.preferred')}</th>
              </tr>
            </thead>
            <tbody>
              {accepted.map(id => (
                <tr key={id}>
                  <th scope="row">{nameOf(id)}</th>
                  {(['min', 'max', 'preferred'] as const).map(bound => (
                    <td key={bound}>
                      <input
                        type="number"
                        step="any"
                        min={0}
                        max={100000}
                        placeholder="—"
                        aria-label={`${nameOf(id)} : ${t(`settings.profiles.rules.${bound}`)}`}
                        value={limits[id]?.[bound] ?? ''}
                        onChange={event =>
                          setLimits({ ...limits, [id]: { min: '', max: '', ...limits[id], [bound]: event.target.value } })
                        }
                      />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <span className="checks">
          <label>
            <input type="checkbox" checked={rejectUndersized} onChange={event => setRejectUndersized(event.target.checked)} />
            {t('settings.profiles.rules.undersized')}
          </label>
        </span>
        <div className="field">
          <label htmlFor={seedersId}>{t('settings.profiles.rules.seeders')}</label>
          <input id={seedersId} type="number" step={1} min={0} max={100000} value={minSeeders} onChange={event => setMinSeeders(event.target.value)} />
        </div>
        <div className="field">
          <label htmlFor={packId}>{t('settings.profiles.rules.pack')}</label>
          <input id={packId} type="number" step={1} min={1} max={500} value={packEpisodes} onChange={event => setPackEpisodes(event.target.value)} />
        </div>
        <div className="field">
          <label htmlFor={pauseId}>{t('settings.profiles.rules.pause')}</label>
          <input id={pauseId} type="number" step={1} min={0} max={2160} value={pauseHours} onChange={event => setPauseHours(event.target.value)} />
        </div>
        <div className="field">
          <label htmlFor={packForEpisodeId}>{t('settings.profiles.rules.packForEpisode')}</label>
          <select id={packForEpisodeId} value={packForEpisode} onChange={event => setPackForEpisode(event.target.value as PackForEpisode)}>
            {PACK_FOR_EPISODE.map(rule => (
              <option key={rule} value={rule}>
                {t(`settings.profiles.rules.packForEpisode.${rule}`)}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={protocolId}>{t('settings.profiles.rules.protocol')}</label>
          <select id={protocolId} value={protocol} onChange={event => setProtocol(event.target.value as DownloadProtocol | '')}>
            <option value="">{t('settings.profiles.rules.protocol.none')}</option>
            <option value="torrent">{t('settings.profiles.rules.protocol.torrent')}</option>
            <option value="usenet">{t('settings.profiles.rules.protocol.usenet')}</option>
          </select>
        </div>
      </fieldset>
      <div className="field">
        <label htmlFor={delayId}>{t('settings.profiles.delay')}</label>
        <input
          id={delayId}
          type="number"
          step={1}
          min={0}
          max={720}
          value={delayHours}
          onChange={event => setDelayHours(event.target.value)}
        />
        <p className="meta">{t('settings.profiles.delay.hint')}</p>
      </div>
      <p className="meta">
        {accepted.length} {plural(accepted.length, 'settings.profiles.count')}
      </p>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={name.trim() === '' || accepted.length === 0 || save.isPending}>
          {t('settings.profiles.save')}
        </button>
        <button type="button" className="quiet" onClick={onClose}>
          {t('settings.profiles.cancel')}
        </button>
      </div>
    </form>
  )
}
