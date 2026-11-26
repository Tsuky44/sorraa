import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type CSSProperties, useState } from 'react'

import {
  type CustomFormatDraft,
  type FormatImportPreview,
  type FormatLadderDraft,
  type MediaKind,
  type PresetFormat,
  type QualityProfilePreset,
  addCustomFormat,
  addFormatLadder,
  applyQualityProfilePreset,
  listQualities,
  listQualityProfilePresets,
  previewFormatImport,
} from '../api/client'
import { fill } from '../decision'
import { lookup, t } from '../i18n'
import { languageName } from '../languages'
import { FORMAT_LADDERS } from '../scoring'
import { conditionText } from '../conditions'
import { CUSTOM_FORMATS, QUALITY_PROFILES } from '../profiles'
import { problemText } from './problem'

const KINDS = ['series', 'movie'] as const satisfies readonly MediaKind[]

/** The name and the description of a preset, in the language of the interface when it has them. */
function presetText(preset: QualityProfilePreset): { name: string; description: string } {
  return {
    name: lookup(`preset.${preset.id}.name`) ?? preset.name,
    description: lookup(`preset.${preset.id}.description`) ?? preset.description,
  }
}

/** What a new profile starts from: a preset, by its identifier, or nothing. */
const EMPTY = 'empty'

/** The quality profiles shipped with sorraa, and the empty one: pick one, see what it says, make a profile of it. */
export function PresetsPanel({ onApplied, onEmpty }: { onApplied: (profileId: number) => void; onEmpty: () => void }) {
  const queryClient = useQueryClient()
  const presets = useQuery({ queryKey: ['quality-profile-presets'], queryFn: listQualityProfilePresets, staleTime: Infinity })
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const [pickedId, setPickedId] = useState<string | null>(null)
  // What the user typed over the name and the kinds of the picked preset.
  const [name, setName] = useState<string | null>(null)
  const [kinds, setKinds] = useState<MediaKind[] | null>(null)
  const picked = pickedId === EMPTY ? undefined : (presets.data?.find(preset => preset.id === pickedId) ?? presets.data?.[0])
  const apply = useMutation({
    mutationFn: applyQualityProfilePreset,
    onSuccess: async applied => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: QUALITY_PROFILES }),
        queryClient.invalidateQueries({ queryKey: CUSTOM_FORMATS }),
        queryClient.invalidateQueries({ queryKey: FORMAT_LADDERS }),
      ])
      onApplied(applied.profile.id)
    },
  })
  const nameOf = (id: string) => qualities.data?.find(quality => quality.id === id)?.name ?? id

  if (presets.isError) {
    return (
      <p role="alert" className="error">
        {problemText(presets.error)}
      </p>
    )
  }
  if (presets.data === undefined) return null

  const cards = (
    <div className="presets">
      {presets.data.map(preset => (
        <button
          key={preset.id}
          type="button"
          className="preset-card"
          aria-pressed={preset.id === picked?.id}
          onClick={() => {
            setPickedId(preset.id)
            setName(null)
            setKinds(null)
          }}
        >
          <strong>{presetText(preset).name}</strong>
          <span>{presetText(preset).description}</span>
          <span className="meta">
            {fill(t('scoring.presets.content'), {
              qualities: String(preset.qualities.length),
              ladders: String(preset.ladders.length),
              formats: String(preset.formats.length),
            })}
          </span>
        </button>
      ))}
      <button type="button" className="preset-card" aria-pressed={pickedId === EMPTY} onClick={() => setPickedId(EMPTY)}>
        <strong>{t('scoring.presets.empty')}</strong>
        <span>{t('scoring.presets.empty.description')}</span>
      </button>
    </div>
  )

  if (picked === undefined) {
    return (
      <div className="preset-setup">
        <p className="meta">{t('scoring.presets.hint')}</p>
        {cards}
        <div className="actions">
          <button type="button" onClick={onEmpty}>
            {t('scoring.presets.empty.open')}
          </button>
        </div>
      </div>
    )
  }

  const text = presetText(picked)
  const profileName = name ?? text.name
  const defaultFor = kinds ?? picked.defaultFor

  return (
    <div className="preset-setup">
      <p className="meta">{t('scoring.presets.hint')}</p>
      {cards}
      <div className="preset-detail">
        <div className="threshold-fields">
          <label className="field">
            <span>{t('settings.profiles.name')}</span>
            <input type="text" maxLength={100} value={profileName} onChange={event => setName(event.target.value)} />
          </label>
          <fieldset className="plain">
            <legend>{t('scoring.default_for')}</legend>
            <span className="checks">
              {KINDS.map(kind => (
                <label key={kind}>
                  <input
                    type="checkbox"
                    checked={defaultFor.includes(kind)}
                    onChange={event => setKinds(event.target.checked ? [...defaultFor, kind] : defaultFor.filter(other => other !== kind))}
                  />
                  {t(`library.filter.${kind}`)}
                </label>
              ))}
            </span>
          </fieldset>
        </div>

        <dl className="score-facts">
          <div>
            <dt>{t('scoring.thresholds.minimum')}</dt>
            <dd>{picked.minFormatScore}</dd>
          </div>
          <div>
            <dt>{t('scoring.thresholds.cutoff')}</dt>
            <dd>{picked.formatScoreCutoff === 0 ? t('scoring.thresholds.cutoff.none') : picked.formatScoreCutoff}</dd>
          </div>
          <div>
            <dt>{t('scoring.thresholds.gain')}</dt>
            <dd>{picked.minFormatScoreGain}</dd>
          </div>
          <div>
            <dt>{t('settings.profiles.cutoff')}</dt>
            <dd>{nameOf(picked.cutoff)}</dd>
          </div>
          <div>
            <dt>{t('settings.profiles.languages')}</dt>
            <dd>
              {picked.languages.length === 0 ? t('settings.profiles.languages.any') : picked.languages.map(languageName).join(', ')}
              {picked.languageRequired && ` · ${t('settings.profiles.languages.required.short')}`}
            </dd>
          </div>
        </dl>

        {picked.ladders.map(ladder => (
          <div key={ladder.name}>
            <h3>
              {ladder.name} <span className="meta">{t(ladder.perEpisode ? 'scoring.ladder.per_episode' : 'scoring.ladder.hint')}</span>
            </h3>
            <PresetStrip formats={ladder.tiers} />
          </div>
        ))}
        {picked.formats.length > 0 && (
          <div>
            <h3>{t('scoring.formats.alone')}</h3>
            <PresetStrip formats={picked.formats} />
          </div>
        )}
        <div>
          <h3>{t('settings.profiles.qualities')}</h3>
          <p>{picked.qualities.map(nameOf).join(', ')}</p>
        </div>

        <p className="meta">{t('scoring.presets.copy')}</p>
        <p role="alert" className="error">
          {apply.isError ? problemText(apply.error) : ''}
        </p>
        <div className="actions">
          <button
            type="button"
            disabled={apply.isPending || profileName.trim() === ''}
            onClick={() => apply.mutate({ presetId: picked.id, name: profileName.trim(), defaultFor })}
          >
            {t('scoring.presets.apply')}
          </button>
        </div>
      </div>
    </div>
  )
}

/** The formats of a preset as tiles: what each one tests and what the preset makes of it. */
function PresetStrip({ formats }: { formats: PresetFormat[] }) {
  const top = Math.max(1, ...formats.map(format => format.score ?? 0))

  return (
    <div className="tiles">
      {formats.map(format => (
        <span
          key={format.name}
          className={`tile${format.forbidden ? ' forbidden' : ''}`}
          style={{ '--strength': Math.max(format.score ?? 0, 0) / top } as CSSProperties}
          title={format.conditions.map(conditionText).join(' ; ')}
        >
          <span className="tile-label">{format.name}</span>
          <strong>{format.forbidden ? t('scoring.forbidden') : (format.score ?? t('scoring.ignored'))}</strong>
        </span>
      ))}
    </div>
  )
}

/** What is done with a ladder the import proposes. */
type LadderChoice = 'ladder' | 'formats' | 'skip'

/** Custom formats exported by Sonarr or Radarr: read them, review what they become, create it. */
export function FormatImportPanel() {
  const queryClient = useQueryClient()
  const [text, setText] = useState('')
  const [skipped, setSkipped] = useState<string[]>([])
  const [choices, setChoices] = useState<Record<string, LadderChoice>>({})
  const [perEpisode, setPerEpisode] = useState<string[]>([])
  const preview = useMutation({
    mutationFn: previewFormatImport,
    onSuccess: () => {
      setSkipped([])
      setChoices({})
      setPerEpisode([])
    },
  })
  const create = useMutation({
    mutationFn: async (read: FormatImportPreview) => {
      const failed: string[] = []
      const attempt = async (name: string, action: () => Promise<unknown>) => {
        try {
          await action()
        } catch (error) {
          failed.push(`${name} : ${problemText(error)}`)
        }
      }
      const formats: CustomFormatDraft[] = read.formats.filter(format => !skipped.includes(format.name))
      for (const ladder of read.ladders) {
        const choice = choices[ladder.name] ?? 'ladder'
        if (choice === 'ladder') {
          const draft: FormatLadderDraft = { ...ladder, perEpisode: perEpisode.includes(ladder.name) }
          await attempt(ladder.name, () => addFormatLadder(draft))
        }
        if (choice === 'formats') formats.push(...ladder.tiers)
      }
      for (const format of formats) {
        await attempt(format.name, () => addCustomFormat(format))
      }

      return failed
    },
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: CUSTOM_FORMATS }),
        queryClient.invalidateQueries({ queryKey: FORMAT_LADDERS }),
      ]),
  })
  const read = preview.data

  return (
    <div className="scoring">
      <div className="presets card-box score-card">
        <label className="field">
          <span>{t('scoring.import.text')}</span>
          <textarea
            rows={16}
            spellCheck={false}
            value={text}
            onChange={event => setText(event.target.value)}
            placeholder={'{ "name": "…", "specifications": [ … ] }'}
          />
          <span className="meta">{t('scoring.import.hint')}</span>
        </label>
        <p role="alert" className="error">
          {preview.isError ? problemText(preview.error) : ''}
        </p>
        <div className="actions">
          <button type="button" disabled={text.trim() === '' || preview.isPending} onClick={() => preview.mutate(text)}>
            {t('scoring.import.read')}
          </button>
        </div>
      </div>

      {read !== undefined && (
        <div className="scoring-main card-box score-card">
          <h3>{t('scoring.import.preview')}</h3>
          {read.warnings.length > 0 && (
            <ul className="import-warnings">
              {read.warnings.map((warning, index) => (
                <li key={index}>
                  <strong>{warning.format}</strong> : {t(`scoring.import.warning.${warning.code}`)} <span className="meta">{warning.detail}</span>
                </li>
              ))}
            </ul>
          )}
          {read.ladders.map(ladder => (
            <div key={ladder.name} className="import-item">
              <div className="search">
                <strong>
                  {t('scoring.import.ladder')} : {ladder.name}
                </strong>
                <select
                  aria-label={`${t('scoring.import.choice')} : ${ladder.name}`}
                  value={choices[ladder.name] ?? 'ladder'}
                  onChange={event => setChoices({ ...choices, [ladder.name]: event.target.value as LadderChoice })}
                >
                  <option value="ladder">{t('scoring.import.choice.ladder')}</option>
                  <option value="formats">{t('scoring.import.choice.formats')}</option>
                  <option value="skip">{t('scoring.import.choice.skip')}</option>
                </select>
                <label>
                  <input
                    type="checkbox"
                    checked={perEpisode.includes(ladder.name)}
                    onChange={event =>
                      setPerEpisode(event.target.checked ? [...perEpisode, ladder.name] : perEpisode.filter(name => name !== ladder.name))
                    }
                  />
                  {t('settings.ladders.per_episode')}
                </label>
              </div>
              <p className="meta">{ladder.tiers.map(tier => `${tier.name} (${tier.conditions.map(conditionText).join(' ; ')})`).join(' → ')}</p>
            </div>
          ))}
          {read.formats.map(format => (
            <div key={format.name} className="import-item">
              <label>
                <input
                  type="checkbox"
                  checked={!skipped.includes(format.name)}
                  onChange={event => setSkipped(event.target.checked ? skipped.filter(name => name !== format.name) : [...skipped, format.name])}
                />
                <strong>{format.name}</strong>
              </label>
              <p className="meta">{format.conditions.map(conditionText).join(' ; ')}</p>
            </div>
          ))}
          <p className="meta">{t('scoring.import.scores')}</p>
          <div className="actions">
            <button type="button" disabled={create.isPending} onClick={() => create.mutate(read)}>
              {t('scoring.import.create')}
            </button>
          </div>
          {create.isSuccess && create.data.length === 0 && <p className="sim-upgrade">{t('scoring.import.done')}</p>}
          {create.isSuccess && create.data.length > 0 && (
            <ul className="import-warnings">
              {create.data.map(failure => (
                <li key={failure}>{failure}</li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}
