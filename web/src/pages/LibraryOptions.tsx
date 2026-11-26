import { useEffect, useId, useRef, useState } from 'react'

import { fill } from '../decision'
import { t } from '../i18n'
import { Icon } from '../layout/Icon'
import {
  DEFAULT_DISPLAY,
  FACTS,
  type Fact,
  type LibraryDisplay,
  type LibraryView,
  POSTER_SIZES,
  VIEWS,
  moveColumn,
  toggleFact,
} from '../library'

/** A list of facts to tick. */
function FactChecks({ chosen, onChange }: { chosen: Fact[]; onChange: (facts: Fact[]) => void }) {
  return (
    <div className="option-checks">
      {FACTS.map(fact => (
        <label key={fact}>
          <input type="checkbox" checked={chosen.includes(fact)} onChange={() => onChange(toggleFact(chosen, fact))} />
          {t(`library.fact.${fact}`)}
        </label>
      ))}
    </div>
  )
}

/** What each view of the library shows, kept on this device (UI-03). */
export function LibraryOptions({
  display,
  tab: initial,
  onChange,
  onClose,
}: {
  display: LibraryDisplay
  tab: LibraryView
  onChange: (display: LibraryDisplay) => void
  onClose: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const [tab, setTab] = useState(initial)

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  const set = (next: Partial<LibraryDisplay>) => onChange({ ...display, ...next })

  return (
    <dialog ref={dialog} className="search-dialog options-dialog" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <h2 id={titleId}>{t('library.options')}</h2>
        <button
          type="button"
          className="icon-button"
          aria-label={t('library.options.close')}
          title={t('library.options.close')}
          onClick={() => dialog.current?.close()}
        >
          <Icon name="close" size={16} />
        </button>
      </header>
      <nav className="tabs" aria-label={t('library.view.label')}>
        {VIEWS.map(view => (
          <button key={view} type="button" className="tab" aria-current={tab === view ? 'page' : undefined} onClick={() => setTab(view)}>
            {t(`library.view.${view}`)}
          </button>
        ))}
      </nav>
      <div className="dialog-body options-body">
        {tab === 'posters' && (
          <>
            <section>
              <h3>{t('library.options.posterSize')}</h3>
              <div className="segmented" role="radiogroup" aria-label={t('library.options.posterSize')}>
                {POSTER_SIZES.map(size => (
                  <button
                    key={size}
                    type="button"
                    role="radio"
                    aria-checked={display.posterSize === size}
                    onClick={() => set({ posterSize: size })}
                  >
                    {t(`library.options.size.${size}`)}
                  </button>
                ))}
              </div>
            </section>
            <section>
              <h3>{t('library.options.onPoster')}</h3>
              <div className="option-checks">
                {(['posterState', 'posterFlag', 'posterBar', 'posterTitle'] as const).map(key => (
                  <label key={key}>
                    <input type="checkbox" checked={display[key]} onChange={() => set({ [key]: !display[key] })} />
                    {t(`library.options.${key}`)}
                  </label>
                ))}
              </div>
            </section>
            <section>
              <h3>
                {t('library.options.underPoster')} <span className="hint">{t('library.options.underPoster.hint')}</span>
              </h3>
              <FactChecks chosen={display.posterFacts} onChange={posterFacts => set({ posterFacts })} />
            </section>
          </>
        )}
        {tab === 'table' && (
          <section>
            <h3>
              {t('library.options.columns')} <span className="hint">{t('library.options.columns.hint')}</span>
            </h3>
            <ol className="column-list">
              <li>
                <label>
                  <input type="checkbox" checked disabled />
                  {t('library.column.title')}
                </label>
              </li>
              {display.columns.map((column, index) => {
                const name = t(`library.fact.${column.fact}`)

                return (
                  <li key={column.fact}>
                    <label>
                      <input
                        type="checkbox"
                        checked={column.shown}
                        onChange={() =>
                          set({
                            columns: display.columns.map(item => (item.fact === column.fact ? { ...item, shown: !item.shown } : item)),
                          })
                        }
                      />
                      {name}
                    </label>
                    <button
                      type="button"
                      className="icon-button"
                      aria-label={fill(t('library.options.up'), { fact: name })}
                      disabled={index === 0}
                      onClick={() => set({ columns: moveColumn(display.columns, index, -1) })}
                    >
                      <Icon name="chevronUp" size={14} />
                    </button>
                    <button
                      type="button"
                      className="icon-button"
                      aria-label={fill(t('library.options.down'), { fact: name })}
                      disabled={index === display.columns.length - 1}
                      onClick={() => set({ columns: moveColumn(display.columns, index, 1) })}
                    >
                      <Icon name="chevronDown" size={14} />
                    </button>
                  </li>
                )
              })}
            </ol>
          </section>
        )}
        {tab === 'compact' && (
          <>
            <section>
              <h3>{t('library.options.row')}</h3>
              <div className="option-checks">
                {(['compactPoster', 'compactOverview'] as const).map(key => (
                  <label key={key}>
                    <input type="checkbox" checked={display[key]} onChange={() => set({ [key]: !display[key] })} />
                    {t(`library.options.${key}`)}
                  </label>
                ))}
              </div>
            </section>
            <section>
              <h3>{t('library.options.facts')}</h3>
              <FactChecks chosen={display.compactFacts} onChange={compactFacts => set({ compactFacts })} />
            </section>
          </>
        )}
        <section>
          <h3>{t('library.options.everyView')}</h3>
          <div className="option-checks">
            {(['cutoffMark', 'legend'] as const).map(key => (
              <label key={key}>
                <input type="checkbox" checked={display[key]} onChange={() => set({ [key]: !display[key] })} />
                {t(`library.options.${key}`)}
              </label>
            ))}
          </div>
        </section>
      </div>
      <footer className="options-foot">
        <span className="meta">{t('library.options.kept')}</span>
        <button
          type="button"
          className="ghost"
          onClick={() => onChange({ ...DEFAULT_DISPLAY, view: display.view, order: display.order })}
        >
          {t('library.options.reset')}
        </button>
        <button type="button" onClick={() => dialog.current?.close()}>
          {t('library.options.close')}
        </button>
      </footer>
    </dialog>
  )
}
