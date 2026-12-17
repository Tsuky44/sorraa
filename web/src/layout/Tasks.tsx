import { type QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { Link } from 'react-router'

import {
  type LibraryRenameRun,
  type LibraryTidyDeletionRun,
  type LibraryTidyScan,
  type TrashCopy,
  getLatestLibraryRename,
  getLatestLibraryTidyDeletion,
  getLatestLibraryTidyScan,
  stopLibraryRename,
  stopLibraryTidyDeletion,
} from '../api/client'
import { fill } from '../decision'
import { language, plural, t } from '../i18n'
import { LIBRARY, formatSize } from '../library'
import { problemText } from '../pages/problem'
import { formatDuration, percent } from '../search'
import {
  type JournalFilter,
  type TaskKind,
  RENAME_RUN,
  TIDY_DELETION,
  TIDY_SCAN,
  changedParts,
  closeTask,
  copyShare,
  deletionRemaining,
  deletionShare,
  dismissTask,
  filterJournal,
  openTask,
  pillKeptFor,
  pacePerSecond,
  refreshWhileRunning,
  renameStepMs,
  showsPill,
  useTasks,
  watchTask,
} from '../tasks'
import { TIDY_CATEGORIES, TIDY_STEPS, foundCategories, renameItemKey, renameRunRemaining, renameRunShare, scanFolders, scanShare } from '../tidy'
import { SYSTEM_HEALTH } from '../visibility'
import { Icon, type IconName } from './Icon'
import { useModal } from './modal'

const counted = new Intl.NumberFormat(language)
const decimal = new Intl.NumberFormat(language, { maximumFractionDigits: 1 })

type Tone = 'ok' | 'warn' | 'danger'

/** One line of the journal of a task: an item done, or failed. */
interface Entry {
  key: string
  ok: boolean
  title: string
  link?: string
  from?: string
  to?: string
  detail?: string
}

/** A task as its window and its pill show it, whatever it does. */
interface TaskView {
  kind: TaskKind
  id: number
  icon: IconName
  title: string
  status: 'running' | 'done' | 'stopped' | 'failed'
  stopping: boolean
  steps: { key: string; label: string; state: 'done' | 'now' | 'later' }[]
  share: number
  ratio: string
  elapsedMs: number
  remaining?: number
  pace?: string
  tiles: { label: string; value: string; tone?: Tone }[]
  current?: {
    title?: string
    link?: string
    from?: string
    to?: string
    /** How long the item under way has taken, in milliseconds. */
    takenMs?: number
    /** The copy of the item to the trash, its disk being full (ADR 0077). */
    copy?: { share?: number; text: string }
  }
  journal?: Entry[]
  extra?: ReactNode
  outcome?: string
  stoppable: boolean
}

function paceText(done: number, stepMs: number, unit: 'files' | 'items'): string | undefined {
  const pace = pacePerSecond(done, stepMs)
  if (pace === undefined) return undefined
  if (pace >= 1) return fill(t(`task.pace.${unit}.second`), { count: decimal.format(pace) })

  return fill(t(`task.pace.${unit}.minute`), { count: decimal.format(pace * 60) })
}

function renameReason(reason: string | undefined): string | undefined {
  if (reason === undefined || reason === '') return undefined
  if (reason === 'destination_exists' || reason === 'collision' || reason === 'source_missing') return t(`rename.reason.${reason}`)

  return reason
}

function renameView(run: LibraryRenameRun): TaskView {
  const steps = run.apply ? (['library', 'check', 'rename'] as const) : (['library', 'check'] as const)
  const reached = (steps as readonly string[]).indexOf(run.step)
  const report = run.report
  const tiles: TaskView['tiles'] = run.apply
    ? [
        { label: t('task.rename.renamed'), value: counted.format(run.renamed), tone: 'ok' },
        { label: t('task.rename.movies'), value: counted.format(run.movies) },
        { label: t('task.rename.series'), value: counted.format(run.series) },
        { label: t('task.rename.episodes'), value: counted.format(run.episodes) },
        { label: t('task.failed'), value: counted.format(run.failed), tone: run.failed > 0 ? 'danger' : undefined },
      ]
    : report === undefined
      ? []
      : [
          { label: t('task.rename.ready'), value: counted.format(report.ready), tone: 'ok' },
          { label: t('task.rename.unchanged'), value: counted.format(report.unchanged) },
          { label: t('task.rename.conflicts'), value: counted.format(report.conflicts), tone: report.conflicts > 0 ? 'warn' : undefined },
          { label: t('task.rename.missing'), value: counted.format(report.missing), tone: report.missing > 0 ? 'warn' : undefined },
        ]
  let outcome: string | undefined
  if (run.status === 'failed') outcome = fill(t('rename.progress.failed'), { error: run.error ?? '' })
  else if (run.status === 'stopped')
    outcome =
      report !== undefined && report.applied
        ? fill(t('rename.stopped.summary'), { renamed: String(report.renamed), failed: String(report.failed) })
        : t(run.apply ? 'rename.stopped.before' : 'rename.stopped.preview')
  else if (run.status === 'done')
    outcome = run.apply
      ? fill(t('rename.applied.summary'), { renamed: String(run.renamed), failed: String(run.failed) })
      : fill(t('task.rename.checked'), { ready: counted.format(report?.ready ?? 0) })

  return {
    kind: 'rename',
    id: run.id,
    icon: 'rename',
    title: t(run.apply ? 'task.rename.title' : 'task.rename.preview'),
    status: run.status,
    stopping: run.stopping,
    steps: steps.map((step, at) => ({
      key: step,
      label: t(`rename.step.${step}`),
      state: run.status !== 'running' || at < reached ? 'done' : at === reached ? 'now' : 'later',
    })),
    share: renameRunShare(run),
    ratio: fill(t(`rename.progress.${run.step}`), { done: counted.format(run.done), total: counted.format(run.total) }),
    elapsedMs: run.durationMs,
    remaining: renameRunRemaining(run),
    pace: run.step === 'rename' && run.status === 'running' ? paceText(run.done, renameStepMs(run), 'files') : undefined,
    tiles,
    current:
      run.current === undefined
        ? undefined
        : { title: run.current.mediaTitle, link: `/media/${run.current.mediaId}`, from: run.current.from, to: run.current.to },
    journal: run.apply
      ? run.recent.map(item => ({
          key: renameItemKey(item),
          ok: item.status === 'renamed',
          title: item.mediaTitle,
          link: `/media/${item.mediaId}`,
          from: item.from,
          to: item.to,
          detail: renameReason(item.reason),
        }))
      : undefined,
    outcome,
    stoppable: run.status === 'running',
  }
}

function tookText(ms: number): string {
  return ms < 1000 ? t('task.underSecond') : formatDuration(ms / 1000)
}

function trashCopyView(copy: TrashCopy): { share?: number; text: string } {
  const written = formatSize(copy.written)
  let text = fill(t('task.deletion.copyingSize'), { written })
  if (copy.flushing) text = t('task.deletion.flushing')
  else if (copy.size > 0) text = fill(t('task.deletion.copying'), { written, size: formatSize(copy.size) })

  return { share: copyShare(copy), text }
}

function deletionView(run: LibraryTidyDeletionRun): TaskView {
  const freed = formatSize(run.bytesFreed)
  let outcome: string | undefined
  if (run.status !== 'running') {
    const summary = fill(plural(run.deleted, 'tidy.deleted.summary'), { count: counted.format(run.deleted), size: freed })
    outcome = run.status === 'stopped' ? `${t('task.deletion.stopped')} ${summary}` : summary
    if (run.copied > 0) outcome += ` ${fill(plural(run.copied, 'task.deletion.copiedSummary'), { count: counted.format(run.copied) })}`
    if (run.failed > 0) outcome += ` ${fill(t('task.deletion.failures'), { count: counted.format(run.failed) })}`
  }

  return {
    kind: 'deletion',
    id: run.id,
    icon: 'trash',
    title: t(run.permanent ? 'task.deletion.permanent' : 'task.deletion.title'),
    status: run.status,
    stopping: run.stopping,
    steps: [],
    share: deletionShare(run),
    ratio: fill(t('task.deletion.ratio'), { done: counted.format(run.done), total: counted.format(run.total) }),
    elapsedMs: run.durationMs,
    remaining: deletionRemaining(run),
    pace: run.status === 'running' ? paceText(run.done, run.durationMs, 'items') : undefined,
    tiles: [
      { label: t('task.deletion.deleted'), value: counted.format(run.deleted), tone: 'ok' },
      { label: t('task.deletion.replaced'), value: counted.format(run.replaced) },
      { label: t('task.deletion.freed'), value: freed },
      ...(run.copied > 0 ? [{ label: t('task.deletion.copied'), value: counted.format(run.copied), tone: 'warn' as const }] : []),
      { label: t('task.failed'), value: counted.format(run.failed), tone: run.failed > 0 ? 'danger' : undefined },
    ],
    current:
      run.current === undefined
        ? undefined
        : {
            from: run.current.path,
            takenMs: run.currentDurationMs,
            copy: run.copy === undefined ? undefined : trashCopyView(run.copy),
          },
    journal: run.recent.map(entry => ({
      key: `${entry.rootFolderId}:${entry.path}`,
      ok: entry.error === undefined,
      title: entry.path.split('/').pop() ?? entry.path,
      from: entry.path,
      detail: [
        entry.error ?? (entry.replaced ? t('task.deletion.replacedOne') : entry.bytesFreed > 0 ? formatSize(entry.bytesFreed) : undefined),
        entry.copied ? t('task.deletion.copiedOne') : undefined,
        tookText(entry.durationMs),
      ]
        .filter(part => part !== undefined)
        .join(' · '),
    })),
    outcome,
    stoppable: run.status === 'running',
  }
}

function scanView(scan: LibraryTidyScan): TaskView {
  const reached = (TIDY_STEPS as readonly string[]).indexOf(scan.step)
  const folders = scanFolders(scan)
  const found = foundCategories(scan.found, TIDY_CATEGORIES)
  const total = found.reduce((sum, { count }) => sum + count, 0)

  return {
    kind: 'scan',
    id: scan.id,
    icon: 'tidy',
    title: t('task.scan.title'),
    status: scan.status,
    stopping: false,
    steps: TIDY_STEPS.map((step, at) => ({
      key: step,
      label: step === 'library' && at < reached ? fill(t('tidy.step.library.done'), { count: counted.format(scan.mediaRead) }) : t(`tidy.step.${step}`),
      state: scan.status !== 'running' || at < reached ? 'done' : at === reached ? 'now' : 'later',
    })),
    share: scanShare(scan),
    ratio:
      scan.step === 'library'
        ? fill(t('tidy.progress.media'), { count: counted.format(scan.mediaRead) })
        : fill(t('tidy.progress.folders'), { done: counted.format(folders.done), total: counted.format(folders.total) }),
    elapsedMs: scan.durationMs,
    tiles: [
      ...found.map(({ category, count }) => ({ label: t(`tidy.category.${category}`), value: counted.format(count) })),
      { label: t('task.scan.freeable'), value: formatSize(scan.foundBytes), tone: 'ok' as const },
    ],
    current: scan.current === undefined ? undefined : { from: scan.current },
    extra: scan.roots.length > 0 ? <ScanRoots scan={scan} /> : undefined,
    outcome:
      scan.status === 'failed'
        ? fill(t('tidy.progress.failed'), { error: scan.error ?? '' })
        : scan.status === 'done'
          ? fill(plural(total, 'tidy.stats.found'), { count: counted.format(total), size: formatSize(scan.foundBytes) })
          : undefined,
    stoppable: false,
  }
}

/** How far a scan has read each root folder. */
function ScanRoots({ scan }: { scan: LibraryTidyScan }) {
  return (
    <ul className="tidy-scan-roots">
      {scan.roots.map(root => {
        const complete = !root.skipped && root.foldersDone === root.folders
        const share = root.skipped ? 0 : root.folders === 0 ? 1 : root.foldersDone / root.folders

        return (
          <li key={root.rootFolderId}>
            <span className="path" title={root.path}>
              <bdi>{root.path}</bdi>
            </span>
            <span className="bar" data-complete={complete}>
              <span style={{ width: `${share * 100}%` }} />
            </span>
            <span className="ratio">
              {root.skipped ? t('tidy.progress.skipped') : `${counted.format(root.foldersDone)} / ${counted.format(root.folders)}`}
              {complete && <Icon name="check" size={12} />}
            </span>
            <span className="ratio tidy-scan-files">{fill(t('tidy.progress.files'), { count: counted.format(root.files) })}</span>
          </li>
        )
      })}
    </ul>
  )
}

/** What the end of a run changes elsewhere: the lists it touched are read again. */
function refreshAfter(queryClient: QueryClient, kind: TaskKind) {
  if (kind === 'scan') {
    void queryClient.invalidateQueries({ queryKey: ['library', 'tidy-schedule'] })

    return
  }
  void queryClient.invalidateQueries({ queryKey: LIBRARY })
  void queryClient.invalidateQueries({ queryKey: SYSTEM_HEALTH })
  if (kind === 'deletion') {
    // The server leaves out of the report of the scan what was removed.
    void queryClient.invalidateQueries({ queryKey: TIDY_SCAN })
    void queryClient.invalidateQueries({ queryKey: ['trash'] })
  }
}

/** Notes a run seen running, and reads again what its end changes once it ends. */
function useFollow(kind: TaskKind, run: { id: number; status: string; apply?: boolean } | null | undefined) {
  const queryClient = useQueryClient()
  const tasks = useTasks()
  const id = run?.id
  const running = run?.status === 'running'
  const ended = run !== null && run !== undefined && !running && tasks.watched[kind] === run.id
  const touches = kind !== 'rename' || run?.apply === true

  useEffect(() => {
    if (running && id !== undefined) watchTask(kind, id)
  }, [kind, id, running])
  useEffect(() => {
    if (ended && touches) refreshAfter(queryClient, kind)
  }, [ended, touches, kind, queryClient])
}

/** The pill of a task: how far it is while it runs, then how it ended, for a few seconds when it ended well. */
function TaskPill({ view }: { view: TaskView }) {
  const { kind, id, status } = view
  useEffect(() => {
    const kept = pillKeptFor(status)
    if (kept === undefined) return
    const timer = window.setTimeout(() => dismissTask(kind, id), kept)

    return () => window.clearTimeout(timer)
  }, [kind, id, status])

  return (
    <li className="task-pill" data-status={status}>
      <button type="button" className="task-pill-open" onClick={() => openTask(kind)} title={t('task.open')}>
        <span className="task-pill-icon" aria-hidden="true">
          {status === 'running' ? <span className="task-spinner" /> : <Icon name={status === 'done' ? 'check' : 'info'} size={14} />}
        </span>
        <span className="task-pill-text">
          <strong>{view.title}</strong>
          <span className="meta">{status === 'running' ? `${percent(view.share)} · ${view.ratio}` : t(`task.status.${status}`)}</span>
        </span>
        {status === 'running' && (
          <span className="task-pill-bar" aria-hidden="true">
            <span style={{ width: `${view.share * 100}%` }} />
          </span>
        )}
      </button>
      {status !== 'running' && (
        <button type="button" className="icon-button task-pill-close" aria-label={t('task.dismiss')} onClick={() => dismissTask(kind, id)}>
          <Icon name="close" size={14} />
        </button>
      )}
    </li>
  )
}

/**
 * The long tasks of the server, on every screen (ADR 0075): a pill at the
 * bottom of the screen for each that runs, or ended while watched, and the
 * window of the one opened, with how far it has come and what it did.
 */
export function TaskCenter() {
  const tasks = useTasks()
  const rename = useQuery({ queryKey: RENAME_RUN, queryFn: getLatestLibraryRename, refetchInterval: refreshWhileRunning })
  const scan = useQuery({ queryKey: TIDY_SCAN, queryFn: getLatestLibraryTidyScan, refetchInterval: refreshWhileRunning })
  const deletion = useQuery({ queryKey: TIDY_DELETION, queryFn: getLatestLibraryTidyDeletion, refetchInterval: refreshWhileRunning })
  useFollow('rename', rename.data)
  useFollow('scan', scan.data)
  useFollow('deletion', deletion.data)

  const views: TaskView[] = []
  if (rename.data) views.push(renameView(rename.data))
  if (scan.data) views.push(scanView(scan.data))
  if (deletion.data) views.push(deletionView(deletion.data))
  const pills = views.filter(view => showsPill(tasks, view.kind, view) && tasks.open !== view.kind)
  const opened = views.find(view => view.kind === tasks.open)

  return (
    <>
      {pills.length > 0 && (
        <ul className="task-pills" aria-label={t('task.pills')}>
          {pills.map(view => (
            <TaskPill key={view.kind} view={view} />
          ))}
        </ul>
      )}
      {opened !== undefined && <TaskWindow key={opened.kind} view={opened} />}
    </>
  )
}

/** The part of a name that changes, marked: what goes in the old one, what comes in the new one. */
function ChangedName({ from, to }: { from: string; to: string }) {
  const parts = changedParts(from, to)

  return (
    <div className="task-names">
      <div className="path task-name-from" title={from}>
        {parts.before}
        <del>{parts.removed}</del>
        {parts.after}
      </div>
      <div className="path task-name-to" title={to}>
        <Icon name="forward" size={12} />
        {parts.before}
        <ins>{parts.added}</ins>
        {parts.after}
      </div>
    </div>
  )
}

const JOURNAL_FILTERS = ['all', 'ok', 'failed'] as const satisfies readonly JournalFilter[]

/** The window of a task: where it is, what it did so far, the item it is on, and what it went through. */
function TaskWindow({ view }: { view: TaskView }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const id = useId()
  const queryClient = useQueryClient()
  const [filter, setFilter] = useState<JournalFilter>('all')
  useModal(dialog)
  const stop = useMutation({
    mutationFn: async (): Promise<unknown> => (view.kind === 'rename' ? stopLibraryRename(view.id) : stopLibraryTidyDeletion(view.id)),
    onSuccess: data => queryClient.setQueryData(view.kind === 'rename' ? RENAME_RUN : TIDY_DELETION, data),
  })
  const running = view.status === 'running'
  const stopping = view.stopping || stop.isPending
  const journal = view.journal === undefined ? undefined : filterJournal(view.journal, filter)
  const failures = view.journal?.filter(entry => !entry.ok).length ?? 0

  return (
    <dialog ref={dialog} className="search-dialog task-dialog" aria-labelledby={`${id}-title`} onClose={closeTask}>
      <header>
        <div className="task-dialog-title">
          <Icon name={view.icon} size={18} />
          <h2 id={`${id}-title`}>{view.title}</h2>
          <span className="status" data-severity={view.status === 'failed' ? 'error' : view.status === 'stopped' ? 'warning' : 'info'}>
            {stopping && running ? t('rename.stopping') : t(`task.status.${view.status}`)}
          </span>
        </div>
        <button type="button" className="icon-button" aria-label={t('task.minimize')} title={t('task.minimize')} onClick={() => dialog.current?.close()}>
          <Icon name="chevronDown" />
        </button>
      </header>
      <div className="dialog-body task-body" aria-live="polite">
        {view.steps.length > 0 && (
          <ol className="tidy-steps">
            {view.steps.map(step => (
              <li key={step.key} data-state={step.state}>
                {step.state === 'done' && <Icon name="check" size={12} />}
                {step.label}
              </li>
            ))}
          </ol>
        )}

        <div className="task-progress">
          <strong className="task-percent">{percent(view.share)}</strong>
          <div className="task-progress-text">
            <span
              className="bar"
              data-running={running}
              role="progressbar"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.floor(view.share * 100)}
              aria-valuetext={percent(view.share)}
            >
              <span style={{ width: `${view.share * 100}%` }} />
            </span>
            <p className="task-facts">
              <span>{view.ratio}</span>
              <span>{fill(t(running ? 'task.elapsed' : 'task.took'), { duration: formatDuration(view.elapsedMs / 1000) })}</span>
              {view.remaining !== undefined && <span>{fill(t('rename.progress.remaining'), { duration: formatDuration(view.remaining) })}</span>}
              {view.pace !== undefined && <span>{view.pace}</span>}
            </p>
          </div>
        </div>

        {view.tiles.length > 0 && (
          <dl className="task-tiles">
            {view.tiles.map(tile => (
              <div key={tile.label} className="task-tile" data-tone={tile.tone}>
                <dt>{tile.label}</dt>
                <dd>{tile.value}</dd>
              </div>
            ))}
          </dl>
        )}

        {view.outcome !== undefined && (
          <p role="status" className={view.status === 'failed' ? 'error' : 'notice'}>
            {view.outcome}
          </p>
        )}
        {stop.isError && <p className="error">{problemText(stop.error)}</p>}
        {stopping && running && <p className="meta">{t(view.kind === 'rename' ? 'rename.stopping.hint' : 'task.deletion.stopping')}</p>}

        {running && view.current !== undefined && (
          <section className="task-current" aria-label={t('task.current')}>
            <h3>
              <span className="task-spinner" aria-hidden="true" />
              {t('task.current')}
              {view.current.title !== undefined &&
                (view.current.link === undefined ? (
                  <strong>{view.current.title}</strong>
                ) : (
                  <Link to={view.current.link} onClick={() => dialog.current?.close()}>
                    {view.current.title}
                  </Link>
                ))}
              {view.current.takenMs !== undefined && (
                <span className="task-current-taken">{fill(t('task.elapsed'), { duration: tookText(view.current.takenMs) })}</span>
              )}
            </h3>
            {view.current.to !== undefined && view.current.from !== undefined ? (
              <ChangedName from={view.current.from} to={view.current.to} />
            ) : (
              view.current.from !== undefined && <div className="path">{view.current.from}</div>
            )}
            {view.current.copy !== undefined && (
              <div className="task-copy">
                <p>{view.current.copy.text}</p>
                {view.current.copy.share !== undefined && (
                  <span
                    className="bar"
                    data-running
                    role="progressbar"
                    aria-label={view.current.copy.text}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.floor(view.current.copy.share * 100)}
                  >
                    <span style={{ width: `${view.current.copy.share * 100}%` }} />
                  </span>
                )}
              </div>
            )}
          </section>
        )}

        {view.extra}

        {view.journal !== undefined && view.journal.length > 0 && journal !== undefined && (
          <section className="task-journal" aria-label={t('task.journal')}>
            <div className="task-journal-head">
              <h3>{t('task.journal')}</h3>
              <div className="segmented" role="group" aria-label={t('task.journal.filter')}>
                {JOURNAL_FILTERS.map(option => (
                  <button key={option} type="button" aria-pressed={filter === option} onClick={() => setFilter(option)}>
                    {t(`task.journal.${option}`)}
                    {option === 'failed' && failures > 0 && <span className="count">{failures}</span>}
                  </button>
                ))}
              </div>
            </div>
            {journal.length === 0 ? (
              <p className="meta">{t('task.journal.none')}</p>
            ) : (
              <ol className="task-journal-list">
                {journal.map(entry => (
                  <li key={entry.key} data-ok={entry.ok}>
                    <span className="task-journal-mark" aria-label={t(entry.ok ? 'task.journal.ok' : 'task.journal.failed')}>
                      <Icon name={entry.ok ? 'check' : 'close'} size={12} />
                    </span>
                    <span className="task-journal-title">
                      {entry.link === undefined ? (
                        entry.title
                      ) : (
                        <Link to={entry.link} onClick={() => dialog.current?.close()}>
                          {entry.title}
                        </Link>
                      )}
                    </span>
                    <span className="path task-journal-path" title={entry.to === undefined ? entry.from : `${entry.from ?? ''} → ${entry.to}`}>
                      {entry.to ?? entry.from}
                    </span>
                    {entry.detail !== undefined && <span className="meta task-journal-detail">{entry.detail}</span>}
                  </li>
                ))}
              </ol>
            )}
            <p className="meta">{t('task.journal.kept')}</p>
          </section>
        )}
      </div>
      <footer className="task-foot">
        <span className="meta">{running ? t('task.background') : ''}</span>
        <span className="spacer" />
        {running && view.stoppable && (
          <button type="button" className="danger" disabled={stopping} onClick={() => stop.mutate()}>
            <Icon name="close" size={16} />
            {stopping ? t('rename.stopping') : t('rename.stop')}
          </button>
        )}
        {running ? (
          <button type="button" onClick={() => dialog.current?.close()}>
            <Icon name="chevronDown" size={16} />
            {t('task.minimize')}
          </button>
        ) : (
          <button type="button" onClick={() => dismissTask(view.kind, view.id)}>
            {t('task.close')}
          </button>
        )}
      </footer>
    </dialog>
  )
}

/** A task that runs, as the page it was started from shows it: a line, and the way to its window. */
export function TaskBanner({ kind, title, share, ratio }: { kind: TaskKind; title: string; share: number; ratio: string }) {
  return (
    <div className="task-banner" role="status">
      <span className="task-spinner" aria-hidden="true" />
      <span className="task-banner-text">
        <strong>{title}</strong>
        <span className="meta">{`${percent(share)} · ${ratio}`}</span>
      </span>
      <span className="bar" data-running="true" aria-hidden="true">
        <span style={{ width: `${share * 100}%` }} />
      </span>
      <button type="button" className="quiet" onClick={() => openTask(kind)}>
        {t('task.open')}
      </button>
    </div>
  )
}

/** The banner of a rename run that runs. */
export function RenameBanner({ run }: { run: LibraryRenameRun }) {
  const view = renameView(run)

  return <TaskBanner kind="rename" title={view.title} share={view.share} ratio={view.ratio} />
}

/** The banner of a tidy scan or removal run that runs. */
export function TidyBanner({ run }: { run: LibraryTidyScan | LibraryTidyDeletionRun }) {
  const view = 'roots' in run ? scanView(run) : deletionView(run)

  return <TaskBanner kind={view.kind} title={view.title} share={view.share} ratio={view.ratio} />
}
