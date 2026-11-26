import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'
import { Link } from 'react-router'

import {
  type CustomFormat,
  type DownloadProtocol,
  type FormatLadder,
  type MediaKind,
  type PackForEpisode,
  type Quality,
  type QualityProfile,
  type QualityProfileDraft,
  addQualityProfile,
  replaceQualityProfile,
} from '../api/client'
import { fill } from '../decision'
import { plural, t } from '../i18n'
import { LANGUAGES, languageName } from '../languages'
import {
  PACK_FOR_EPISODE,
  type ProfileEdit,
  QUALITY_PROFILES,
  moveQuality,
  profileDraftOf,
  profileEditOf,
  sameDraft,
  toggleQuality,
} from '../profiles'
import { bestScore } from '../scoring'
import { problemText } from './problem'
import { ScoreGroups, Simulator, ThresholdsCard } from './ProfileScoring'

const KINDS = ['series', 'movie'] as const satisfies readonly MediaKind[]

/**
 * One quality profile, edited in one place and saved at once (ADR 0038): its
 * parts in the order the engine weighs them, and the simulator beside them,
 * which weighs releases against the profile as it is typed.
 */
export function ProfileEditor({
  profile,
  qualities,
  formats,
  ladders,
  onSaved,
  onClose,
}: {
  profile: QualityProfile | null
  qualities: readonly Quality[]
  formats: CustomFormat[]
  ladders: FormatLadder[]
  onSaved: (profile: QualityProfile) => void
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [edit, setEdit] = useState<ProfileEdit>(() => profileEditOf(profile))
  const nameId = useId()
  const save = useMutation({
    mutationFn: (draft: QualityProfileDraft) =>
      profile === null ? addQualityProfile(draft) : replaceQualityProfile({ qualityProfileId: profile.id, draft }),
    onSuccess: async saved => {
      await queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES })
      onSaved(saved)
    },
  })
  const draft = profileDraftOf(edit, profile)
  // Against what is stored now, so that a save leaves nothing to save.
  const dirty = profile === null || !sameDraft(draft, profileDraftOf(profileEditOf(profile), profile))
  const set = (patch: Partial<ProfileEdit>) => setEdit(current => ({ ...current, ...patch }))
  const nameOf = (id: string) => qualities.find(quality => quality.id === id)?.name ?? id
  const titleId = useId()
  const formId = useId()

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(draft)
  }

  return (
    <section aria-labelledby={titleId} className="profile-editor">
      <div className="profile-head">
        <div className="profile-title">
          <button type="button" className="ghost" onClick={onClose}>
            ← {t('profile.back')}
          </button>
          <h2 id={titleId}>{profile?.name ?? t('profile.new')}</h2>
        </div>
        <div className="actions">
          {dirty && profile !== null && <span className="meta">{t('scoring.unsaved')}</span>}
          <button
            type="button"
            className="quiet"
            disabled={profile !== null && !dirty}
            onClick={() => (profile === null ? onClose() : setEdit(profileEditOf(profile)))}
          >
            {t('settings.profiles.cancel')}
          </button>
          <button type="submit" form={formId} disabled={!dirty || draft.name === '' || draft.qualities.length === 0 || save.isPending}>
            {t('settings.profiles.save')}
          </button>
        </div>
      </div>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>

      <div className="scoring">
        {/* The simulator stays out of the form: Enter in one of its fields does not save the profile. */}
        <form id={formId} className="scoring-main" onSubmit={submit} aria-label={t('settings.profiles.editing')}>
          <div className="profile-identity">
            <div className="field">
              <label htmlFor={nameId}>{t('settings.profiles.name')}</label>
              <input
                id={nameId}
                type="text"
                required
                maxLength={100}
                autoComplete="off"
                value={edit.name}
                onChange={event => set({ name: event.target.value })}
              />
            </div>
            <fieldset className="plain">
              <legend>{t('scoring.default_for')}</legend>
              <span className="checks">
                {KINDS.map(kind => (
                  <label key={kind}>
                    <input
                      type="checkbox"
                      checked={edit.defaultFor.includes(kind)}
                      onChange={event =>
                        set({ defaultFor: event.target.checked ? [...edit.defaultFor, kind] : edit.defaultFor.filter(other => other !== kind) })
                      }
                    />
                    {t(`library.filter.${kind}`)}
                  </label>
                ))}
              </span>
              <span className="meta">{t('scoring.default_for.hint')}</span>
            </fieldset>
          </div>

          <HowItChooses draft={draft} nameOf={nameOf} />

          <LanguagePart edit={edit} set={set} />
          <QualityPart edit={edit} set={set} qualities={qualities} nameOf={nameOf} />

          <fieldset className="profile-part">
            <legend>
              <span className="part-number">3</span>
              {t('profile.part.formats')} <span className="meta">{t('profile.part.formats.hint')}</span>
            </legend>
            <p className="meta">{t('profile.part.formats.why')}</p>
            <ScoreGroups
              formats={formats}
              ladders={ladders}
              effects={edit.effects}
              onChange={(id, effect) => setEdit(current => ({ ...current, effects: { ...current.effects, [id]: effect } }))}
            />
            <ThresholdsCard
              thresholds={edit.thresholds}
              onChange={thresholds => set({ thresholds })}
              best={bestScore(ladders, formats, edit.effects)}
            />
            <p className="meta">
              {t('profile.part.formats.define')} <Link to="/settings/formats">{t('settings.formats.title')}</Link>
            </p>
          </fieldset>

          <RulesPart edit={edit} set={set} nameOf={nameOf} />
          <DelayPart edit={edit} set={set} />
        </form>
        <Simulator drafts={[draft]} names={[draft.name]} multiLanguages={draft.languages ?? []} />
      </div>
    </section>
  )
}

/** The profile in four sentences, with its own values: the order in which it weighs a release. */
function HowItChooses({ draft, nameOf }: { draft: QualityProfileDraft; nameOf: (id: string) => string }) {
  const languages = draft.languages ?? []
  const language =
    languages.length === 0
      ? t('profile.how.language.any')
      : fill(t(draft.languageRequired === true ? 'profile.how.language.required' : 'profile.how.language.preferred'), {
          languages: languages.map(languageName).join(', '),
        })
  let quality = t('profile.how.quality.none')
  if (draft.qualities.length > 0) {
    quality = draft.upgradesAllowed ? fill(t('profile.how.quality'), { cutoff: nameOf(draft.cutoff ?? '') }) : t('profile.how.quality.kept')
  }
  const values = {
    minimum: String(draft.minFormatScore ?? 0),
    cutoff: String(draft.formatScoreCutoff ?? 0),
    gain: String(draft.minFormatScoreGain ?? 1),
  }
  const score = fill(t((draft.formatScoreCutoff ?? 0) > 0 ? 'profile.how.score' : 'profile.how.score.open'), values)

  return (
    <div className="profile-how">
      <h3>{t('profile.how')}</h3>
      <ol>
        <li>
          <strong>{t('profile.how.language.title')}</strong> {language}
        </li>
        <li>
          <strong>{t('profile.how.quality.title')}</strong> {quality}
        </li>
        <li>
          <strong>{t('profile.how.score.title')}</strong> {score}
        </li>
        <li>
          <strong>{t('profile.how.rest.title')}</strong> {t('profile.how.rest')}
        </li>
      </ol>
    </div>
  )
}

type PartProps = { edit: ProfileEdit; set: (patch: Partial<ProfileEdit>) => void }

function LanguagePart({ edit, set }: PartProps) {
  return (
    <fieldset className="profile-part">
      <legend>
        <span className="part-number">1</span>
        {t('settings.profiles.languages')} <span className="meta">{t('profile.part.language.hint')}</span>
      </legend>
      <p className="meta">{t('settings.profiles.languages.hint')}</p>
      <span className="checks languages">
        {LANGUAGES.map(code => (
          <label key={code}>
            <input
              type="checkbox"
              checked={edit.languages.includes(code)}
              onChange={event =>
                set({ languages: event.target.checked ? [...edit.languages, code] : edit.languages.filter(other => other !== code) })
              }
            />
            {languageName(code)}
          </label>
        ))}
      </span>
      <span className="checks">
        <label>
          <input
            type="checkbox"
            checked={edit.languageRequired && edit.languages.length > 0}
            disabled={edit.languages.length === 0}
            onChange={event => set({ languageRequired: event.target.checked })}
          />
          {t('settings.profiles.languages.required')}
        </label>
      </span>
    </fieldset>
  )
}

function QualityPart({
  edit,
  set,
  qualities,
  nameOf,
}: PartProps & { qualities: readonly Quality[]; nameOf: (id: string) => string }) {
  const cutoffId = useId()
  const accepted = edit.qualities
  const others = qualities.filter(quality => !accepted.includes(quality.id))
  const target = accepted.includes(edit.cutoff) ? edit.cutoff : (accepted[0] ?? '')

  return (
    <fieldset className="profile-part">
      <legend>
        <span className="part-number">2</span>
        {t('settings.profiles.qualities')} <span className="meta">{t('settings.profiles.order.hint')}</span>
      </legend>
      {accepted.length === 0 && <p className="meta">{t('profile.part.quality.none')}</p>}
      {accepted.length > 0 && (
        <ol className="qualities" aria-label={t('settings.profiles.qualities')}>
          {accepted.map((id, index) => (
            <li key={id} data-accepted="true">
              <label>
                <input type="checkbox" checked onChange={() => set({ qualities: toggleQuality(accepted, id, false) })} />
                {nameOf(id)}
              </label>
              <span className="actions">
                {id === target && <span className="quality-target">{t('settings.profiles.cutoff')}</span>}
                <button
                  type="button"
                  className="quiet"
                  disabled={index === 0}
                  aria-label={`${t('settings.profiles.up')} : ${nameOf(id)}`}
                  onClick={() => set({ qualities: moveQuality(accepted, id, -1) })}
                >
                  ↑
                </button>
                <button
                  type="button"
                  className="quiet"
                  disabled={index === accepted.length - 1}
                  aria-label={`${t('settings.profiles.down')} : ${nameOf(id)}`}
                  onClick={() => set({ qualities: moveQuality(accepted, id, 1) })}
                >
                  ↓
                </button>
              </span>
            </li>
          ))}
        </ol>
      )}
      {others.length > 0 && (
        <details className="profile-fold" open={accepted.length === 0}>
          <summary>
            {others.length} {plural(others.length, 'profile.part.quality.others')}
          </summary>
          <ul className="qualities">
            {others.map(quality => (
              <li key={quality.id} data-accepted="false">
                <label>
                  <input type="checkbox" checked={false} onChange={() => set({ qualities: toggleQuality(accepted, quality.id, true) })} />
                  {quality.name}
                </label>
              </li>
            ))}
          </ul>
        </details>
      )}
      <div className="field">
        <label htmlFor={cutoffId}>{t('settings.profiles.cutoff')}</label>
        <select id={cutoffId} value={target} disabled={accepted.length === 0} onChange={event => set({ cutoff: event.target.value })}>
          {accepted.map(id => (
            <option key={id} value={id}>
              {nameOf(id)}
            </option>
          ))}
        </select>
      </div>
      <span className="checks">
        <label>
          <input type="checkbox" checked={edit.upgradesAllowed} onChange={event => set({ upgradesAllowed: event.target.checked })} />
          {t('settings.profiles.upgrades')}
        </label>
      </span>
      <p className="meta">{t('profile.part.quality.why')}</p>
    </fieldset>
  )
}

function RulesPart({ edit, set, nameOf }: PartProps & { nameOf: (id: string) => string }) {
  const seedersId = useId()
  const packId = useId()
  const pauseId = useId()
  const packForEpisodeId = useId()
  const protocolId = useId()
  const limited = Object.values(edit.limits).filter(row => [row.min, row.max, row.preferred ?? ''].some(value => value.trim() !== '')).length
  const summary = [
    limited === 0 ? t('profile.part.rules.limits.none') : fill(t('profile.part.rules.limits'), { count: String(limited) }),
    fill(t('profile.part.rules.seeders'), { count: edit.minSeeders }),
    fill(t('profile.part.rules.pause'), { hours: edit.pauseHours }),
    t(`settings.profiles.rules.packForEpisode.${edit.packForEpisode}`),
    edit.protocol === '' ? t('profile.part.rules.protocol.none') : t(`settings.profiles.rules.protocol.${edit.protocol}`),
  ].join(' · ')

  return (
    <fieldset className="profile-part">
      <legend>
        <span className="part-number">4</span>
        {t('profile.part.rules')} <span className="meta">{t('profile.part.rules.hint')}</span>
      </legend>
      <details className="profile-fold">
        <summary>{summary}</summary>
        <div className="profile-fold-body">
          <p className="meta">{t('profile.part.rules.why')}</p>
          <p className="meta">{t('settings.profiles.rules.hint')}</p>
          {edit.qualities.length > 0 && (
            <div className="table-wrap">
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
                  {edit.qualities.map(id => (
                    <tr key={id}>
                      <th scope="row">{nameOf(id)}</th>
                      {(['min', 'max', 'preferred'] as const).map(bound => (
                        <td key={bound}>
                          <input
                            type="number"
                            step="any"
                            min={0}
                            max={100000}
                            className="sim-size"
                            aria-label={`${nameOf(id)} : ${t(`settings.profiles.rules.${bound}`)}`}
                            value={edit.limits[id]?.[bound] ?? ''}
                            onChange={event =>
                              set({ limits: { ...edit.limits, [id]: { min: '', max: '', ...edit.limits[id], [bound]: event.target.value } } })
                            }
                          />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p className="meta">{t('settings.profiles.rules.preferred.hint')}</p>
          <span className="checks">
            <label>
              <input type="checkbox" checked={edit.rejectUndersized} onChange={event => set({ rejectUndersized: event.target.checked })} />
              {t('settings.profiles.rules.undersized')}
            </label>
          </span>
          <div className="field">
            <label htmlFor={seedersId}>{t('settings.profiles.rules.seeders')}</label>
            <input id={seedersId} type="number" step={1} min={0} max={100000} value={edit.minSeeders} onChange={event => set({ minSeeders: event.target.value })} />
          </div>
          <div className="field">
            <label htmlFor={packId}>{t('settings.profiles.rules.pack')}</label>
            <input id={packId} type="number" step={1} min={1} max={500} value={edit.packEpisodes} onChange={event => set({ packEpisodes: event.target.value })} />
          </div>
          <div className="field">
            <label htmlFor={pauseId}>{t('settings.profiles.rules.pause')}</label>
            <input id={pauseId} type="number" step={1} min={0} max={2160} value={edit.pauseHours} onChange={event => set({ pauseHours: event.target.value })} />
          </div>
          <div className="field">
            <label htmlFor={packForEpisodeId}>{t('settings.profiles.rules.packForEpisode')}</label>
            <select
              id={packForEpisodeId}
              value={edit.packForEpisode}
              onChange={event => set({ packForEpisode: event.target.value as PackForEpisode })}
            >
              {PACK_FOR_EPISODE.map(rule => (
                <option key={rule} value={rule}>
                  {t(`settings.profiles.rules.packForEpisode.${rule}`)}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor={protocolId}>{t('settings.profiles.rules.protocol')}</label>
            <select id={protocolId} value={edit.protocol} onChange={event => set({ protocol: event.target.value as DownloadProtocol | '' })}>
              <option value="">{t('settings.profiles.rules.protocol.none')}</option>
              <option value="torrent">{t('settings.profiles.rules.protocol.torrent')}</option>
              <option value="usenet">{t('settings.profiles.rules.protocol.usenet')}</option>
            </select>
          </div>
        </div>
      </details>
    </fieldset>
  )
}

function DelayPart({ edit, set }: PartProps) {
  const delayId = useId()

  return (
    <fieldset className="profile-part">
      <legend>
        <span className="part-number">5</span>
        {t('settings.profiles.delay')}
      </legend>
      <details className="profile-fold">
        <summary>{fill(t('profile.part.delay.summary'), { hours: edit.delayHours })}</summary>
        <div className="profile-fold-body">
          <div className="field">
            <label htmlFor={delayId}>{t('settings.profiles.delay')}</label>
            <input id={delayId} type="number" step={1} min={0} max={720} value={edit.delayHours} onChange={event => set({ delayHours: event.target.value })} />
          </div>
          <p className="meta">{t('settings.profiles.delay.hint')}</p>
        </div>
      </details>
    </fieldset>
  )
}
