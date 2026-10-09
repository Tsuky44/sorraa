import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'

import { ApiError, type Media, addMovie, listMedia } from './api/client'
import { t } from './i18n'

const LIBRARY = ['media'] as const

export function App() {
  return (
    <>
      <header>
        <h1>{t('app.title')}</h1>
      </header>
      <main>
        <AddMovie />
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

function AddMovie() {
  const [tmdbId, setTmdbId] = useState('')
  const inputId = useId()
  const hintId = useId()
  const queryClient = useQueryClient()
  const add = useMutation({
    mutationFn: addMovie,
    onSuccess: () => {
      setTmdbId('')

      return queryClient.invalidateQueries({ queryKey: LIBRARY })
    },
  })

  function submit(event: FormEvent) {
    event.preventDefault()
    add.mutate(Number(tmdbId))
  }

  return (
    <section aria-labelledby="add-title">
      <h2 id="add-title">{t('add.title')}</h2>
      <form onSubmit={submit}>
        <label htmlFor={inputId}>{t('add.label')}</label>
        <input
          id={inputId}
          type="number"
          inputMode="numeric"
          min={1}
          step={1}
          required
          value={tmdbId}
          aria-describedby={hintId}
          onChange={event => setTmdbId(event.target.value)}
        />
        <button type="submit" disabled={add.isPending}>
          {add.isPending ? t('add.pending') : t('add.submit')}
        </button>
        <p id={hintId} className="hint">
          {t('add.hint')}
        </p>
      </form>
      <p role="alert" className="error">
        {add.isError ? problemText(add.error) : ''}
      </p>
    </section>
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
  return (
    <li>
      <span className="title">{media.title}</span>
      <span className="meta">
        {t(`library.kind.${media.kind}`)} · {media.year ?? t('library.year.unknown')}
      </span>
    </li>
  )
}
