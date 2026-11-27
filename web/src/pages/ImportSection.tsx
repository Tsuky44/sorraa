import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, Fragment, type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { Link } from 'react-router'

import {
  type DownloadClient,
  type ImportSettings,
  type PathMapping,
  type PathMappingDraft,
  type RemoteShare,
  addPathMapping,
  emptyTrash,
  getImportSettings,
  getTrash,
  listDownloadClients,
  listPathMappings,
  listRemoteShares,
  removePathMapping,
  replacePathMapping,
  setImportSettings,
} from '../api/client'
import { fill, fillParts } from '../decision'
import { plural, t } from '../i18n'
import {
  IMPORT_MODES,
  type ImportForm,
  type MappingForm,
  importDraftOf,
  importFormOf,
  importFormValid,
  mappedExample,
  mappingDraftOf,
  mappingFormComplete,
  mappingFormOf,
} from '../imports'
import { Icon } from '../layout/Icon'
import { formatSize } from '../library'
import { EditorDialog } from './ConnectionParts'
import { DOWNLOAD_CLIENTS } from './DownloadClientsSection'
import { problemText } from './problem'
import { REMOTE_SHARES } from './RemoteSharesSection'
import { ServerFolderPicker } from './ServerFolderPicker'

/** The query key of the import settings, which hold the naming templates too. */
export const IMPORT_SETTINGS = ['settings', 'import'] as const
const PATH_MAPPINGS = ['path-mappings'] as const
const TRASH = ['trash'] as const

/** The file the window of a mapping shows on both sides. */
const EXAMPLE_FILE = 'Dune (2021).mkv'

/** How each fact of a mode stands: good, a cost, or a condition to meet. */
const MODE_FACTS = {
  hardlink: { space: 'good', torrent: 'good', needs: 'warn' },
  copy: { space: 'bad', torrent: 'good', needs: undefined },
  move: { space: 'good', torrent: 'bad', needs: undefined },
} as const satisfies Record<ImportForm['mode'], Record<'space' | 'torrent' | 'needs', 'good' | 'bad' | 'warn' | undefined>>

/** How downloads come into the library: how files are placed, where the clients keep them, and the trash. */
export function ImportSection() {
  const settings = useQuery({ queryKey: IMPORT_SETTINGS, queryFn: getImportSettings })
  const naming = <Link to="/settings/naming">{t('settings.naming.section')}</Link>

  return (
    <section className="import-settings" aria-labelledby="import-title">
      <div className="import-intro">
        <h2 id="import-title">{t('settings.import.title')}</h2>
        <p className="meta">
          {fillParts(t('settings.import.hint'), { naming }).map((part, index) => (
            <Fragment key={index}>{part}</Fragment>
          ))}
        </p>
      </div>
      {settings.isError && (
        <p role="alert" className="error">
          {problemText(settings.error)}
        </p>
      )}
      {settings.data !== undefined && <Placing settings={settings.data} />}
      <PathMappings />
      <Trash />
    </section>
  )
}

/**
 * A part of the page: its title and what it is for, an action on the right,
 * then what it holds and, below a rule, its foot.
 */
function Card({
  title,
  hint,
  action,
  foot,
  confirming = false,
  onSubmit,
  children,
}: {
  title: string
  hint: string
  action?: ReactNode
  foot?: ReactNode
  confirming?: boolean
  onSubmit?: (event: FormEvent) => void
  children: ReactNode
}) {
  const titleId = useId()
  const inner = (
    <>
      <div className="import-card-head">
        <div className="grow">
          <h3 id={titleId}>{title}</h3>
          <p className="meta">{hint}</p>
        </div>
        {action}
      </div>
      <div className="import-card-body">{children}</div>
      {foot !== undefined && (
        <div className="import-card-foot" data-confirming={confirming}>
          {foot}
        </div>
      )}
    </>
  )

  return onSubmit === undefined ? (
    <section className="import-card" aria-labelledby={titleId}>
      {inner}
    </section>
  ) : (
    <form className="import-card" aria-labelledby={titleId} onSubmit={onSubmit}>
      {inner}
    </form>
  )
}

/** How a file is brought in, how long a torrent seeds before a move, and the room kept free. */
function Placing({ settings }: { settings: ImportSettings }) {
  const saved = importFormOf(settings)
  const [form, setForm] = useState(saved)
  const id = useId()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: setImportSettings,
    onSuccess: changed => {
      queryClient.setQueryData(IMPORT_SETTINGS, changed)
      // The numbers as the server keeps them: 1.50 is 1.5.
      setForm(importFormOf(changed))
    },
  })
  const change = (patch: Partial<ImportForm>) => setForm({ ...form, ...patch })
  const dirty = JSON.stringify(form) !== JSON.stringify(saved)
  const valid = importFormValid(form)

  function submit(event: FormEvent) {
    event.preventDefault()
    save.mutate(importDraftOf(form, settings.naming))
  }

  return (
    <Card
      title={t('settings.import.placing.title')}
      hint={t('settings.import.placing.hint')}
      onSubmit={submit}
      foot={
        <>
          <p role="alert" className="error">
            {save.isError ? problemText(save.error) : valid ? '' : t('settings.import.invalid')}
          </p>
          <span role="status" className="done">
            {save.isSuccess && !dirty ? t('settings.import.saved') : ''}
          </span>
          <span className="grow" />
          <button type="button" className="quiet" disabled={!dirty || save.isPending} onClick={() => setForm(saved)}>
            {t('connection.cancel')}
          </button>
          <button type="submit" disabled={!dirty || !valid || save.isPending}>
            {t('connection.save')}
          </button>
        </>
      }
    >
      <fieldset className="import-modes">
        <legend className="visually-hidden">{t('settings.import.mode')}</legend>
        {IMPORT_MODES.map(mode => (
          <label key={mode} className="import-mode">
            <span className="import-mode-title">
              <input type="radio" name={`${id}-mode`} value={mode} checked={form.mode === mode} onChange={() => change({ mode })} />
              {t(`settings.import.mode.${mode}`)}
            </span>
            {mode === 'hardlink' && <span className="import-mode-advice">{t('settings.import.mode.hardlink.advice')}</span>}
            <span className="import-mode-hint">{t(`settings.import.mode.${mode}.hint`)}</span>
            <dl className="import-mode-facts">
              {(['space', 'torrent', 'needs'] as const).map(fact => (
                <Fragment key={fact}>
                  <dt>{t(`settings.import.fact.${fact}`)}</dt>
                  <dd data-tone={MODE_FACTS[mode][fact]}>{t(`settings.import.mode.${mode}.${fact}`)}</dd>
                </Fragment>
              ))}
            </dl>
          </label>
        ))}
      </fieldset>
      {form.mode === 'move' ? (
        <div className="import-mode-detail">
          <h4>{t('settings.import.seed.title')}</h4>
          <div className="field-pair">
            <div className="field">
              <label htmlFor={`${id}-ratio`}>{t('settings.import.seed.ratio')}</label>
              <input
                id={`${id}-ratio`}
                className="number-field"
                type="number"
                min={0}
                max={1000}
                step="any"
                aria-describedby={`${id}-seed-hint`}
                value={form.seedRatio}
                onChange={event => change({ seedRatio: event.target.value })}
              />
            </div>
            <div className="field">
              <label htmlFor={`${id}-hours`}>{t('settings.import.seed.hours')}</label>
              <span className="with-unit">
                <input
                  id={`${id}-hours`}
                  className="number-field"
                  type="number"
                  min={0}
                  max={8760}
                  step={1}
                  aria-describedby={`${id}-seed-hint`}
                  value={form.seedHours}
                  onChange={event => change({ seedHours: event.target.value })}
                />
                <span className="meta">{t('settings.import.seed.unit')}</span>
              </span>
            </div>
          </div>
          <p id={`${id}-seed-hint`} className="meta">
            {t('settings.import.seed.hint')}
          </p>
        </div>
      ) : (
        <p className="import-mode-detail import-mode-note">
          <Icon name="info" size={15} />
          <span>{t(`settings.import.mode.${form.mode}.note`)}</span>
        </p>
      )}
      <div className="setting import-free">
        <label htmlFor={`${id}-free`} className="setting-name">
          {t('settings.import.free')}
        </label>
        <div className="setting-value">
          <span className="with-unit">
            <input
              id={`${id}-free`}
              className="number-field"
              type="number"
              min={0}
              step={1}
              aria-describedby={`${id}-free-hint`}
              value={form.minFree}
              onChange={event => change({ minFree: event.target.value })}
            />
            <span className="meta">{t('settings.import.free.unit')}</span>
          </span>
          <p id={`${id}-free-hint`} className="meta">
            {t('settings.import.free.hint')}
          </p>
        </div>
      </div>
    </Card>
  )
}

/** What the window of the mappings is open on: a new one, or one to change. */
type OpenMapping = { mapping: PathMapping | null } | null

/** What a download client calls a folder and where sorraa finds it, one row each. */
function PathMappings() {
  const mappings = useQuery({ queryKey: PATH_MAPPINGS, queryFn: listPathMappings })
  const clients = useQuery({ queryKey: DOWNLOAD_CLIENTS, queryFn: listDownloadClients })
  const shares = useQuery({ queryKey: REMOTE_SHARES, queryFn: listRemoteShares })
  const [open, setOpen] = useState<OpenMapping>(null)
  const failure = mappings.error ?? clients.error ?? shares.error
  const noClient = clients.data?.length === 0
  const clientName = (mapping: PathMapping) => clients.data?.find(client => client.id === mapping.downloadClientId)?.name ?? ''

  const shareName = (mapping: PathMapping) =>
    mapping.remoteShareId === undefined
      ? t('settings.paths.disk')
      : (shares.data?.find(share => share.id === mapping.remoteShareId)?.name ?? '')

  return (
    <Card
      title={t('settings.paths.title')}
      hint={t('settings.paths.hint')}
      action={
        <button type="button" disabled={clients.data === undefined || noClient} onClick={() => setOpen({ mapping: null })}>
          <Icon name="add" size={16} />
          {t('settings.paths.add')}
        </button>
      }
    >
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {noClient && (
        <p className="empty">
          {t('settings.paths.noclient')} <Link to="/settings/clients">{t('settings.clients.title')}</Link>
        </p>
      )}
      {!noClient && mappings.data?.length === 0 && <p className="empty">{t('settings.paths.none')}</p>}
      {mappings.data !== undefined && mappings.data.length > 0 && (
        <div className="table-wrap">
          <table className="connections mappings">
            <thead>
              <tr>
                <th scope="col">{t('grabs.column.client')}</th>
                <th scope="col">{t('settings.paths.remote')}</th>
                <th scope="col">{t('settings.paths.local')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('connection.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {mappings.data.map(mapping => (
                <tr key={mapping.id}>
                  <th scope="row">
                    <span className="row-name">{clientName(mapping)}</span>
                  </th>
                  <td className="path">{mapping.remotePath}</td>
                  <td className="mapped">
                    <span className="path">{mapping.localPath}</span>
                    <span className="row-note meta">{shareName(mapping)}</span>
                  </td>
                  <td className="narrow">
                    <button
                      type="button"
                      className="quiet"
                      aria-label={`${t('connection.edit')} : ${mapping.remotePath}`}
                      onClick={() => setOpen({ mapping })}
                    >
                      <Icon name="rename" size={15} />
                      {t('connection.edit')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {open !== null && clients.data !== undefined && (
        <MappingEditor
          key={open.mapping?.id ?? 'new'}
          mapping={open.mapping}
          clients={clients.data}
          shares={shares.data ?? []}
          onClose={() => setOpen(null)}
        />
      )}
    </Card>
  )
}

function MappingEditor({
  mapping,
  clients,
  shares,
  onClose,
}: {
  mapping: PathMapping | null
  clients: readonly DownloadClient[]
  shares: readonly RemoteShare[]
  onClose: () => void
}) {
  const [form, setForm] = useState<MappingForm>(() => mappingFormOf(mapping, clients[0]?.id))
  const [browsing, setBrowsing] = useState(false)
  const id = useId()
  const queryClient = useQueryClient()
  const done = () => {
    onClose()

    return queryClient.invalidateQueries({ queryKey: PATH_MAPPINGS })
  }
  const save = useMutation({
    mutationFn: (draft: PathMappingDraft) => (mapping === null ? addPathMapping(draft) : replacePathMapping({ pathMappingId: mapping.id, draft })),
    onSuccess: done,
  })
  const remove = useMutation({ mutationFn: removePathMapping, onSuccess: done })
  const change = (patch: Partial<MappingForm>) => setForm({ ...form, ...patch })
  const client = clients.find(item => item.id === form.clientId)?.name ?? ''
  const example = mappedExample(form.remotePath, form.localPath, EXAMPLE_FILE)
  const onDisk = form.shareId === 0

  return (
    <>
      <EditorDialog
        title={mapping === null ? t('settings.paths.new') : fill(t('settings.paths.edit'), { remote: mapping.remotePath })}
        kind={client}
        draft={form}
        complete={mappingFormComplete(form)}
        saving={save.isPending}
        saveError={save.error}
        removal={
          mapping === null
            ? undefined
            : {
                question: fill(t('settings.paths.remove.question'), { remote: mapping.remotePath }),
                run: () => remove.mutate(mapping.id),
                pending: remove.isPending,
                error: remove.error,
              }
        }
        onSave={() => save.mutate(mappingDraftOf(form))}
        onClose={onClose}
      >
        <div className="field-pair">
          <div className="field">
            <label htmlFor={`${id}-client`}>{t('grabs.column.client')}</label>
            <select id={`${id}-client`} value={form.clientId ?? ''} onChange={event => change({ clientId: Number(event.target.value) })}>
              {clients.map(item => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor={`${id}-share`}>{t('settings.paths.on')}</label>
            <select id={`${id}-share`} value={form.shareId} onChange={event => change({ shareId: Number(event.target.value) })}>
              <option value={0}>{t('settings.paths.disk')}</option>
              {shares.map(share => (
                <option key={share.id} value={share.id}>
                  {share.name}
                </option>
              ))}
            </select>
          </div>
        </div>
        <div className="field">
          <label htmlFor={`${id}-remote`}>{t('settings.paths.remote')}</label>
          <input
            id={`${id}-remote`}
            className="path-field"
            type="text"
            required
            maxLength={1000}
            spellCheck={false}
            autoComplete="off"
            placeholder="/downloads"
            aria-describedby={`${id}-remote-hint`}
            value={form.remotePath}
            onChange={event => change({ remotePath: event.target.value })}
          />
          <p id={`${id}-remote-hint`} className="meta">
            {t('settings.paths.remote.hint')}
          </p>
        </div>
        <div className="field">
          <label htmlFor={`${id}-local`}>{t('settings.paths.local')}</label>
          <span className="path-pick">
            <input
              id={`${id}-local`}
              className="path-field"
              type="text"
              required
              maxLength={1000}
              spellCheck={false}
              autoComplete="off"
              placeholder={onDisk ? '/downloads' : '/home/user/files'}
              aria-describedby={onDisk ? undefined : `${id}-local-hint`}
              value={form.localPath}
              onChange={event => change({ localPath: event.target.value })}
            />
            {onDisk && (
              <button type="button" className="quiet" onClick={() => setBrowsing(true)}>
                <Icon name="folder" size={15} />
                {t('settings.folders.browse')}
              </button>
            )}
          </span>
          {!onDisk && (
            <p id={`${id}-local-hint`} className="meta">
              {t('settings.paths.local.share.hint')}
            </p>
          )}
        </div>
        {example !== undefined && (
          <p className="mapping-example">
            {fillParts(t('settings.paths.example'), {
              client,
              remote: <code>{example.remote}</code>,
              local: <code>{example.local}</code>,
            }).map((part, index) => (
              <Fragment key={index}>{part}</Fragment>
            ))}
          </p>
        )}
      </EditorDialog>
      {browsing && <ServerFolderPicker start={form.localPath} onPick={path => change({ localPath: path })} onClose={() => setBrowsing(false)} />}
    </>
  )
}

/** What the trash of the root folders holds, and a button that empties it now, after a question. */
function Trash() {
  const queryClient = useQueryClient()
  const trash = useQuery({ queryKey: TRASH, queryFn: getTrash })
  const [confirming, setConfirming] = useState(false)
  const keep = useRef<HTMLButtonElement>(null)
  const empty = useMutation({
    mutationFn: emptyTrash,
    onSuccess: () => {
      setConfirming(false)
      queryClient.setQueryData(TRASH, { files: 0, bytes: 0 })
    },
  })
  const failure = trash.error ?? empty.error
  const held = trash.data
  const files = held === undefined ? '' : `${held.files} ${plural(held.files, 'settings.trash.files')}`

  useEffect(() => {
    if (confirming) keep.current?.focus()
  }, [confirming])

  return (
    <Card
      title={t('settings.trash.title')}
      hint={t('settings.trash.hint')}
      confirming={confirming}
      foot={
        confirming && held !== undefined ? (
          <>
            <span className="confirm-question">{fill(t('settings.trash.question'), { files, size: formatSize(held.bytes) })}</span>
            <button ref={keep} type="button" className="quiet" disabled={empty.isPending} onClick={() => setConfirming(false)}>
              {t('connection.remove.keep')}
            </button>
            <button type="button" className="danger" disabled={empty.isPending} onClick={() => empty.mutate()}>
              <Icon name="trash" size={15} />
              {empty.isPending ? t('settings.trash.pending') : t('connection.remove.confirm')}
            </button>
          </>
        ) : (
          <>
            <span role="status" className="done">
              {empty.isSuccess ? fill(t('settings.trash.freed'), { size: formatSize(empty.data.bytes) }) : ''}
            </span>
            <span className="grow" />
            <button type="button" className="quiet danger-text" disabled={held === undefined || held.files === 0} onClick={() => setConfirming(true)}>
              <Icon name="trash" size={15} />
              {t('settings.trash.button')}
            </button>
          </>
        )
      }
    >
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {held !== undefined &&
        (held.files === 0 ? (
          <p className="meta">{t('settings.trash.empty')}</p>
        ) : (
          <p className="trash-holds">
            <strong>{files}</strong>
            <span className="meta" aria-hidden="true">
              ·
            </span>
            <strong>{formatSize(held.bytes)}</strong>
            <span className="meta">{t('settings.trash.tonight')}</span>
          </p>
        ))}
    </Card>
  )
}
