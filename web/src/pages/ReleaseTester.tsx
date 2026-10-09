import { useMutation, useQuery } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import { type Rejection, evaluateRelease, listQualities, listQualityProfiles } from '../api/client'
import { fill, releaseFacts } from '../decision'
import { t } from '../i18n'
import { LANGUAGES, MULTI, languageName } from '../languages'
import { problemText } from './problem'
import { QUALITY_PROFILES } from './QualityProfilesSection'

/** A score with its sign: +50, -1000, 0. */
function signed(score: number): string {
  return score > 0 ? `+${score}` : String(score)
}

/** Shows what a release name says and what a quality profile decides of it. */
export function ReleaseTester() {
  const [name, setName] = useState('')
  const [profileId, setProfileId] = useState<number>()
  const [heldQuality, setHeldQuality] = useState('')
  const [heldLanguage, setHeldLanguage] = useState('')
  const [originalLanguage, setOriginalLanguage] = useState('')
  const nameId = useId()
  const profileFieldId = useId()
  const heldId = useId()
  const heldLanguageId = useId()
  const originalId = useId()
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const evaluate = useMutation({ mutationFn: evaluateRelease })

  // Until one is picked, the first profile of the list.
  const chosen = profileId ?? profiles.data?.[0]?.id
  const nameOf = (id: string | undefined) => qualities.data?.find(quality => quality.id === id)?.name ?? id ?? ''

  function submit(event: FormEvent) {
    event.preventDefault()
    if (chosen === undefined) return
    evaluate.mutate({
      name: name.trim(),
      qualityProfileId: chosen,
      ...(originalLanguage === '' ? {} : { originalLanguage }),
      ...(heldQuality === '' ? {} : { heldQuality, heldLanguages: heldLanguage === '' ? [] : [heldLanguage] }),
    })
  }

  const reasonText = (rejection: Rejection) =>
    fill(t(`reject.${rejection.reason}`), {
      quality: nameOf(rejection.quality),
      cutoff: nameOf(rejection.cutoff),
      score: String(rejection.score ?? ''),
      minimum: String(rejection.minimum ?? ''),
    })

  return (
    <section aria-labelledby="release-tester-title">
      <h2 id="release-tester-title">{t('tester.title')}</h2>
      <p className="meta">{t('tester.hint')}</p>
      <form className="editor" onSubmit={submit}>
        <div className="field">
          <label htmlFor={nameId}>{t('tester.name')}</label>
          <input
            id={nameId}
            type="text"
            required
            maxLength={500}
            spellCheck={false}
            autoComplete="off"
            placeholder="Show.Title.S01E01.1080p.WEB-DL.DDP5.1.H.264-GROUP"
            value={name}
            onChange={event => setName(event.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor={profileFieldId}>{t('media.profile')}</label>
          <select id={profileFieldId} value={chosen ?? ''} onChange={event => setProfileId(Number(event.target.value))}>
            {profiles.data?.map(profile => (
              <option key={profile.id} value={profile.id}>
                {profile.name}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={originalId}>{t('tester.original')}</label>
          <select id={originalId} value={originalLanguage} onChange={event => setOriginalLanguage(event.target.value)}>
            <option value="">{t('tester.held.language.unknown')}</option>
            {LANGUAGES.map(code => (
              <option key={code} value={code}>
                {languageName(code)}
              </option>
            ))}
          </select>
          <span className="meta">{t('tester.original.hint')}</span>
        </div>
        <div className="field">
          <label htmlFor={heldId}>{t('tester.held')}</label>
          <select id={heldId} value={heldQuality} onChange={event => setHeldQuality(event.target.value)}>
            <option value="">{t('tester.held.none')}</option>
            {qualities.data?.map(quality => (
              <option key={quality.id} value={quality.id}>
                {quality.name}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={heldLanguageId}>{t('tester.held.language')}</label>
          <select
            id={heldLanguageId}
            value={heldLanguage}
            disabled={heldQuality === ''}
            onChange={event => setHeldLanguage(event.target.value)}
          >
            <option value="">{t('tester.held.language.unknown')}</option>
            {[...LANGUAGES, MULTI].map(code => (
              <option key={code} value={code}>
                {languageName(code)}
              </option>
            ))}
          </select>
        </div>
        <div className="actions">
          <button type="submit" disabled={name.trim() === '' || chosen === undefined || evaluate.isPending}>
            {t('tester.submit')}
          </button>
        </div>
        <p role="alert" className="error">
          {evaluate.isError ? problemText(evaluate.error) : ''}
        </p>
      </form>
      <div role="status">
        {evaluate.isSuccess && (
          <div className="editor verdict">
            <p>
              <span className="status" data-verdict={evaluate.data.decision.accepted ? 'accepted' : 'rejected'}>
                {t(evaluate.data.decision.accepted ? 'tester.accepted' : 'tester.rejected')}
              </span>{' '}
              <strong>{nameOf(evaluate.data.decision.quality)}</strong>
              {evaluate.data.decision.qualityRank !== undefined && (
                <span className="meta">
                  {' '}
                  {fill(t('tester.rank'), {
                    rank: String(evaluate.data.decision.qualityRank),
                    count: String(evaluate.data.decision.qualityCount),
                  })}
                </span>
              )}
              {evaluate.data.decision.upgrade && <span className="meta"> · {t('tester.upgrade')}</span>}
            </p>
            {evaluate.data.decision.formats.length > 0 && (
              <p className="meta">
                {t('tester.formats')}{' '}
                {evaluate.data.decision.formats.map(format => `${format.name} (${signed(format.score)})`).join(', ')} ={' '}
                <strong>{signed(evaluate.data.decision.formatScore)}</strong>
              </p>
            )}
            {evaluate.data.decision.language !== undefined && (
              <p className="meta">{t(`tester.language.${evaluate.data.decision.language}`)}</p>
            )}
            {evaluate.data.decision.rejections.length > 0 && (
              <ul className="reasons">
                {evaluate.data.decision.rejections.map(rejection => (
                  <li key={rejection.reason}>{reasonText(rejection)}</li>
                ))}
              </ul>
            )}
            <dl>
              {releaseFacts(evaluate.data.release).map(([fact, value]) => (
                <div key={fact}>
                  <dt>{t(`fact.${fact}`)}</dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
          </div>
        )}
      </div>
    </section>
  )
}
