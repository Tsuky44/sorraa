import { type ReactNode, useEffect, useState } from 'react'
import { Link } from 'react-router'

import type { Grab, ImportLoad } from '../api/client'
import { fill } from '../decision'
import {
  type Stage,
  type StepState,
  fileShareOf,
  importStepOf,
  progressOf,
  secondsSince,
  secondsUntil,
  spanText,
  stageOf,
  stepsOf,
  timesOf,
} from '../grabStage'
import { formatDateTime, language, plural, t } from '../i18n'

const timeFormat = new Intl.DateTimeFormat(language, { timeStyle: 'short' })

/** A moment of the server as people read it: its time alone on the day it is, with its date before. */
export function momentText(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value

  return date.toDateString() === new Date().toDateString() ? timeFormat.format(date) : formatDateTime(value)
}
import { formatDuration, formatSize, percent } from '../search'

/** The time of the browser, read again every second: what "3 s ago" counts from. */
export function useNow(every = 1000): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), every)

    return () => clearInterval(timer)
  }, [every])

  return now
}

const STEPS = ['client', 'download', 'import', 'library'] as const

/** The four steps of a grab, client, download, import and library, as dots on a line. */
export function Steps({ stage }: { stage: Stage }) {
  const states = stepsOf(stage)

  return (
    <ol className="grab-steps" aria-label={t('stage.steps')}>
      {STEPS.map((step, index) => {
        const state: StepState = states[index] ?? 'todo'

        return (
          <li key={step} data-state={state} title={`${t(`stage.step.${step}`)} : ${t(`stage.state.${state}`)}`}>
            <span className="visually-hidden">{`${t(`stage.step.${step}`)} : ${t(`stage.state.${state}`)}`}</span>
          </li>
        )
      })}
    </ol>
  )
}

/** The word of a stage: what the client is doing, when it says more than the status. */
export function stageText(grab: Grab, stage: Stage): string {
  const detail = grab.clientDetail
  if (detail !== undefined && (stage === 'downloading' || stage === 'client_queue')) return t(`stage.detail.${detail}`)
  // Stopped by the client on an error of its own: said, where "paused" would read as the user's doing.
  if (detail === 'error' && stage === 'paused') return t('stage.detail.error')

  return t(`stage.${stage}`)
}

/** The tint of a stage, as the pills of the interface give it. */
function toneOf(stage: Stage): { 'data-state'?: string; 'data-verdict'?: string; 'data-tone'?: string } {
  switch (stage) {
    case 'downloading':
      return { 'data-state': 'active' }
    case 'stalled':
    case 'paused':
    case 'import_retrying':
    case 'import_unplanned':
      return { 'data-state': 'stuck' }
    case 'import_waiting':
    case 'importing':
      return { 'data-tone': 'import' }
    case 'import_failed':
    case 'failed':
    case 'missing':
      return { 'data-verdict': 'rejected' }
    case 'imported':
      return { 'data-verdict': 'accepted' }
    default:
      return {}
  }
}

/** A stage as a pill; with onFilter, a click keeps the grabs of its status. */
export function StagePill({ grab, onFilter }: { grab: Grab; onFilter?: (status: Grab['status']) => void }) {
  const stage = stageOf(grab)
  if (onFilter !== undefined) {
    return (
      <button type="button" className="status value-status" {...toneOf(stage)} title={t('activity.value.status')} onClick={() => onFilter(grab.status)}>
        {stageText(grab, stage)}
      </button>
    )
  }

  return (
    <span className="status" {...toneOf(stage)}>
      {stageText(grab, stage)}
    </span>
  )
}

const shareFormat = new Intl.NumberFormat(language, { maximumFractionDigits: 2 })

/** A long span as people read it: days past two of them. */
function longSpan(seconds: number): string {
  const days = Math.floor(seconds / 86400)

  return days >= 2 ? fill(plural(days, 'stage.days'), { count: String(days) }) : formatDuration(seconds)
}

/** What the client says of the sources of a download, said for why it does not move. */
export function swarmText(grab: Grab): string[] {
  const parts: string[] = []
  const { seeds, swarmSeeds, peers, availability } = grab
  if (seeds !== undefined && swarmSeeds !== undefined) {
    parts.push(
      seeds === 0 && swarmSeeds === 0
        ? t('stage.why.sources.dead')
        : fill(plural(seeds, 'stage.why.sources'), { seeds: String(seeds), swarm: String(swarmSeeds) }),
    )
  }
  if (peers !== undefined && peers > 0) parts.push(fill(plural(peers, 'stage.why.peers'), { count: String(peers) }))
  if (availability !== undefined && availability < 1 && (seeds ?? 0) === 0 && !deadSwarm(grab)) {
    parts.push(fill(t('stage.why.availability'), { value: shareFormat.format(availability) }))
  }

  return parts
}

/** Whether nothing can come of a download: no source, connected or in the swarm. */
export function deadSwarm(grab: Grab): boolean {
  return grab.seeds === 0 && grab.swarmSeeds === 0
}

/** Where the actions on a failed import lead. */
function failureLink(grab: Grab): { to: string; label: string } | undefined {
  switch (grab.importFailure) {
    case 'path_not_found':
      return { to: '/settings/import', label: t('stage.action.mapping') }
    case 'share_unreachable':
      return { to: '/settings/shares', label: t('stage.action.shares') }
    case 'no_root_folder':
    case 'root_folder_gone':
    case 'version_gone':
      return { to: `/media/${grab.mediaId}`, label: t('stage.action.media') }
    default:
      return undefined
  }
}

/** Why a grab is where it is: what moves, what waits and for what, said at now. */
export function StageWhy({ grab, stage, imports, now }: { grab: Grab; stage: Stage; imports: ImportLoad | undefined; now: number }) {
  const client = grab.downloadClient
  const ago = (value: string) => spanText(secondsSince(value, now))

  switch (stage) {
    case 'sent': {
      const since = ago(grab.grabbedAt)

      return <Why>{since === undefined ? fill(t('stage.why.sent.now'), { client }) : fill(t('stage.why.sent'), { client, ago: since })}</Why>
    }
    case 'client_queue':
      return <Why>{fill(t(grab.clientDetail === undefined ? 'stage.why.client_queue' : `stage.why.${grab.clientDetail}`), { client })}</Why>
    case 'downloading': {
      if (grab.clientDetail !== undefined) return <Why>{fill(t(`stage.why.${grab.clientDetail}`), { client })}</Why>
      const parts = [percent(grab.progress)]
      if (grab.speed > 0) parts.push(fill(t('stage.why.speed'), { speed: formatSize(grab.speed) }))
      if (grab.sizeLeft > 0) parts.push(fill(t('stage.why.left'), { left: formatSize(grab.sizeLeft) }))
      parts.push(grab.etaSeconds === undefined ? t('stage.why.eta.unknown') : fill(t('stage.why.eta'), { time: longSpan(grab.etaSeconds) }))

      return <Why>{parts.join(' · ')}</Why>
    }
    case 'stalled': {
      const parts: string[] = []
      if (grab.lastActivityAt !== undefined) {
        const quiet = secondsSince(grab.lastActivityAt, now)
        if (spanText(quiet) !== undefined) parts.push(fill(t('stage.why.quiet'), { span: longSpan(quiet) }))
      } else if (grab.progress === 0) {
        parts.push(t('stage.why.quiet.never'))
      }
      parts.push(...swarmText(grab))

      return parts.length > 0 ? <Why>{parts.join(' · ')}</Why> : null
    }
    case 'paused':
      return <Why>{fill(t(grab.clientDetail === 'error' ? 'stage.why.error' : 'stage.why.paused'), { client })}</Why>
    case 'import_waiting': {
      if (grab.status === 'import_failed') return <Why>{t('stage.why.import_relaunched')}</Why>
      const since = grab.statusSince === undefined ? undefined : ago(grab.statusSince)
      const running = imports?.running ?? 0
      const atOnce = imports?.atOnce ?? 2
      if (running >= atOnce) {
        return <Why>{fill(t('stage.why.import_waiting'), { ago: since ?? '0 s', running: String(running), atOnce: String(atOnce) })}</Why>
      }

      return <Why>{since === undefined ? t('stage.why.import_starting.now') : fill(t('stage.why.import_starting'), { ago: since })}</Why>
    }
    case 'importing': {
      const progress = grab.importProgress
      if (progress === undefined) return <Why>{t('stage.why.importing.preparing')}</Why>

      return (
        <Why>
          <ImportLines grab={grab} />
          {progress.current !== undefined && (
            <>
              <br />
              <code>{progress.current}</code>
            </>
          )}
        </Why>
      )
    }
    case 'import_retrying': {
      const job = grab.importJob

      return (
        <Why>
          {fill(t('stage.why.import_retrying'), {
            error: job?.lastError ?? '',
            failed: fill(plural(job?.attempts ?? 0, 'stage.why.import_retrying.failed'), { count: String(job?.attempts ?? 0) }),
            time: job?.nextTryAt === undefined ? '' : momentText(job.nextTryAt),
          })}
        </Why>
      )
    }
    case 'import_unplanned':
      return <Why>{t('stage.why.import_unplanned')}</Why>
    case 'import_failed':
      return (
        <Why>
          {grab.importFailure !== undefined && (
            <>
              <b>{t(`importfailure.${grab.importFailure}`)}</b> : {t(`importfailure.${grab.importFailure}.hint`)}
              <br />
            </>
          )}
          {grab.message !== undefined &&
            (grab.importFailure === undefined ? (
              <span className="faint-detail">{grab.message}</span>
            ) : (
              <details className="faint-detail">
                <summary>{t('stage.why.detail')}</summary>
                {grab.message}
              </details>
            ))}
        </Why>
      )
    case 'imported': {
      const progress = grab.importProgress

      return progress === undefined ? null : (
        <Why>{fill(plural(progress.files, 'stage.why.imported'), { count: String(progress.files), size: formatSize(progress.bytes) })}</Why>
      )
    }
    case 'unneeded':
      return (
        <Why>
          {t('stage.why.unneeded')}
          {grab.message !== undefined && (
            <details className="faint-detail">
              <summary>{t('stage.why.detail')}</summary>
              {grab.message}
            </details>
          )}
        </Why>
      )
    case 'failed':
      return grab.message === undefined ? null : <Why>{grab.message}</Why>
    case 'missing':
      return <Why>{grab.message ?? t('stage.why.missing')}</Why>
  }
}

/** How long something took, to the second under an hour: 8 s, 4 min 12 s, 1 h 05 min, then in days and hours. */
export function tookText(seconds: number): string {
  const whole = Math.floor(seconds)
  const two = (value: number) => String(value).padStart(2, '0')
  if (whole < 60) return `${whole} s`
  if (whole < 3600) return `${Math.floor(whole / 60)} min ${two(whole % 60)} s`
  if (whole < 48 * 3600) return `${Math.floor(whole / 3600)} h ${two(Math.floor((whole % 3600) / 60))} min`

  return fill(t('stage.time.days'), { days: String(Math.floor(whole / 86400)), hours: String(Math.floor((whole % 86400) / 3600)) })
}

/** The times of a grab on a line: its wait, its download, its import, the whole (ADR 0086). */
export function GrabTimes({ grab, now }: { grab: Grab; now: number }) {
  const times = timesOf(grab, now)
  if (times.length === 0) return null

  return (
    <dl className="grab-times" aria-label={t('stage.time.label')}>
      {times.map(({ kind, seconds, running }) => (
        <div key={kind} data-kind={kind} data-running={running || undefined}>
          <dt>{t(`stage.time.${kind}`)}</dt>
          <dd>{running ? fill(t('stage.time.running'), { time: tookText(seconds) }) : tookText(seconds)}</dd>
        </div>
      ))}
    </dl>
  )
}

/** How far an import is: how fast it copies and what is left, then, for several files, the one under way. */
export function ImportLines({ grab }: { grab: Grab }) {
  const progress = grab.importProgress
  if (progress === undefined) return null
  const step = importStepOf(grab)
  const fileShare = fileShareOf(grab)
  const total = [
    fill(t('stage.why.importing.total'), { done: formatSize(progress.bytesDone) || t('stage.why.importing.nothing'), bytes: formatSize(progress.bytes) }),
  ]
  if (step === 'copying' && (progress.speed ?? 0) > 0) total.push(fill(t('stage.why.speed'), { speed: formatSize(progress.speed ?? 0) }))
  if (step === 'copying' && progress.etaSeconds !== undefined) total.push(fill(t('stage.why.importing.eta'), { time: longSpan(progress.etaSeconds) }))

  return (
    <>
      <b className={step === 'stuck' ? 'import-stuck' : undefined}>{importStepText(grab)}</b> · {total.join(' · ')}
      {progress.files > 1 && (
        <>
          <br />
          {fill(t('stage.why.importing.file'), { file: String(Math.min(progress.filesDone + 1, progress.files)), files: String(progress.files) })}
          {fileShare !== undefined &&
            ` · ${percent(fileShare)} (${fill(t('stage.why.importing.total'), {
              done: formatSize(progress.currentBytesDone ?? 0) || t('stage.why.importing.nothing'),
              bytes: formatSize(progress.currentBytes ?? 0),
            })})`}
        </>
      )}
    </>
  )
}

/** What an import is doing, in a few words. */
export function importStepText(grab: Grab): string {
  const step = importStepOf(grab)

  return fill(t(`stage.import.${step}`), { span: longSpan(grab.importProgress?.idleSeconds ?? 0) })
}

function Why({ children }: { children: ReactNode }) {
  return <div className="stage-why">{children}</div>
}

/** Since when a grab is in its stage, or how far a stalled one got, beside its pill. */
export function stageSince(grab: Grab, stage: Stage): string | undefined {
  if (stage === 'stalled' || stage === 'paused') return fill(t('stage.at'), { percent: percent(grab.progress) })
  if (['downloading', 'importing', 'sent', 'import_waiting'].includes(stage) || grab.statusSince === undefined) return undefined

  return fill(t('stage.since'), { time: momentText(grab.statusSince) })
}

/** What can be done from the stage of a grab: import it again, fix what failed it, give up on a dead download. */
export function StageActions({
  grab,
  stage,
  pending,
  onImport,
  onGiveUp,
}: {
  grab: Grab
  stage: Stage
  pending: boolean
  onImport: (grab: Grab) => void
  onGiveUp: (grab: Grab) => void
}) {
  const link = stage === 'import_failed' ? failureLink(grab) : undefined
  const canImport = stage === 'import_failed' || stage === 'import_unplanned'
  const canGiveUp = stage === 'stalled' && deadSwarm(grab)
  if (!canImport && !canGiveUp) return null

  return (
    <div className="stage-actions">
      {link !== undefined && (
        <Link className="button quiet" to={link.to}>
          {link.label}
        </Link>
      )}
      {canImport && (
        <button type="button" disabled={pending} onClick={() => onImport(grab)}>
          {t(stage === 'import_failed' ? 'stage.action.retry' : 'stage.action.import')}
        </button>
      )}
      {canGiveUp && (
        <button type="button" className="quiet" disabled={pending} onClick={() => onGiveUp(grab)}>
          {t('stage.action.giveup')}
        </button>
      )}
    </div>
  )
}

/** When the client was last heard about a grab followed and when it is next asked, at now. */
export function FollowText({ grab, stage, watched, now }: { grab: Grab; stage: Stage; watched: boolean; now: number }) {
  if (stage === 'importing') {
    const step = importStepOf(grab)
    const idle = spanText(grab.importProgress?.idleSeconds ?? 0)
    if (step === 'copying') {
      return <span className="meta">{idle === undefined ? t('stage.follow.written.now') : fill(t('stage.follow.written'), { ago: idle })}</span>
    }

    return <span className={step === 'stuck' ? 'import-stuck' : 'meta'}>{importStepText(grab)}</span>
  }
  if (!['sent', 'client_queue', 'downloading', 'stalled', 'paused'].includes(stage)) return <span className="meta">—</span>
  const heard = grab.updatedAt === undefined ? undefined : spanText(secondsSince(grab.updatedAt, now))
  const next = grab.nextCheckAt === undefined ? undefined : spanText(secondsUntil(grab.nextCheckAt, now))

  return (
    <span className="follow">
      {grab.updatedAt === undefined ? t('stage.follow.never') : heard === undefined ? t('stage.follow.heard.now') : fill(t('stage.follow.heard'), { ago: heard })}
      <br />
      <span className={watched ? 'follow-close' : 'meta'}>
        {watched ? t('stage.follow.watched') : next === undefined ? t('stage.follow.next.pass') : fill(t('stage.follow.next'), { span: next })}
      </span>
    </span>
  )
}

/** The bar of a grab: its download, or its import once it runs. */
export function StageBar({ grab, stage }: { grab: Grab; stage: Stage }) {
  const { share, of } = progressOf(grab)
  const tone =
    of === 'import'
      ? stage === 'import_failed'
        ? 'bad'
        : importStepOf(grab) === 'stuck'
          ? 'stuck'
          : 'import'
      : stage === 'stalled' || stage === 'paused'
        ? 'stuck'
        : grab.progress >= 1
          ? 'done'
          : undefined

  return (
    <span className="stage-bar">
      <progress max={1} value={share} data-tone={tone} aria-label={`${grab.releaseName} : ${percent(share)}`} />
      <span className="ratio">{percent(share)}</span>
    </span>
  )
}

/** Where a grab stands in full, under its row: when it was taken, its stage, the news of its client, what comes next. */
export function StageTimeline({ grab, now }: { grab: Grab; now: number }) {
  const stage = stageOf(grab)
  const followed = ['sent', 'client_queue', 'downloading', 'stalled', 'paused'].includes(stage)
  const swarm = swarmText(grab)
  const nextStep =
    ['imported', 'unneeded', 'failed', 'missing'].includes(stage)
      ? undefined
      : followed
        ? 'stage.timeline.next.download'
        : stage === 'importing'
          ? 'stage.timeline.next.library'
          : 'stage.timeline.next.import'
  const next = grab.nextCheckAt === undefined ? undefined : spanText(secondsUntil(grab.nextCheckAt, now))

  return (
    <dl className="stage-timeline">
      {grab.requestedAt !== undefined && (
        <>
          <dt data-state="done">{t('stage.timeline.requested')}</dt>
          <dd>{momentText(grab.requestedAt)}</dd>
        </>
      )}
      <dt data-state="done">{t('stage.timeline.taken')}</dt>
      <dd>
        {momentText(grab.grabbedAt)}{' '}
        <span className="meta">{fill(t('stage.timeline.taken.by'), { indexer: grab.indexer, client: grab.downloadClient })}</span>
      </dd>
      {grab.downloadedAt !== undefined && (
        <>
          <dt data-state="done">{t('stage.timeline.downloaded')}</dt>
          <dd>{momentText(grab.downloadedAt)}</dd>
        </>
      )}
      {grab.importStartedAt !== undefined && (
        <>
          <dt data-state="done">{t('stage.timeline.import')}</dt>
          <dd>{momentText(grab.importStartedAt)}</dd>
        </>
      )}
      <dt data-state={stepsOf(stage).find(state => state !== 'done' && state !== 'todo') ?? 'done'}>{t('stage.timeline.now')}</dt>
      <dd>
        {stageText(grab, stage)} {stageSince(grab, stage) !== undefined && <span className="meta">{stageSince(grab, stage)}</span>}
      </dd>
      {followed && grab.updatedAt !== undefined && (
        <>
          <dt>{t('stage.timeline.heard')}</dt>
          <dd>
            {fill(t('stage.timeline.heard.at'), {
              time: momentText(grab.updatedAt),
              next: next === undefined ? t('stage.follow.next.pass') : fill(t('stage.follow.next'), { span: next }),
            })}
          </dd>
        </>
      )}
      {grab.lastActivityAt !== undefined && (
        <>
          <dt>{t('stage.timeline.activity')}</dt>
          <dd>{momentText(grab.lastActivityAt)}</dd>
        </>
      )}
      {swarm.length > 0 && (
        <>
          <dt>{t('stage.timeline.swarm')}</dt>
          <dd>{swarm.join(' · ')}</dd>
        </>
      )}
      {nextStep !== undefined && (
        <>
          <dt data-state="todo">{t('stage.timeline.next')}</dt>
          <dd className="meta">{t(nextStep)}</dd>
        </>
      )}
    </dl>
  )
}
