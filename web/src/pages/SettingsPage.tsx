import { type UseMutationResult, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useId, useState } from 'react'
import { Link, Navigate, useParams } from 'react-router'

import {
  type MediaKind,
  type RootFolder,
  addRootFolder,
  listRootFolders,
  removeRootFolder,
  updateRootFolder,
} from '../api/client'
import { fill } from '../decision'
import { t } from '../i18n'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { SETTINGS_SECTIONS, type SettingsSlug, movedSection, settingsSection } from '../navigation'
import { ApiKeysSection } from './ApiKeysSection'
import { CleanupSection } from './CleanupSection'
import { CustomFormatsSection } from './CustomFormatsSection'
import { DownloadClientsSection } from './DownloadClientsSection'
import { ImportSection } from './ImportSection'
import { MetadataSection } from './MetadataSection'
import { NamingSection } from './NamingSection'
import { IndexersSection } from './IndexersSection'
import { problemText } from './problem'
import { QualityProfilesSection } from './QualityProfilesSection'
import { RemoteSharesSection } from './RemoteSharesSection'
import { NotificationsSection } from './NotificationsSection'
import { ROOT_FOLDER_SUGGESTIONS, RootFolderSuggestions } from './RootFolderSuggestions'
import { ServerFolderPicker } from './ServerFolderPicker'

/** The query key of the root folders, shared by every screen that lists them. */
export const ROOT_FOLDERS = ['root-folders'] as const

const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]

/** What each part of the settings shows. */
const SECTIONS: Record<SettingsSlug, () => ReactNode> = {
  folders: () => <RootFolders />,
  profiles: () => <QualityProfilesSection />,
  formats: () => <CustomFormatsSection />,
  indexers: () => <IndexersSection />,
  clients: () => <DownloadClientsSection />,
  shares: () => <RemoteSharesSection />,
  import: () => <ImportSection />,
  naming: () => <NamingSection />,
  metadata: () => <MetadataSection />,
  apikeys: () => <ApiKeysSection />,
  notifications: () => <NotificationsSection />,
  cleanup: () => <CleanupSection />,
}

/** The settings, one part at a time, with the list of the parts beside it. */
export function SettingsPage() {
  const asked = useParams().section
  const section = settingsSection(asked)
  const moved = movedSection(asked)

  // An old address of a part that was merged into another leads to it.
  if (moved !== undefined) return <Navigate to={`/settings/${moved}`} replace />

  return (
    <Page title={t('settings.title')}>
      <div className="settings">
        <nav className="settings-nav" aria-label={t('settings.sections')}>
          {SETTINGS_SECTIONS.map(({ slug, label }) => (
            <Link key={slug} to={`/settings/${slug}`} aria-current={slug === section ? 'page' : undefined}>
              {t(label)}
            </Link>
          ))}
        </nav>
        <div className="settings-panel">{SECTIONS[section]()}</div>
      </div>
    </Page>
  )
}

function RootFolders() {
  const queryClient = useQueryClient()
  const folders = useQuery({ queryKey: ROOT_FOLDERS, queryFn: listRootFolders })
  const onSuccess = () => queryClient.invalidateQueries({ queryKey: ROOT_FOLDERS })
  // What the server proposes changes with the root folders; the survey reads
  // the disks, so nothing waits for it.
  const onChange = async () => {
    void queryClient.invalidateQueries({ queryKey: ROOT_FOLDER_SUGGESTIONS })
    await queryClient.invalidateQueries({ queryKey: ROOT_FOLDERS })
  }
  const update = useMutation({ mutationFn: updateRootFolder, onSuccess })
  const add = useMutation({ mutationFn: addRootFolder, onSuccess: onChange })
  const remove = useMutation({
    mutationFn: removeRootFolder,
    onSuccess: async () => {
      // The folder just added may be the one taken away.
      add.reset()
      await onChange()
    },
  })
  const failure = update.error ?? remove.error ?? add.error
  const added = add.data

  function toggle(folder: RootFolder, kind: MediaKind, on: boolean) {
    const defaultFor = on ? [...folder.defaultFor, kind] : folder.defaultFor.filter(other => other !== kind)
    update.mutate({ rootFolderId: folder.id, defaultFor })
  }

  return (
    <section aria-labelledby="root-folders-title">
      <h2 id="root-folders-title">{t('settings.folders.title')}</h2>
      <p className="meta">{t('settings.folders.hint')}</p>
      {folders.isError && (
        <p role="alert" className="error">
          {problemText(folders.error)}
        </p>
      )}
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      {added !== undefined && (
        <p role="status" className="notice">
          {fill(
            t(added.defaultFor.length === 1 && added.defaultFor[0] !== undefined ? `settings.folders.added.${added.defaultFor[0]}` : 'settings.folders.added'),
            { path: added.path },
          )}{' '}
          {/* What the folder already holds is one click away, to be brought in. */}
          <Link to={`/root-folders/${added.id}/import`}>{t('settings.folders.added.import')}</Link>
        </p>
      )}
      {folders.data?.length === 0 && <p className="empty">{t('settings.folders.none')}</p>}
      {folders.data !== undefined && folders.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('settings.folders.path')}</th>
                <th scope="col">{t('settings.folders.default')}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.folders.import')}</span>
                </th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">{t('settings.folders.remove')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {folders.data.map(folder => (
                <tr key={folder.id}>
                  <th scope="row" className="path">
                    {folder.path}
                  </th>
                  <td>
                    <span className="checks">
                      {KINDS.map(kind => (
                        <label key={kind}>
                          <input
                            type="checkbox"
                            checked={folder.defaultFor.includes(kind)}
                            disabled={update.isPending}
                            aria-label={`${folder.path} : ${t(`settings.folders.default.${kind}`)}`}
                            onChange={event => toggle(folder, kind, event.target.checked)}
                          />
                          {t(`library.filter.${kind}`)}
                        </label>
                      ))}
                    </span>
                  </td>
                  <td className="narrow">
                    <Link to={`/root-folders/${folder.id}/import`} aria-label={`${t('settings.folders.import')} : ${folder.path}`}>
                      {t('settings.folders.import')}
                    </Link>
                  </td>
                  <td className="narrow">
                    <button
                      type="button"
                      className="quiet"
                      disabled={remove.isPending}
                      aria-label={`${t('settings.folders.remove')} : ${folder.path}`}
                      onClick={() => remove.mutate(folder.id)}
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
      <RootFolderSuggestions
        folders={folders.data ?? []}
        adding={add.isPending}
        onAdd={(path, defaultFor) => add.mutate({ path, defaultFor })}
      />
      <h3 className="add-other">{t('settings.folders.add.other')}</h3>
      <AddRootFolder add={add} />
    </section>
  )
}

type AddFolder = UseMutationResult<RootFolder, Error, { path: string; defaultFor?: MediaKind[] }>

/** A folder typed, or picked in the folders of the server, added as a root folder. */
function AddRootFolder({ add }: { add: AddFolder }) {
  const [path, setPath] = useState('')
  const [browsing, setBrowsing] = useState(false)
  const pathId = useId()

  function submit(event: FormEvent) {
    event.preventDefault()
    add.mutate({ path: path.trim() }, { onSuccess: () => setPath('') })
  }

  return (
    <>
      <form className="search" onSubmit={submit}>
        <label htmlFor={pathId}>{t('settings.folders.add.label')}</label>
        <input
          id={pathId}
          type="text"
          required
          spellCheck={false}
          autoComplete="off"
          value={path}
          onChange={event => setPath(event.target.value)}
        />
        <button type="button" className="quiet" onClick={() => setBrowsing(true)}>
          <Icon name="folder" size={15} />
          {t('settings.folders.browse')}
        </button>
        <button type="submit" disabled={path.trim() === '' || add.isPending}>
          {t('settings.folders.add.submit')}
        </button>
      </form>
      {browsing && <ServerFolderPicker start={path} onPick={setPath} onClose={() => setBrowsing(false)} />}
    </>
  )
}
