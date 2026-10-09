import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import { ApiError, type Media, type MediaKind, type Title, addMedia, listMedia, searchTitles } from './api/client'
import { plural, t } from './i18n'

const LIBRARY = ['media'] as const
const KINDS = ['movie', 'series'] as const satisfies readonly MediaKind[]

export function App() {
  return (
    <>
      <header>
        <h1>{t('app.title')}</h1>
      </header>
      <main>
        <AddMedia />
        <Library />
      </main>
      <footer>
        <small>{t('attribution.tmdb')}</small>
      </footer>
    </>
  )
}

function problemText(error: unknown): string {
  return error instanceof ApiError ? t(`problem.${error.problem.code}`) : t('problem.internal_error')
}

function AddMedia() {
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
    <section aria-labelledby="add-title">
      <h2 id="add-title">{t('add.title')}</h2>
      <form role="search" onSubmit={submit}>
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
        {search.data?.length === 0 && <p>{t('add.none')}</p>}
        <ul className="results">
          {search.data?.map(title => (
            <Result key={`${title.kind}-${title.tmdbId}`} title={title} />
          ))}
        </ul>
      </div>
    </section>
  )
}

function Result({ title }: { title: Title }) {
  const queryClient = useQueryClient()
  const add = useMutation({
    mutationFn: addMedia,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: LIBRARY }),
  })
  const exists = add.isError && add.error instanceof ApiError && add.error.problem.code === 'media_exists'
  const inLibrary = add.isSuccess || exists

  return (
    <li>
      <div>
        <span className="title">{title.title}</span>{' '}
        <span className="meta">{title.year ?? t('library.year.unknown')}</span>
        {title.overview !== '' && <p className="overview">{title.overview}</p>}
        <p role="alert" className="error">
          {add.isError && !exists ? problemText(add.error) : ''}
        </p>
      </div>
      <button
        type="button"
        disabled={add.isPending || inLibrary}
        aria-label={`${t('add.submit')} : ${title.title}`}
        onClick={() => add.mutate({ kind: title.kind, tmdbId: title.tmdbId })}
      >
        {inLibrary ? t('add.done') : add.isPending ? t('add.pending') : t('add.submit')}
      </button>
    </li>
  )
}

function Library() {
  const library = useQuery({ queryKey: LIBRARY, queryFn: listMedia })

  return (
    <section aria-labelledby="library-title">
      <h2 id="library-title">{t('library.title')}</h2>
      {library.isPending && <p>{t('library.loading')}</p>}
      {library.isError && (
        <p role="alert" className="error">
          {t('library.error')}
        </p>
      )}
      {library.data?.length === 0 && <p>{t('library.empty')}</p>}
      <ul className="library">
        {library.data?.map(media => (
          <MediaRow key={media.id} media={media} />
        ))}
      </ul>
    </section>
  )
}

function MediaRow({ media }: { media: Media }) {
  // Specials (season 0) are not counted as a season of the series.
  const seasons = media.units.filter(unit => unit.kind === 'season' && unit.seasonNumber !== 0).length
  const episodes = media.units.filter(unit => unit.kind === 'episode' && unit.seasonNumber !== 0).length
  const details = [t(`library.kind.${media.kind}`), String(media.year ?? t('library.year.unknown'))]
  if (media.kind === 'series') {
    details.push(`${seasons} ${plural(seasons, 'library.seasons')}`, `${episodes} ${plural(episodes, 'library.episodes')}`)
  }

  return (
    <li>
      <span className="title">{media.title}</span>
      <span className="meta">{details.join(' · ')}</span>
    </li>
  )
}
