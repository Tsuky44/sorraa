import { type RefObject, useLayoutEffect, useState } from 'react'
import { flushSync } from 'react-dom'

/**
 * Rendering only the rows of a long list that are in view, and a few around
 * (ADR 0044). The rows have one height, which the styles of each view keep,
 * so that a row is found by a division and the space of those not rendered
 * is kept by padding before and after the rendered ones.
 */

/** The rows to render, and the room the others take before and after them. */
export interface RowWindow {
  /** The first row rendered. */
  first: number
  /** The row after the last one rendered. */
  last: number
  /** Pixels before the first row rendered. */
  before: number
  /** Pixels after the last row rendered. */
  after: number
}

/** How a list is laid out: items per row, and pixels from the top of a row to the top of the next. */
export interface RowLayout {
  columns: number
  pitch: number
}

/** Rows rendered beyond the view, above and below: a quick scroll finds them already there. */
export const OVERSCAN_ROWS = 4

/** Rows rendered while the layout is not measured yet. */
export const FIRST_ROWS = 12

/** The rows of a list near the view: `top` is where the list starts, in the same pixels as `scrollTop`. */
export function rowWindow(
  rows: number,
  layout: RowLayout | undefined,
  view: { scrollTop: number; height: number; top: number },
  overscan = OVERSCAN_ROWS,
): RowWindow {
  if (layout === undefined || layout.pitch <= 0) return { first: 0, last: Math.min(rows, FIRST_ROWS), before: 0, after: 0 }
  const offset = view.scrollTop - view.top
  const clamp = (row: number) => Math.min(Math.max(row, 0), rows)
  const first = clamp(Math.floor(offset / layout.pitch) - overscan)
  const last = Math.max(first, clamp(Math.ceil((offset + view.height) / layout.pitch) + overscan))

  return { first, last, before: first * layout.pitch, after: (rows - last) * layout.pitch }
}

/** The layout measured last for each kind of list, so that a return to the page renders at once where it was. */
const measured = new Map<string, RowLayout>()

/** Items per row of a CSS grid: the tracks it resolved. */
function gridColumns(list: HTMLElement): number {
  const tracks = getComputedStyle(list).gridTemplateColumns.split(' ').filter(track => track !== '' && track !== 'none')

  return Math.max(tracks.length, 1)
}

/**
 * The layout of a list from its rendered items, those marked with data-row; undefined while there are none. The pitch
 * is read in fractions of pixels between the second and the third rows rendered: the first one lacks the border that
 * only a row after another has, and a rounded pitch would be off by hundreds of pixels a few hundred rows below.
 */
function measure(list: HTMLElement, grid: boolean): RowLayout | undefined {
  const items = list.querySelectorAll<HTMLElement>('[data-row]')
  const first = items[0]
  if (first === undefined) return undefined
  const columns = grid ? gridColumns(list) : 1
  const top = (index: number) => items[index]?.getBoundingClientRect().top
  const [row0, row1, row2] = [top(0), top(columns), top(2 * columns)]
  if (row1 !== undefined && row2 !== undefined) return { columns, pitch: row2 - row1 }
  if (row0 !== undefined && row1 !== undefined) return { columns, pitch: row1 - row0 }
  const gap = grid ? Number.parseFloat(getComputedStyle(list).rowGap) || 0 : 0

  return { columns, pitch: first.getBoundingClientRect().height + gap }
}

/** Two layouts alike to the hundredth of a pixel: a list does not move for less. */
function alike(a: RowLayout | undefined, b: RowLayout): boolean {
  return a !== undefined && a.columns === b.columns && Math.abs(a.pitch - b.pitch) < 0.01
}

function same(a: RowWindow, b: RowWindow): boolean {
  return a.first === b.first && a.last === b.last && a.before === b.before && a.after === b.after
}

/**
 * The items of a list to render, from its element: `kind` names the list and its look (the layout is kept under it
 * between two visits), `grid` says the items fill the columns of a CSS grid, one row of the list otherwise.
 */
export function useRowWindow(
  list: RefObject<HTMLElement | null>,
  count: number,
  kind: string,
  grid: boolean,
): { start: number; end: number; before: number; after: number } {
  const [layout, setLayout] = useState<RowLayout | undefined>(() => measured.get(kind))
  const [rows, setRows] = useState<RowWindow>(() =>
    rowWindow(Math.ceil(count / (measured.get(kind)?.columns ?? 1)), measured.get(kind), {
      scrollTop: globalThis.scrollY ?? 0,
      height: globalThis.innerHeight ?? 0,
      top: 0,
    }),
  )

  useLayoutEffect(() => {
    const element = list.current
    if (element === null) return
    const update = () => {
      const known = measured.get(kind)
      const read = measure(element, grid)
      const found = read !== undefined && !alike(known, read) ? read : known ?? read
      if (found !== undefined) measured.set(kind, found)
      const box = element.getBoundingClientRect()
      // The padding before the rendered rows is part of the list: its top is the top of row 0.
      const view = { scrollTop: window.scrollY, height: window.innerHeight, top: box.top + window.scrollY }
      const next = rowWindow(Math.ceil(count / (found?.columns ?? 1)), found, view)
      // Rendered at once, before the frame is painted: a row scrolled into view is never seen empty.
      flushSync(() => {
        if (found !== undefined) {
          setLayout(current => (current !== undefined && alike(current, found) ? current : found))
        }
        setRows(current => (same(current, next) ? current : next))
      })
    }
    // Scroll handlers run before the animation frames of the same frame: an update asked for while scrolling is
    // drawn with it.
    let frame = 0
    const schedule = () => {
      if (frame === 0) {
        frame = requestAnimationFrame(() => {
          frame = 0
          update()
        })
      }
    }
    schedule()
    window.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(schedule)
    observer?.observe(element)

    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('scroll', schedule)
      window.removeEventListener('resize', schedule)
      observer?.disconnect()
    }
  }, [list, count, kind, grid])

  const columns = layout?.columns ?? 1
  const start = Math.min(rows.first * columns, count)
  const end = Math.min(rows.last * columns, count)

  return { start, end, before: rows.before, after: rows.after }
}
