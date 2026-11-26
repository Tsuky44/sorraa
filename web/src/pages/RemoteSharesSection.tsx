import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'

import {
  type RemoteShare,
  type RemoteShareDraft,
  type RemoteShareProtocol,
  type RemoteShareTest,
  addRemoteShare,
  listRemoteShares,
  removeRemoteShare,
  replaceRemoteShare,
  testRemoteShare,
  testRemoteShareSettings,
} from '../api/client'
import { type TestOutcome, connectionTone } from '../connections'
import { fill } from '../decision'
import { t } from '../i18n'
import {
  DEFAULT_PORTS,
  REMOTE_SHARE_PROTOCOLS,
  type RemoteShareForm,
  shareDraftOf,
  shareFormComplete,
  shareFormOf,
  shareTestText,
} from '../remoteShares'
import { EditorDialog, KindPicker, RowActions, RowNote, SectionHead, TonePill, useRowTests } from './ConnectionParts'
import { problemText } from './problem'

/** The query key of the remote shares, shared by every screen that lists them. */
export const REMOTE_SHARES = ['remote-shares'] as const

/** What is open over the list: the choice of a protocol, or the settings of a share. */
type Open = { step: 'pick' } | { step: 'edit'; share: RemoteShare | null; protocol: RemoteShareProtocol } | null

function outcomeOf(test: RemoteShareTest): TestOutcome {
  return { ok: test.ok, text: shareTestText(test) }
}

/** Where a share is: its host, its port and, for SMB, the name of the share. */
function addressOf(share: RemoteShare): string {
  return `${share.host}:${share.port}${share.share === '' ? '' : `/${share.share}`}`
}

export function RemoteSharesSection() {
  const queryClient = useQueryClient()
  const shares = useQuery({ queryKey: REMOTE_SHARES, queryFn: listRemoteShares })
  const [open, setOpen] = useState<Open>(null)
  // The first connection pinned the host key: the list shows it.
  const tests = useRowTests(
    async (share: RemoteShare) => outcomeOf(await testRemoteShare(share.id)),
    () => queryClient.invalidateQueries({ queryKey: REMOTE_SHARES }),
  )
  const failure = shares.error ?? tests.error

  return (
    <section aria-labelledby="remote-shares-title">
      <SectionHead
        id="remote-shares-title"
        title={t('settings.shares.title')}
        hint={t('settings.shares.hint')}
        add={t('settings.shares.add')}
        onAdd={() => setOpen({ step: 'pick' })}
      />
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {shares.data?.length === 0 && <p className="empty">{t('settings.shares.none')}</p>}
      {shares.data !== undefined && shares.data.length > 0 && (
        <div className="table-wrap">
          <table className="connections">
            <thead>
              <tr>
                <th scope="col">{t('settings.profiles.name')}</th>
                <th scope="col">{t('settings.indexers.state')}</th>
                <th scope="col">{t('settings.shares.protocol')}</th>
                <th scope="col">{t('settings.shares.hostkey')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('connection.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {shares.data.map(share => {
                const outcome = tests.outcomes[share.id]

                return (
                  <tr key={share.id}>
                    <th scope="row">
                      <span className="row-name">{share.name}</span>
                      <RowNote outcome={outcome} problem={undefined} where={addressOf(share)} />
                    </th>
                    <td>
                      <TonePill tone={connectionTone({ watched: false, enabled: true, outcome })} />
                    </td>
                    <td>{t(`share.protocol.${share.protocol}`)}</td>
                    <td className="path">{share.hostKey === '' ? '—' : share.hostKey}</td>
                    <td className="narrow">
                      <RowActions
                        name={share.name}
                        testing={tests.testing(share)}
                        onTest={() => tests.test(share)}
                        onEdit={() => setOpen({ step: 'edit', share, protocol: share.protocol })}
                      />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {open?.step === 'pick' && (
        <KindPicker
          title={t('settings.shares.add')}
          hint={t('settings.shares.pick.hint')}
          kinds={REMOTE_SHARE_PROTOCOLS.map(protocol => ({
            value: protocol,
            label: t(`share.protocol.${protocol}`),
            hint: t(`share.protocol.${protocol}.hint`),
          }))}
          onPick={protocol => setOpen({ step: 'edit', share: null, protocol })}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.step === 'edit' && (
        <ShareEditor key={open.share?.id ?? 'new'} share={open.share} protocol={open.protocol} onClose={() => setOpen(null)} />
      )}
    </section>
  )
}

function ShareEditor({ share, protocol, onClose }: { share: RemoteShare | null; protocol: RemoteShareProtocol; onClose: () => void }) {
  const [form, setForm] = useState<RemoteShareForm>(() => (share === null ? { ...shareFormOf(null), protocol } : shareFormOf(share)))
  const [outcome, setOutcome] = useState<TestOutcome>()
  const id = useId()
  const queryClient = useQueryClient()
  const done = () => {
    onClose()

    return queryClient.invalidateQueries({ queryKey: REMOTE_SHARES })
  }
  const save = useMutation({
    mutationFn: (draft: RemoteShareDraft) => (share === null ? addRemoteShare(draft) : replaceRemoteShare({ remoteShareId: share.id, draft })),
    onSuccess: done,
  })
  const remove = useMutation({ mutationFn: removeRemoteShare, onSuccess: done })
  const test = useMutation({
    mutationFn: (draft: RemoteShareDraft) => testRemoteShareSettings({ remoteShareId: share?.id, draft }),
    onMutate: () => setOutcome(undefined),
    onSuccess: result => setOutcome(outcomeOf(result)),
  })
  const change = (patch: Partial<RemoteShareForm>) => setForm({ ...form, ...patch })
  const hasPassword = share?.hasPassword === true

  return (
    <EditorDialog
      title={share === null ? t('settings.shares.new') : fill(t('settings.shares.edit'), { name: share.name })}
      kind={t(`share.protocol.${form.protocol}`)}
      draft={form}
      complete={shareFormComplete(form)}
      saving={save.isPending}
      saveError={save.error}
      test={{ run: () => test.mutate(shareDraftOf(form)), pending: test.isPending, outcome, error: test.error }}
      removal={
        share === null
          ? undefined
          : {
              question: fill(t('settings.shares.remove.question'), { name: share.name }),
              run: () => remove.mutate(share.id),
              pending: remove.isPending,
              error: remove.error,
            }
      }
      onSave={() => save.mutate(shareDraftOf(form))}
      onClose={onClose}
    >
      <div className="field-pair">
        <div className="field">
          <label htmlFor={`${id}-name`}>{t('settings.profiles.name')}</label>
          <input
            id={`${id}-name`}
            type="text"
            required
            maxLength={100}
            autoComplete="off"
            value={form.name}
            onChange={event => change({ name: event.target.value })}
          />
        </div>
        <div className="field">
          <label htmlFor={`${id}-protocol`}>{t('settings.shares.protocol')}</label>
          <select
            id={`${id}-protocol`}
            value={form.protocol}
            onChange={event => change({ protocol: event.target.value as RemoteShareForm['protocol'] })}
          >
            {REMOTE_SHARE_PROTOCOLS.map(option => (
              <option key={option} value={option}>
                {t(`share.protocol.${option}`)}
              </option>
            ))}
          </select>
        </div>
      </div>
      <div className="field-pair">
        <div className="field">
          <label htmlFor={`${id}-host`}>{t('settings.shares.host')}</label>
          <input
            id={`${id}-host`}
            type="text"
            required
            maxLength={255}
            spellCheck={false}
            autoComplete="off"
            placeholder="seedbox.example.net"
            aria-describedby={`${id}-host-hint`}
            value={form.host}
            onChange={event => change({ host: event.target.value })}
          />
          <p id={`${id}-host-hint`} className="meta">
            {t('settings.shares.host.hint')}
          </p>
        </div>
        <div className="field">
          <label htmlFor={`${id}-port`}>{t('settings.shares.port')}</label>
          <input
            id={`${id}-port`}
            type="number"
            step={1}
            min={1}
            max={65535}
            placeholder={String(DEFAULT_PORTS[form.protocol])}
            value={form.port}
            onChange={event => change({ port: event.target.value })}
          />
        </div>
      </div>
      {form.protocol === 'smb' && (
        <div className="field">
          <label htmlFor={`${id}-share`}>{t('settings.shares.share')}</label>
          <input
            id={`${id}-share`}
            type="text"
            required
            maxLength={255}
            spellCheck={false}
            autoComplete="off"
            placeholder="media"
            aria-describedby={`${id}-share-hint`}
            value={form.share}
            onChange={event => change({ share: event.target.value })}
          />
          <p id={`${id}-share-hint`} className="meta">
            {t('settings.shares.share.hint')}
          </p>
        </div>
      )}
      <div className="field-pair">
        <div className="field">
          <label htmlFor={`${id}-username`}>{t('settings.clients.username')}</label>
          <input
            id={`${id}-username`}
            type="text"
            maxLength={255}
            spellCheck={false}
            autoComplete="off"
            value={form.username}
            onChange={event => change({ username: event.target.value })}
          />
        </div>
        <div className="field">
          <label htmlFor={`${id}-password`}>{t('settings.clients.password')}</label>
          <input
            id={`${id}-password`}
            type="password"
            maxLength={255}
            autoComplete="new-password"
            disabled={form.removePassword}
            placeholder={hasPassword ? t('settings.indexers.key.kept') : ''}
            aria-describedby={`${id}-password-hint`}
            value={form.password}
            onChange={event => change({ password: event.target.value })}
          />
        </div>
      </div>
      <p id={`${id}-password-hint`} className="meta">
        {t('settings.clients.password.hint')}
      </p>
      {hasPassword && (
        <span className="checks">
          <label>
            <input
              type="checkbox"
              checked={form.removePassword}
              onChange={event => change({ removePassword: event.target.checked, password: '' })}
            />
            {t('settings.clients.password.remove')}
          </label>
        </span>
      )}
    </EditorDialog>
  )
}
