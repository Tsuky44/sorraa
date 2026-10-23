const PATHS = {
  library: 'M4 5h4v14H4zM10 5h4v14h-4zM16.5 6.2l3.6-1 3 12.8-3.6 1z',
  add: 'M12 5v14M5 12h14',
  calendar: 'M4 7h16v13H4zM4 11h16M8 4v4M16 4v4',
  activity: 'M12 7v5l3 2M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0z',
  wanted: 'M12 4l9 16H3zM12 10v5M12 17.5v.5',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
  system: 'M3 5h18v11H3zM9 20h6M12 16v4',
  menu: 'M4 7h16M4 12h16M4 17h16',
  back: 'M15 5l-7 7 7 7',
  search: 'M10.5 4a6.5 6.5 0 1 1 0 13 6.5 6.5 0 0 1 0-13zM20 20l-4.9-4.9',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6',
  refresh: 'M20 12a8 8 0 1 1-2.4-5.7M20 4v5h-5',
} as const

export type IconName = keyof typeof PATHS

/** A decorative line icon; the control it sits in carries the label. */
export function Icon({ name }: { name: IconName }) {
  return (
    <svg
      className="icon"
      viewBox="0 0 24 24"
      width="20"
      height="20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      <path d={PATHS[name]} />
    </svg>
  )
}
