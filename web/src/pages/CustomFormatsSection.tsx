import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import {
  type Condition,
  type CustomFormat,
  type CustomFormatDraft,
  addCustomFormat,
  listCustomFormats,
  removeCustomFormat,
  replaceCustomFormat,
} from '../api/client'
import { t } from '../i18n'
import { problemText } from './problem'
import { CUSTOM_FORMATS, QUALITY_PROFILES } from './QualityProfilesSection'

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
  'streaming_service',
  'bit_depth',
  'release_type',
  'french_variant',
] as const satisfies readonly Condition['kind'][]

/** What the editor is open on: a new format, an existing one, or nothing. */
type Editing = { format: CustomFormat | null } | null

/** One condition as a sentence: "Codec vidéo : h265", "pas Groupe : evo". */
function conditionText(condition: Condition): string {
  const text = `${t(`condition.${condition.kind}`)} : ${condition.value}`

  return condition.negate === true ? `${t('settings.formats.not')} ${text}` : text
}

export function CustomFormatsSection() {
  const queryClient = useQueryClient()
  const formats = useQuery({ queryKey: CUSTOM_FORMATS, queryFn: listCustomFormats })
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

  return (
    <section aria-labelledby="custom-formats-title">
      <h2 id="custom-formats-title">{t('settings.formats.title')}</h2>
      <p className="meta">{t('settings.formats.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {formats.data?.length === 0 && <p className="empty">{t('settings.formats.none')}</p>}
      {formats.data !== undefined && formats.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.formats.conditions')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.profiles.edit')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {formats.data.map(format => (
                <tr key={format.id}>
                  <th scope="row">{format.name}</th>
                  <td className="meta">{format.conditions.map(conditionText).join(' ; ')}</td>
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

function FormatEditor({ format, onClose }: { format: CustomFormat | null; onClose: () => void }) {
  const [name, setName] = useState(format?.name ?? '')
  const [conditions, setConditions] = useState<Condition[]>(format?.conditions ?? [EMPTY])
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

  const change = (index: number, patch: Partial<Condition>) =>
    setConditions(conditions.map((condition, i) => (i === index ? { ...condition, ...patch } : condition)))
  const complete = name.trim() !== '' && conditions.length > 0 && conditions.every(condition => condition.value.trim() !== '')

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate({ name: name.trim(), conditions })
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.formats.editing')}>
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
        <legend>{t('settings.formats.conditions')}</legend>
        <p className="meta">{t('settings.formats.conditions.hint')}</p>
        <ul className="conditions">
          {conditions.map((condition, index) => (
            // Conditions have no identity of their own: their place is their key.
            <li key={index}>
              <select
                value={condition.kind}
                aria-label={`${t('settings.formats.kind')} ${index + 1}`}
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
                aria-label={`${t('settings.formats.value')} ${index + 1}`}
                placeholder={t(`condition.${condition.kind}.example`)}
                value={condition.value}
                onChange={event => change(index, { value: event.target.value })}
              />
              <label>
                <input
                  type="checkbox"
                  checked={condition.negate === true}
                  onChange={event => change(index, { negate: event.target.checked })}
                />
                {t('settings.formats.negate')}
              </label>
              <button
                type="button"
                className="quiet"
                disabled={conditions.length === 1}
                aria-label={`${t('settings.folders.remove')} : ${t('settings.formats.kind')} ${index + 1}`}
                onClick={() => setConditions(conditions.filter((_, i) => i !== index))}
              >
                {t('settings.folders.remove')}
              </button>
            </li>
          ))}
        </ul>
        <p>
          <button type="button" className="quiet" onClick={() => setConditions([...conditions, EMPTY])}>
            {t('settings.formats.condition.add')}
          </button>
        </p>
      </fieldset>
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
