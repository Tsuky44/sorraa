import { en } from './en'
import { fr } from './fr'

export type MessageKey = keyof typeof en
/** One language: a text for every key of the reference language. */
export type Messages = Record<MessageKey, string>

export const languages = { en, fr } satisfies Record<string, Messages>
export type Language = keyof typeof languages

/** The first of the browser's preferred languages the interface speaks. */
export function pickLanguage(preferred: readonly string[]): Language {
  for (const tag of preferred) {
    const base = tag.toLowerCase().split('-')[0]
    if (base !== undefined && base in languages) return base as Language
  }

  return 'en'
}

export const language: Language = pickLanguage(
  typeof navigator === 'undefined' ? [] : navigator.languages,
)

export function t(key: MessageKey): string {
  return languages[language][key]
}

/**
 * The text of a key that may not exist: the engine and the services add
 * reasons, problems and states after the interface was written, and a screen
 * shows those it has no text for too.
 */
export function lookup(key: string): string | undefined {
  return (languages[language] as Record<string, string>)[key]
}

type PluralBase = {
  [K in MessageKey]: K extends `${infer Base}.one` ? (`${Base}.other` extends MessageKey ? Base : never) : never
}[MessageKey]

const pluralRules = new Intl.PluralRules(language)

/** The text of `${base}.one` or `${base}.other`, as the language counts n. */
export function plural(n: number, base: PluralBase): string {
  return t(`${base}.${pluralRules.select(n) === 'one' ? 'one' : 'other'}`)
}

const dateFormat = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeZone: 'UTC' })

const dateTimeFormat = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' })

/** A moment of the API as the language writes it, in the time of the browser. */
export function formatDateTime(value: string): string {
  const date = new Date(value)

  return Number.isNaN(date.getTime()) ? value : dateTimeFormat.format(date)
}

/** A date of the API (`2008-01-20`, or a full timestamp) as the language writes it. */
export function formatDate(value: string): string {
  const date = new Date(value)

  return Number.isNaN(date.getTime()) ? value : dateFormat.format(date)
}
