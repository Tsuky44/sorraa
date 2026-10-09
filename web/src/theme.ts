export const THEMES = ['system', 'light', 'dark'] as const
export type Theme = (typeof THEMES)[number]

const STORAGE_KEY = 'sorraa.theme'

function isTheme(value: unknown): value is Theme {
  return THEMES.includes(value as Theme)
}

/** The theme the user chose on this browser; the system's when none. */
export function storedTheme(): Theme {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)

    return isTheme(stored) ? stored : 'system'
  } catch {
    // Storage can be blocked; the interface then follows the system.
    return 'system'
  }
}

/** Applies a theme to the page and remembers it. */
export function applyTheme(theme: Theme): void {
  if (theme === 'system') {
    delete document.documentElement.dataset.theme
  } else {
    document.documentElement.dataset.theme = theme
  }
  try {
    localStorage.setItem(STORAGE_KEY, theme)
  } catch {
    // Not remembered: the choice still holds until the page is closed.
  }
}
