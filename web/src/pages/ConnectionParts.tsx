import { useMutation } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react'

import { type ConnectionTone, type TestOutcome, sentence } from '../connections'
import { fill } from '../decision'
import { t } from '../i18n'
import { Icon } from '../layout/Icon'
import { useModal } from '../layout/modal'
import { problemText } from './problem'

/*
 * The pieces the settings of indexers, download clients and remote shares
 * share: one list, added to by choosing a kind, each entry changed in a window
 * whose foot always holds the same buttons at the same place.
 */

/** The title of a section, what it is for, and the button that adds to it. */
export function SectionHead({
  id,
  title,
  hint,
  add,
  onAdd,
  extra,
}: {
  id: string
  title: string
  hint: string
  add: string
  onAdd: () => void
  /** What else the head offers, before the button that adds. */
  extra?: ReactNode
}) {
  return (
    <div className="section-head">
      <div className="grow">
        <h2 id={id}>{title}</h2>
        <p className="meta">{hint}</p>
      </div>
      {extra}
      <button type="button" onClick={onAdd}>
        <Icon name="add" size={16} />
        {add}
      </button>
    </div>
  )
}

/** How a connection stands, as a word on a tint. */
export function TonePill({ tone }: { tone: ConnectionTone }) {
  return (
    <span className="status" data-tone={tone}>
      {t(`connection.tone.${tone}`)}
    </span>
  )
}

/** Turns a connection on or off from its row. */
export function EnabledSwitch({ checked, label, disabled, onChange }: { checked: boolean; label: string; disabled: boolean; onChange: () => void }) {
  return <input type="checkbox" role="switch" className="switch" aria-label={label} checked={checked} disabled={disabled} onChange={onChange} />
}

/** Test and Edit, the same on every row. */
export function RowActions({ name, testing, onTest, onEdit }: { name: string; testing: boolean; onTest: () => void; onEdit: () => void }) {
  return (
    <span className="actions">
      <button type="button" className="quiet" disabled={testing} aria-label={`${t('connection.test')} : ${name}`} onClick={onTest}>
        <Icon name="refresh" size={15} />
        {testing ? t('connection.testing') : t('connection.test')}
      </button>
      <button type="button" className="quiet" aria-label={`${t('connection.edit')} : ${name}`} onClick={onEdit}>
        <Icon name="rename" size={15} />
        {t('connection.edit')}
      </button>
    </span>
  )
}

/**
 * The tests made from the rows of a list, by id: the last outcome of each, kept
 * while the page is open, and which one is under way.
 */
export function useRowTests<T extends { id: number }>(run: (item: T) => Promise<TestOutcome>, after?: () => unknown) {
  const [outcomes, setOutcomes] = useState<Readonly<Record<number, TestOutcome>>>({})
  const test = useMutation({
    mutationFn: run,
    onSuccess: (outcome, item) => {
      setOutcomes(known => ({ ...known, [item.id]: outcome }))

      return after?.()
    },
  })

  return {
    outcomes,
    error: test.error,
    testing: (item: T) => test.isPending && test.variables?.id === item.id,
    test: (item: T) => test.mutate(item),
  }
}

/** The line under the name of a row: the last test, else what is wrong, else where it is. */
export function RowNote({ outcome, problem, where }: { outcome: TestOutcome | undefined; problem: string | undefined; where: string }) {
  if (outcome !== undefined) {
    const text = fill(t('connection.tested'), { outcome: outcome.text })

    return (
      <span className="row-note" data-ok={outcome.ok} title={text}>
        {text}
      </span>
    )
  }
  if (problem !== undefined) {
    return (
      <span className="row-note" data-ok={false} title={problem}>
        {problem}
      </span>
    )
  }

  return <span className="meta path">{where}</span>
}

/** One kind to choose when adding: its name and what it is for. */
export interface Kind<K extends string> {
  value: K
  label: string
  hint: string
}

/** A window that asks what kind of thing to add before its settings. */
export function KindPicker<K extends string>({
  title,
  hint,
  kinds,
  note,
  onPick,
  onClose,
}: {
  title: string
  hint: string
  kinds: readonly Kind<K>[]
  note?: string
  onPick: (kind: K) => void
  onClose: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()

  useModal(dialog)

  return (
    <dialog ref={dialog} className="search-dialog connection-dialog" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>{title}</h2>
        <button type="button" className="icon-button" aria-label={t('connection.close')} onClick={() => dialog.current?.close()}>
          <Icon name="close" />
        </button>
      </header>
      <div className="dialog-body">
        <p className="meta">{hint}</p>
        <div className="kinds">
          {kinds.map(kind => (
            <button key={kind.value} type="button" className="kind" onClick={() => onPick(kind.value)}>
              <strong>{kind.label}</strong>
              <span>{kind.hint}</span>
            </button>
          ))}
        </div>
        {note !== undefined && <p className="kinds-note">{note}</p>}
      </div>
      <footer>
        <span className="grow" />
        <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
          {t('connection.cancel')}
        </button>
      </footer>
    </dialog>
  )
}

/** What the test button of the window does, and what it found. */
export interface DialogTest {
  run: () => void
  pending: boolean
  outcome: TestOutcome | undefined
  error: unknown
}

/** The deletion of what the window is open on; absent for something new. */
export interface DialogRemoval {
  question: string
  run: () => void
  pending: boolean
  error: unknown
}

/**
 * The window a connection is set in. Its foot is always the same: Delete and
 * Test on the left, Cancel and Save on the right; Delete asks in the foot
 * before it acts, and what has nothing to test has no Test. Once something
 * typed differs from what it opened with, a click beside it or Escape shakes
 * it instead of losing what was typed; Cancel still closes it.
 */
export function EditorDialog({
  title,
  kind,
  draft,
  complete,
  saving,
  saveError,
  test,
  removal,
  rechoose,
  onSave,
  onClose,
  children,
}: {
  title: string
  kind: string
  /** The settings as typed, compared with those the window opened with. */
  draft: unknown
  /** Whether the settings typed can be tested and saved. */
  complete: boolean
  saving: boolean
  saveError: unknown
  test?: DialogTest | undefined
  removal?: DialogRemoval | undefined
  /** Goes back to the choice of a kind, for something new whose kind decides its settings. */
  rechoose?: { label: string; run: () => void } | undefined
  onSave: () => void
  onClose: () => void
  children: ReactNode
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const keep = useRef<HTMLButtonElement>(null)
  const titleId = useId()
  const [confirming, setConfirming] = useState(false)
  const typed = JSON.stringify(draft)
  const [opened] = useState(typed)

  useModal(dialog, () => typed !== opened)
  useEffect(() => {
    if (confirming) keep.current?.focus()
  }, [confirming])

  function submit(event: FormEvent) {
    event.preventDefault()
    onSave()
  }

  const failure = saveError ?? test?.error ?? removal?.error ?? null
  const close = () => dialog.current?.close()

  return (
    <dialog ref={dialog} className="search-dialog connection-dialog" aria-labelledby={titleId} onClose={onClose}>
      <form onSubmit={submit}>
        <header>
          <h2 id={titleId}>{title}</h2>
          <span className="kind-chip">{kind}</span>
          {rechoose !== undefined && (
            <button type="button" className="ghost kind-change" onClick={rechoose.run}>
              {rechoose.label}
            </button>
          )}
          <button type="button" className="icon-button" aria-label={t('connection.close')} onClick={close}>
            <Icon name="close" />
          </button>
        </header>
        <div className="dialog-body editor-body">{children}</div>
        <div className="dialog-outcome">
          {test !== undefined && (
            <p role="status" className="test-outcome" data-ok={test.pending ? undefined : test.outcome?.ok}>
              {test.pending ? t('connection.testing') : test.outcome === undefined ? '' : sentence(test.outcome.text)}
            </p>
          )}
          <p role="alert" className="error">
            {failure === null ? '' : problemText(failure)}
          </p>
        </div>
        <footer data-confirming={confirming}>
          {confirming && removal !== undefined ? (
            <>
              <span className="confirm-question">{removal.question}</span>
              <button ref={keep} type="button" className="quiet" onClick={() => setConfirming(false)}>
                {t('connection.remove.keep')}
              </button>
              <button type="button" className="danger" disabled={removal.pending} onClick={removal.run}>
                <Icon name="trash" size={15} />
                {t('connection.remove.confirm')}
              </button>
            </>
          ) : (
            <>
              {removal !== undefined && (
                <button type="button" className="ghost danger-text" onClick={() => setConfirming(true)}>
                  <Icon name="trash" size={15} />
                  {t('connection.remove')}
                </button>
              )}
              {test !== undefined && (
                <button type="button" className="quiet" disabled={!complete || test.pending} onClick={test.run}>
                  <Icon name="refresh" size={15} />
                  {t('connection.test')}
                </button>
              )}
              <span className="grow" />
              <button type="button" className="quiet" onClick={close}>
                {t('connection.cancel')}
              </button>
              <button type="submit" disabled={!complete || saving}>
                {t('connection.save')}
              </button>
            </>
          )}
        </footer>
      </form>
    </dialog>
  )
}
