import type { RemoteShare, RemoteShareDraft, RemoteShareProtocol, RemoteShareTest } from './api/client'
import { fill } from './decision'
import { t } from './i18n'

/** What a test of a remote share found, as a clause that follows its name. */
export function shareTestText(test: RemoteShareTest): string {
  if (test.ok) {
    const connected = t('settings.shares.test.ok')

    return test.hostKey === undefined || test.hostKey === ''
      ? connected
      : `${connected} ${fill(t('settings.shares.test.hostkey'), { key: test.hostKey })}`
  }
  const reason = t(`share.failure.${test.failure ?? 'unreachable'}`)

  return `${reason}${test.detail === undefined ? '' : ` (${test.detail})`}`
}

/** The protocols a remote share may speak, in the order to offer them. */
export const REMOTE_SHARE_PROTOCOLS: readonly RemoteShareProtocol[] = ['sftp', 'ftp', 'ftps', 'smb']

/** The port a protocol is served on when none is typed. */
export const DEFAULT_PORTS: Record<RemoteShareProtocol, number> = { sftp: 22, ftp: 21, ftps: 21, smb: 445 }

/** The settings of a remote share as its form holds them. */
export interface RemoteShareForm {
  name: string
  protocol: RemoteShareProtocol
  host: string
  /** Empty means the default port of the protocol. */
  port: string
  username: string
  /** The password as typed; empty means "not typed". */
  password: string
  /** Asks for the password the share has to be removed. */
  removePassword: boolean
  /** The name of the share on the host: SMB only. */
  share: string
}

/** The form of a new remote share, or of one to change. Its password is never there to show. */
export function shareFormOf(share: RemoteShare | null): RemoteShareForm {
  const protocol = share?.protocol ?? 'sftp'

  return {
    name: share?.name ?? '',
    protocol,
    host: share?.host ?? '',
    port: share === null || share.port === DEFAULT_PORTS[protocol] ? '' : String(share.port),
    username: share?.username ?? '',
    password: '',
    removePassword: false,
    share: share?.share ?? '',
  }
}

/**
 * What a form asks the API. A password is sent only when one was typed, or
 * empty when the one there is has to go: without it the share keeps its own.
 */
export function shareDraftOf(form: RemoteShareForm): RemoteShareDraft {
  const port = Number.parseInt(form.port, 10)
  const draft: RemoteShareDraft = {
    name: form.name.trim(),
    protocol: form.protocol,
    host: form.host.trim(),
    port: Number.isNaN(port) ? 0 : port,
    username: form.username.trim(),
    share: form.protocol === 'smb' ? form.share.trim() : '',
  }
  if (form.password !== '') draft.password = form.password
  else if (form.removePassword) draft.password = ''

  return draft
}

/** Whether a form can be sent: an SMB share needs the name of its share. */
export function shareFormComplete(form: RemoteShareForm): boolean {
  return form.name.trim() !== '' && form.host.trim() !== '' && (form.protocol !== 'smb' || form.share.trim() !== '')
}
