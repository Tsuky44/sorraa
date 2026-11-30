import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'

import { type NotificationSample, listNotificationSamples } from '../api/client'
import { formatDateTime, language, t } from '../i18n'
import { type EventTone, LEGEND } from '../notifications'
import { problemText } from './problem'

/** The shapes a message is shown in: Discord and Slack, an e-mail, the text of Telegram, Signal, Gotify and Pushover. */
const SHAPES = ['discord', 'email', 'text'] as const
type Shape = (typeof SHAPES)[number]

/** What the messages of the import tone are: the download, its import, then the end of it. */
const IMPORT_CAPTIONS = ['notifications.preview.during', 'notifications.preview.importing', 'notifications.preview.after'] as const

/** Up to this length, Discord puts a field beside the others, as the connector does. */
const INLINE_UP_TO = 40

/** The examples of the messages of a tone, as each service shows them (ADR 0053). */
export function NotificationPreview({ tone }: { tone: Exclude<EventTone, 'other'> }) {
  const [shape, setShape] = useState<Shape>('discord')
  const samples = useQuery({
    queryKey: ['notification-samples', language],
    queryFn: () => listNotificationSamples(language),
    staleTime: Infinity,
  })
  // An e-mail is never changed once sent: the step of a download that a followed message shows is no e-mail.
  const shown = (samples.data ?? []).filter(sample => sample.tone === tone && (shape !== 'email' || sample.progress === undefined))
  const mark = LEGEND.find(entry => entry.tone === tone)?.mark ?? ''

  return (
    <section className="notification-preview" aria-labelledby="notification-preview-title">
      <header>
        <h3 id="notification-preview-title">{t('notifications.preview.title')}</h3>
        <div className="segmented" role="group" aria-label={t('notifications.preview.shape')}>
          {SHAPES.map(name => (
            <button key={name} type="button" aria-current={shape === name ? 'true' : undefined} onClick={() => setShape(name)}>
              {t(`notifications.preview.${name}`)}
            </button>
          ))}
        </div>
      </header>
      {samples.isError && (
        <p role="alert" className="error">
          {problemText(samples.error)}
        </p>
      )}
      {samples.isPending && <p className="meta">{t('notifications.preview.loading')}</p>}
      {shown.map((sample, index) => (
        <figure key={`${sample.headline}-${index}`} className="preview-sample">
          {tone === 'import' && shown.length > 1 && <figcaption className="meta">{t(IMPORT_CAPTIONS[index] ?? 'notifications.preview.after')}</figcaption>}
          {shape === 'discord' && <DiscordMessage sample={sample} />}
          {shape === 'email' && <EmailMessage sample={sample} />}
          {shape === 'text' && <TextMessage sample={sample} mark={mark} />}
        </figure>
      ))}
      <p className="meta">{t(`notifications.preview.${shape}.hint`)}</p>
    </section>
  )
}

/** The title on one line, as a service that shows one title writes it. */
function titleOf(sample: NotificationSample): string {
  return sample.subject === undefined ? sample.headline : `${sample.headline} · ${sample.subject}`
}

/** What joins a name and what it names, in the language of the messages. */
const SEPARATOR = language === 'en' ? ': ' : ' : '

/** A message in a Discord channel: the event above the title, the details, the fields and the poster. */
function DiscordMessage({ sample }: { sample: NotificationSample }) {
  const title = sample.subject ?? sample.headline

  return (
    <div className="discord-message">
      <span className="discord-avatar" aria-hidden="true">
        s
      </span>
      <div className="discord-body">
        <p className="discord-head">
          <strong>sorraa</strong>
          <span className="discord-app">{t('notifications.preview.app')}</span>
          <time dateTime={sample.at}>{formatDateTime(sample.at)}</time>
        </p>
        <div className="discord-embed tone-surface" data-tone={sample.tone}>
          <div className="discord-embed-main">
            {sample.subject !== undefined && <p className="discord-author">{sample.headline}</p>}
            <p className="discord-title">
              {sample.link === undefined ? (
                title
              ) : (
                <a href={sample.link} target="_blank" rel="noreferrer">
                  {title}
                </a>
              )}
            </p>
            <Details sample={sample} />
            {sample.fields.length > 0 && (
              <dl className="discord-fields">
                {sample.fields.map(field => (
                  <div key={field.name} data-inline={field.value.length <= INLINE_UP_TO || undefined}>
                    <dt>{field.name}</dt>
                    <dd>{field.value}</dd>
                  </div>
                ))}
              </dl>
            )}
            <p className="discord-footer">sorraa · {formatDateTime(sample.at)}</p>
          </div>
          {sample.posterUrl !== undefined && <img className="discord-thumb" src={sample.posterUrl} alt="" loading="lazy" />}
        </div>
      </div>
    </div>
  )
}

/** A message as an e-mail: its subject, a band of its colour, the poster, the details and a button to the title. */
function EmailMessage({ sample }: { sample: NotificationSample }) {
  return (
    <div className="mail-preview">
      <p className="mail-subject">
        <span>{t('notifications.preview.subject')}</span> {titleOf(sample)}
      </p>
      <div className="mail-card">
        <p className="mail-banner tone-surface" data-tone={sample.tone}>
          {sample.headline}
        </p>
        <div className="mail-content">
          {sample.posterUrl !== undefined && <img src={sample.posterUrl} alt="" loading="lazy" />}
          <div>
            {sample.subject !== undefined && <p className="mail-title">{sample.subject}</p>}
            <Details sample={sample} />
            {sample.fields.length > 0 && (
              <dl className="mail-fields">
                {sample.fields.map(field => (
                  <div key={field.name}>
                    <dt>{field.name}</dt>
                    <dd>{field.value}</dd>
                  </div>
                ))}
              </dl>
            )}
            {sample.link !== undefined && (
              <a className="mail-button" href={sample.link} target="_blank" rel="noreferrer">
                {t('notifications.preview.open')}
              </a>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}

/** A message as text, for a service without colour: its mark before the title, then a line per detail. */
function TextMessage({ sample, mark }: { sample: NotificationSample; mark: string }) {
  const lines = [sample.episode, sample.release, sample.body, sample.progress].filter(line => line !== undefined)

  return (
    <div className="text-preview">
      <p>
        <strong>
          {mark} {titleOf(sample)}
        </strong>
      </p>
      {lines.map(line => (
        <p key={line}>{line}</p>
      ))}
      {sample.fields.map(field => (
        <p key={field.name}>
          {field.name}
          {SEPARATOR}
          {field.value}
        </p>
      ))}
    </div>
  )
}

/** The episode, the release, the body and the progress of a message, as Discord and the e-mail write them. */
function Details({ sample }: { sample: NotificationSample }) {
  return (
    <>
      {sample.episode !== undefined && (
        <p>
          <em>{sample.episode}</em>
        </p>
      )}
      {sample.release !== undefined && (
        <p>
          <code>{sample.release}</code>
        </p>
      )}
      {sample.body !== undefined && <p className="pre-line">{sample.body}</p>}
      {sample.progress !== undefined && <p>{sample.progress}</p>}
    </>
  )
}
