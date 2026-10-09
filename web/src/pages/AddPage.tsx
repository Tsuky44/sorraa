import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'
import { Link } from 'react-router'

import { ApiError, type Media, type MediaKind, type Title, addMedia, listRootFolders, searchTitles } from '../api/client'
import { t } from '../i18n'
import { Page } from '../layout/Layout'
import { Poster } from '../layout/Poster'
import { LIBRARY } from './LibraryPage'
import { problemText } from './problem'
import { ROOT_FOLDERS } from './SettingsPage'

const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]

export function AddPage() {
  const [kind, setKind] = useState<MediaKind>('movie')
  const [query, setQuery] = useState('')
  // What was last submitted: results stay on screen while the form is edited.
  const [asked, setAsked] = useState<{ kind: MediaKind; query: string } | null>(null)
  // The root folder new titles go to; undefined leaves it to the default of the kind.
  const [rootFolderId, setRootFolderId] = useState<number>()
  const [searchNow, setSearchNow] = useState(false)
  const kindId = useId()
  const queryId = useId()
  const folderId = useId()
  const folders = useQuery({ queryKey: ROOT_FOLDERS, queryFn: listRootFolders })
  const search = useQuery({
    queryKey: ['titles', asked],
    queryFn: () => searchTitles(asked ?? { kind, query }),
    enabled: asked !== null,
    retry: false,
  })

  function submit(event: FormEvent) {
    event.preventDefault()
    setAsked({ kind, query: query.trim() })
  }

  return (
    <Page title={t('add.title')}>
      <form role="search" className="search" onSubmit={submit}>
        <label htmlFor={kindId}>{t('add.kind')}</label>
        <select id={kindId} value={kind} onChange={event => setKind(event.target.value as MediaKind)}>
          {KINDS.map(option => (
            <option key={option} value={option}>
              {t(`library.kind.${option}`)}
            </option>
          ))}
        </select>
        <label htmlFor={queryId}>{t('add.query')}</label>
        <input
          id={queryId}
          type="search"
          required
          maxLength={200}
          value={query}
          onChange={event => setQuery(event.target.value)}
        />
        <button type="submit" disabled={query.trim() === '' || search.isFetching}>
          {search.isFetching ? t('add.searching') : t('add.search')}
        </button>
        {folders.data !== undefined && folders.data.length > 0 && (
          <span className="field">
            <label htmlFor={folderId}>{t('add.folder')}</label>
            <select
              id={folderId}
              value={rootFolderId ?? ''}
              onChange={event => setRootFolderId(event.target.value === '' ? undefined : Number(event.target.value))}
            >
              <option value="">{t('add.folder.default')}</option>
              {folders.data.map(folder => (
                <option key={folder.id} value={folder.id}>
                  {folder.path}
                </option>
              ))}
            </select>
          </span>
        )}
        <span className="checks">
          <label>
            <input type="checkbox" checked={searchNow} onChange={event => setSearchNow(event.target.checked)} />
            {t('add.search.now')}
          </label>
        </span>
      </form>
      <p role="alert" className="error">
        {search.isError ? problemText(search.error) : ''}
      </p>
      <div aria-live="polite">
        {search.data?.length === 0 && <p className="empty">{t('add.none')}</p>}
        <ul className="results">
          {search.data?.map(title => (
            <Result key={`${title.kind}-${title.tmdbId}`} title={title} rootFolderId={rootFolderId} searchNow={searchNow} />
          ))}
        </ul>
      </div>
    </Page>
  )
}

function Result({ title, rootFolderId, searchNow }: { title: Title; rootFolderId: number | undefined; searchNow: boolean }) {
  const queryClient = useQueryClient()
  const add = useMutation<Media, Error, { kind: MediaKind; tmdbId: number; rootFolderId?: number; search?: boolean }>({
    mutationFn: addMedia,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: LIBRARY }),
  })
  const exists = add.isError && add.error instanceof ApiError && add.error.problem.code === 'media_exists'
  const inLibrary = add.isSuccess || exists

  return (
    <li>
      <Poster path={title.posterPath} title={title.title} />
      <div className="grow">
        <span className="title">{title.title}</span>{' '}
        <span className="meta">{title.year ?? t('library.year.unknown')}</span>
        {title.overview !== '' && <p className="overview">{title.overview}</p>}
        <p role="alert" className="error">
          {add.isError && !exists ? problemText(add.error) : ''}
        </p>
      </div>
      {add.data ? (
        <Link to={`/media/${add.data.id}`}>{t('add.done')}</Link>
      ) : (
        <button
          type="button"
          disabled={add.isPending || inLibrary}
          aria-label={`${t('add.submit')} : ${title.title}`}
          onClick={() => add.mutate({ kind: title.kind, tmdbId: title.tmdbId, rootFolderId, search: searchNow })}
        >
          {inLibrary ? t('add.done') : add.isPending ? t('add.pending') : t('add.submit')}
        </button>
      )}
    </li>
  )
}
