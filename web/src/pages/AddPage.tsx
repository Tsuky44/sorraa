import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'
import { Link } from 'react-router'

import { ApiError, type Media, type MediaKind, type Title, addMedia, searchTitles } from '../api/client'
import { t } from '../i18n'
import { Page } from '../layout/Layout'
import { Poster } from '../layout/Poster'
import { LIBRARY } from './LibraryPage'
import { problemText } from './problem'

const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]

export function AddPage() {
  const [kind, setKind] = useState<MediaKind>('movie')
  const [query, setQuery] = useState('')
  // What was last submitted: results stay on screen while the form is edited.
  const [asked, setAsked] = useState<{ kind: MediaKind; query: string } | null>(null)
  const kindId = useId()
  const queryId = useId()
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
      </form>
      <p role="alert" className="error">
        {search.isError ? problemText(search.error) : ''}
      </p>
      <div aria-live="polite">
        {search.data?.length === 0 && <p className="empty">{t('add.none')}</p>}
        <ul className="results">
          {search.data?.map(title => (
            <Result key={`${title.kind}-${title.tmdbId}`} title={title} />
          ))}
        </ul>
      </div>
    </Page>
  )
}

function Result({ title }: { title: Title }) {
  const queryClient = useQueryClient()
  const add = useMutation<Media, Error, { kind: MediaKind; tmdbId: number }>({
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
          onClick={() => add.mutate({ kind: title.kind, tmdbId: title.tmdbId })}
        >
          {inLibrary ? t('add.done') : add.isPending ? t('add.pending') : t('add.submit')}
        </button>
      )}
    </li>
  )
}
