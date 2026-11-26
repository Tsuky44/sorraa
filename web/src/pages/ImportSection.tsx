import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useRef, useState } from 'react'
import { Link } from 'react-router'

import {
  type ImportSettings,
  type NamingTemplates,
  type NamingToken,
  type PathMapping,
  addPathMapping,
  emptyTrash,
  getImportSettings,
  getTrash,
  listDownloadClients,
  listPathMappings,
  listRemoteShares,
  previewNaming,
  removePathMapping,
  setImportSettings,
} from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { insertToken } from '../naming'
import { formatSize } from '../search'
import { DOWNLOAD_CLIENTS } from './DownloadClientsSection'
import { problemText } from './problem'
import { REMOTE_SHARES } from './RemoteSharesSection'

const IMPORT_SETTINGS = ['settings', 'import'] as const
const PATH_MAPPINGS = ['path-mappings'] as const
const TRASH = ['trash'] as const

const MODES = ['hardlink', 'copy', 'move'] as const satisfies readonly ImportSettings['mode'][]

const TEMPLATES = [
  'movieFolder',
  'movieFile',
  'seriesFolder',
  'seasonFolder',
  'specialsFolder',
  'episodeFile',
] as const satisfies readonly (keyof NamingTemplates)[]

type TemplateName = (typeof TEMPLATES)[number]

/** The longest template the API accepts. */
const TEMPLATE_LENGTH = 255

/** How downloads are imported, what their files are called, and where the download clients keep them. */
export function ImportSection() {
  const settings = useQuery({ queryKey: IMPORT_SETTINGS, queryFn: getImportSettings })

  return (
    <section aria-labelledby="import-title">
      <h2 id="import-title">{t('settings.import.title')}</h2>
      <p className="meta">{t('settings.import.hint')}</p>
      {settings.isError && (
        <p role="alert" className="error">
          {problemText(settings.error)}
        </p>
      )}
      {settings.data !== undefined && <ImportForm settings={settings.data} />}
      <Trash />
      <PathMappings />
    </section>
  )
}

function ImportForm({ settings }: { settings: ImportSettings }) {
  const [mode, setMode] = useState(settings.mode)
  const [naming, setNaming] = useState(settings.naming)
  // The template a token goes to: the last one the caret was in.
  const [active, setActive] = useState<TemplateName>('episodeFile')
  const inputs = useRef<Partial<Record<TemplateName, HTMLInputElement | null>>>({})
  const id = useId()
  const queryClient = useQueryClient()
  // What the templates being typed give; the last good examples stay while they are not valid.
  const preview = useQuery({
    queryKey: ['naming-preview', naming],
    queryFn: () => previewNaming(naming),
    retry: false,
    placeholderData: previous => previous,
  })
  const save = useMutation({
    mutationFn: setImportSettings,
    onSuccess: saved => queryClient.setQueryData(IMPORT_SETTINGS, saved),
  })
  const examples = preview.data ?? settings.examples

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate({ mode, naming: { ...naming, movieFolder: naming.movieFolder ?? '' } })
  }

  /** Puts a token in the active template, where its caret is, and gives the caret back. */
  function insert(token: NamingToken) {
    const input = inputs.current[active]
    const text = naming[active] ?? ''
    const placed = insertToken(text, token, input?.selectionStart ?? text.length, input?.selectionEnd ?? text.length, TEMPLATE_LENGTH)
    setNaming({ ...naming, [active]: placed.text })
    // Once the new text is in the field.
    requestAnimationFrame(() => {
      input?.focus()
      input?.setSelectionRange(placed.caret, placed.caret)
    })
  }

  return (
    <form className="editor" onSubmit={submit} aria-label={t('settings.import.title')}>
      <div className="field">
        <label htmlFor={`${id}-mode`}>{t('settings.import.mode')}</label>
        <select id={`${id}-mode`} value={mode} onChange={event => setMode(event.target.value as ImportSettings['mode'])}>
          {MODES.map(option => (
            <option key={option} value={option}>
              {t(`settings.import.mode.${option}`)}
            </option>
          ))}
        </select>
        <p className="meta">{t(`settings.import.mode.${mode}.hint`)}</p>
      </div>
      <fieldset>
        <legend>{t('settings.naming.title')}</legend>
        <p className="meta">{t('settings.naming.hint')}</p>
        {TEMPLATES.map(template => (
          <div className="field" key={template}>
            <label htmlFor={`${id}-${template}`}>{t(`settings.naming.${template}`)}</label>
            <input
              id={`${id}-${template}`}
              type="text"
              required={template !== 'movieFolder'}
              maxLength={TEMPLATE_LENGTH}
              spellCheck={false}
              autoComplete="off"
              ref={input => {
                inputs.current[template] = input
              }}
              value={naming[template] ?? ''}
              onFocus={() => setActive(template)}
              onChange={event => setNaming({ ...naming, [template]: event.target.value })}
            />
            {template === 'movieFolder' && <p className="meta">{t('settings.naming.movieFolder.hint')}</p>}
          </div>
        ))}
        <div role="group" aria-labelledby={`${id}-tokens`}>
          <p id={`${id}-tokens`} className="meta">
            {fill(t('settings.naming.tokens'), { field: t(`settings.naming.${active}`) })}
          </p>
          <ul className="tokens">
            {(settings.tokens ?? []).map(token => (
              <li key={token}>
                <button type="button" className="quiet" onClick={() => insert(token)}>{`{${token}}`}</button>
                <span className="meta">{t(`settings.naming.token.${token}`)}</span>
              </li>
            ))}
          </ul>
        </div>
        <p role="alert" className="error">
          {preview.isError ? t('settings.naming.invalid') : ''}
        </p>
        <dl className="examples">
          <dt>{t('settings.naming.example.movie')}</dt>
          <dd className="path">{examples.movie}</dd>
          <dt>{t('settings.naming.example.episode')}</dt>
          <dd className="path">{examples.episode}</dd>
          <dt>{t('settings.naming.example.multi')}</dt>
          <dd className="path">{examples.multiEpisode}</dd>
          <dt>{t('settings.naming.example.special')}</dt>
          <dd className="path">{examples.special}</dd>
        </dl>
      </fieldset>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ''}
      </p>
      <div className="actions">
        <button type="submit" disabled={save.isPending || preview.isError}>
          {t('settings.profiles.save')}
        </button>
        <Link to="/maintenance?tab=rename" className="button quiet">
          {t('settings.naming.bulkRename')}
        </Link>
        <span role="status" className="meta">
          {save.isSuccess ? t('settings.import.saved') : ''}
        </span>
      </div>
    </form>
  )
}

/** What the trash of the root folders holds, and a button that empties it now, after a confirmation. */
function Trash() {
  const queryClient = useQueryClient()
  const trash = useQuery({ queryKey: TRASH, queryFn: getTrash })
  const [confirming, setConfirming] = useState(false)
  const empty = useMutation({
    mutationFn: emptyTrash,
    onSuccess: () => {
      setConfirming(false)
      queryClient.setQueryData(TRASH, { files: 0, bytes: 0 })
    },
  })
  const failure = trash.error ?? empty.error
  const held = trash.data

  return (
    <>
      <h3>{t('settings.trash.title')}</h3>
      <p className="meta">{t('settings.trash.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {held !== undefined && (
        <p>
          {held.files === 0
            ? t('settings.trash.empty')
            : fill(t('settings.trash.holds'), { files: String(held.files), size: formatSize(held.bytes) })}
        </p>
      )}
      <div className="actions">
        {confirming ? (
          <>
            <button type="button" className="danger" disabled={empty.isPending} onClick={() => empty.mutate()}>
              {empty.isPending ? t('settings.trash.pending') : t('settings.trash.confirm')}
            </button>
            <button type="button" className="quiet" disabled={empty.isPending} onClick={() => setConfirming(false)}>
              {t('media.remove.cancel')}
            </button>
          </>
        ) : (
          <button type="button" disabled={held === undefined || held.files === 0} onClick={() => setConfirming(true)}>
            {t('settings.trash.button')}
          </button>
        )}
        <span role="status" className="meta">
          {empty.isSuccess ? fill(t('settings.trash.freed'), { size: formatSize(empty.data.bytes) || '0 B' }) : ''}
        </span>
      </div>
    </>
  )
}

function PathMappings() {
  const queryClient = useQueryClient()
  const mappings = useQuery({ queryKey: PATH_MAPPINGS, queryFn: listPathMappings })
  const clients = useQuery({ queryKey: DOWNLOAD_CLIENTS, queryFn: listDownloadClients })
  const shares = useQuery({ queryKey: REMOTE_SHARES, queryFn: listRemoteShares })
  const [clientId, setClientId] = useState<number>()
  // 0 is the disk sorraa runs on.
  const [shareId, setShareId] = useState(0)
  const [remotePath, setRemotePath] = useState('')
  const [localPath, setLocalPath] = useState('')
  const id = useId()
  const onSuccess = () => queryClient.invalidateQueries({ queryKey: PATH_MAPPINGS })
  const add = useMutation({
    mutationFn: addPathMapping,
    onSuccess: () => {
      setRemotePath('')
      setLocalPath('')

      return onSuccess()
    },
  })
  const remove = useMutation({ mutationFn: removePathMapping, onSuccess })
  const failure = mappings.error ?? add.error ?? remove.error
  // Until one is picked, the first client of the list.
  const chosen = clientId ?? clients.data?.[0]?.id
  const clientName = (mapping: PathMapping) => clients.data?.find(client => client.id === mapping.downloadClientId)?.name ?? ''

  const shareName = (mapping: PathMapping) =>
    mapping.remoteShareId === undefined
      ? t('settings.paths.disk')
      : (shares.data?.find(share => share.id === mapping.remoteShareId)?.name ?? '')

  function submit(event: FormEvent) {
    event.preventDefault()
    if (chosen === undefined) return
    add.mutate({
      downloadClientId: chosen,
      remotePath: remotePath.trim(),
      localPath: localPath.trim(),
      ...(shareId === 0 ? {} : { remoteShareId: shareId }),
    })
  }

  return (
    <>
      <h3>{t('settings.paths.title')}</h3>
      <p className="meta">{t('settings.paths.hint')}</p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {mappings.data !== undefined && mappings.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('grabs.column.client')}</th>
                <th scope="col">{t('settings.paths.remote')}</th>
                <th scope="col">{t('settings.paths.on')}</th>
                <th scope="col">{t('settings.paths.local')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.folders.remove')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {mappings.data.map(mapping => (
                <tr key={mapping.id}>
                  <td>{clientName(mapping)}</td>
                  <th scope="row" className="path">
                    {mapping.remotePath}
                  </th>
                  <td>{shareName(mapping)}</td>
                  <td className="path">{mapping.localPath}</td>
                  <td className="narrow">
                    <button
                      type="button"
                      className="quiet"
                      disabled={remove.isPending}
                      aria-label={`${t('settings.folders.remove')} : ${mapping.remotePath}`}
                      onClick={() => remove.mutate(mapping.id)}
                    >
                      {t('settings.folders.remove')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {clients.data?.length === 0 ? (
        <p className="empty">{t('settings.paths.noclient')}</p>
      ) : (
        <form className="editor" onSubmit={submit} aria-label={t('settings.paths.title')}>
          <div className="field">
            <label htmlFor={`${id}-client`}>{t('grabs.column.client')}</label>
            <select id={`${id}-client`} value={chosen ?? ''} onChange={event => setClientId(Number(event.target.value))}>
              {clients.data?.map(client => (
                <option key={client.id} value={client.id}>
                  {client.name}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor={`${id}-remote`}>{t('settings.paths.remote')}</label>
            <input
              id={`${id}-remote`}
              type="text"
              required
              maxLength={1000}
              spellCheck={false}
              autoComplete="off"
              placeholder="/downloads"
              value={remotePath}
              onChange={event => setRemotePath(event.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor={`${id}-share`}>{t('settings.paths.on')}</label>
            <select id={`${id}-share`} value={shareId} onChange={event => setShareId(Number(event.target.value))}>
              <option value={0}>{t('settings.paths.disk')}</option>
              {shares.data?.map(share => (
                <option key={share.id} value={share.id}>
                  {share.name}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor={`${id}-local`}>{t('settings.paths.local')}</label>
            <input
              id={`${id}-local`}
              type="text"
              required
              maxLength={1000}
              spellCheck={false}
              autoComplete="off"
              placeholder={shareId === 0 ? 'D:\\Downloads' : '/home/user/files'}
              value={localPath}
              onChange={event => setLocalPath(event.target.value)}
            />
          </div>
          <div className="actions">
            <button type="submit" disabled={chosen === undefined || remotePath.trim() === '' || localPath.trim() === '' || add.isPending}>
              {t('settings.paths.add')}
            </button>
          </div>
        </form>
      )}
    </>
  )
}
