import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import {
  type CustomFormat,
  type FormatLadder,
  type Quality,
  type QualityProfile,
  listCustomFormats,
  listFormatLadders,
  listQualities,
  listQualityProfiles,
  removeQualityProfile,
} from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { languageName } from '../languages'
import { CUSTOM_FORMATS, QUALITY_PROFILES } from '../profiles'
import { FORMAT_LADDERS, formatsUsed } from '../scoring'
import { problemText } from './problem'
import { ProfileEditor } from './ProfileEditor'
import { ProfilesCompare } from './ProfileScoring'
import { PresetsPanel } from './ScoringSetup'

// The query keys stay reachable from here for the screens that already import them.
export { CUSTOM_FORMATS, QUALITY_PROFILES } from '../profiles'

const QUALITIES = ['qualities'] as const

/**
 * The quality profiles: the list, one profile with its scores and its
 * simulator, a new profile, or several compared. What is open is in the
 * address (`?profile=<id>`, `?profile=new`, `?compare`), so that the way back
 * leads to the list.
 */
export function QualityProfilesSection() {
  const [params, setParams] = useSearchParams()
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })
  // The qualities never change while the service runs.
  const qualities = useQuery({ queryKey: QUALITIES, queryFn: listQualities, staleTime: Infinity })
  const formats = useQuery({ queryKey: CUSTOM_FORMATS, queryFn: listCustomFormats })
  const ladders = useQuery({ queryKey: FORMAT_LADDERS, queryFn: listFormatLadders })
  const failure = profiles.error ?? qualities.error ?? formats.error ?? ladders.error
  const opened = params.get('profile')
  const toList = () => setParams({})

  if (profiles.data === undefined || qualities.data === undefined || formats.data === undefined || ladders.data === undefined) {
    return (
      <section aria-labelledby="quality-profiles-title">
        <h2 id="quality-profiles-title">{t('settings.profiles.title')}</h2>
        <p role="alert" className="error">
          {failure === null ? '' : problemText(failure)}
        </p>
      </section>
    )
  }

  const profile = opened === 'new' ? null : profiles.data.find(other => String(other.id) === opened)
  if (opened !== null && profile !== undefined) {
    return (
      <ProfileEditor
        // A fresh editor for each profile opened, and for the profile a new one becomes.
        key={opened}
        profile={profile}
        qualities={qualities.data}
        formats={formats.data}
        ladders={ladders.data}
        onSaved={saved => setParams({ profile: String(saved.id) })}
        onClose={toList}
      />
    )
  }

  if (params.has('compare') && profiles.data.length > 0) {
    return (
      <section aria-labelledby="quality-profiles-compare-title">
        <div className="profile-head">
          <div className="profile-title">
            <button type="button" className="ghost" onClick={toList}>
              ← {t('profile.back')}
            </button>
            <h2 id="quality-profiles-compare-title">{t('profile.compare')}</h2>
          </div>
        </div>
        <p className="meta">{t('profile.compare.hint')}</p>
        <ProfilesCompare profiles={profiles.data} formats={formats.data} ladders={ladders.data} />
      </section>
    )
  }

  return (
    <ProfileList
      profiles={profiles.data}
      qualities={qualities.data}
      formats={formats.data}
      ladders={ladders.data}
      onOpen={id => setParams({ profile: id })}
      onCompare={() => setParams({ compare: '' })}
    />
  )
}

/** The profiles as cards that say what each one does, and the way to make a new one. */
function ProfileList({
  profiles,
  qualities,
  formats,
  ladders,
  onOpen,
  onCompare,
}: {
  profiles: QualityProfile[]
  qualities: readonly Quality[]
  formats: CustomFormat[]
  ladders: FormatLadder[]
  onOpen: (id: string) => void
  onCompare: () => void
}) {
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)
  const remove = useMutation({
    mutationFn: removeQualityProfile,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES }),
  })
  const nameOf = (id: string) => qualities.find(quality => quality.id === id)?.name ?? id

  return (
    <section aria-labelledby="quality-profiles-title">
      <div className="profile-head">
        <div>
          <h2 id="quality-profiles-title">{t('settings.profiles.title')}</h2>
          <p className="meta">{t('settings.profiles.hint')}</p>
        </div>
        <div className="actions">
          <button type="button" className="quiet" disabled={profiles.length === 0} onClick={onCompare}>
            {t('profile.compare')}
          </button>
          <button type="button" disabled={creating} onClick={() => setCreating(true)}>
            {t('settings.profiles.add')}
          </button>
        </div>
      </div>
      <p role="alert" className="error">
        {remove.isError ? problemText(remove.error) : ''}
      </p>
      {profiles.length === 0 && !creating && <p className="empty">{t('settings.profiles.none')}</p>}
      {profiles.length > 0 && (
        <ul className="profile-cards">
          {profiles.map(profile => {
            const used = formatsUsed(profile, ladders, formats)
            const first = profile.qualities[0]
            const last = profile.qualities.at(-1)

            return (
              <li key={profile.id} className="card-box profile-card">
                <div className="profile-card-head">
                  <h3>
                    <Link to={{ search: `?profile=${profile.id}` }}>{profile.name}</Link>
                  </h3>
                  {profile.defaultFor.map(kind => (
                    <span key={kind} className="status" data-state="active">
                      {t(`profile.default.${kind}`)}
                    </span>
                  ))}
                </div>
                <dl className="profile-facts">
                  <div>
                    <dt>{t('settings.profiles.languages')}</dt>
                    <dd>
                      {profile.languages.length === 0 ? t('settings.profiles.languages.any') : profile.languages.map(languageName).join(', ')}
                      {profile.languageRequired && ` · ${t('settings.profiles.languages.required.short')}`}
                    </dd>
                  </div>
                  <div>
                    <dt>{t('settings.profiles.qualities')}</dt>
                    <dd>
                      {first !== undefined &&
                        last !== undefined &&
                        fill(t('profile.card.qualities'), {
                          count: String(profile.qualities.length),
                          first: nameOf(first),
                          last: nameOf(last),
                          cutoff: nameOf(profile.cutoff),
                        })}
                    </dd>
                  </div>
                  <div>
                    <dt>{t('settings.formats.title')}</dt>
                    <dd>
                      {fill(t('profile.card.formats'), { ladders: String(used.ladders), formats: String(used.formats) })}
                      {used.forbidden > 0 && ` · ${fill(t('profile.card.forbidden'), { count: String(used.forbidden) })}`}
                    </dd>
                  </div>
                  <div>
                    <dt>{t('profile.card.scores')}</dt>
                    <dd>
                      {fill(t('profile.card.thresholds'), {
                        minimum: String(profile.minFormatScore),
                        cutoff: profile.formatScoreCutoff === 0 ? t('scoring.thresholds.cutoff.none') : String(profile.formatScoreCutoff),
                        gain: String(profile.minFormatScoreGain),
                      })}
                    </dd>
                  </div>
                  {profile.delayHours > 0 && (
                    <div>
                      <dt>{t('settings.profiles.delay.short')}</dt>
                      <dd>{profile.delayHours} h</dd>
                    </div>
                  )}
                </dl>
                <div className="actions">
                  <button
                    type="button"
                    className="quiet"
                    aria-label={`${t('settings.profiles.edit')} : ${profile.name}`}
                    onClick={() => onOpen(String(profile.id))}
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
                </div>
              </li>
            )
          })}
        </ul>
      )}
      {creating && (
        <div className="card-box score-card new-profile">
          <div className="profile-head">
            <h3>{t('settings.profiles.add')}</h3>
            <button type="button" className="quiet" onClick={() => setCreating(false)}>
              {t('settings.profiles.cancel')}
            </button>
          </div>
          <PresetsPanel onApplied={id => onOpen(String(id))} onEmpty={() => onOpen('new')} />
        </div>
      )}
    </section>
  )
}
