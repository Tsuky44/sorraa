import type {
  NamingExamples,
  NamingTarget,
  NamingTemplates,
  NamingTokenEntry,
} from "./api/client";

/** Where a template stands after a token was put in it. */
export interface Insertion {
  text: string;
  /** Where the caret goes: right after the token. */
  caret: number;
}

/**
 * Puts a token, braces included, in a template in place of what is selected,
 * or at the caret. A template that would grow past its limit is left as it is.
 */
export function insertToken(
  text: string,
  token: string,
  start: number,
  end: number,
  limit: number,
): Insertion {
  const from = Math.min(Math.max(Math.min(start, end), 0), text.length);
  const to = Math.min(Math.max(start, end, 0), text.length);
  if (text.length - (to - from) + token.length > limit)
    return { text, caret: to };

  return {
    text: text.slice(0, from) + token + text.slice(to),
    caret: from + token.length,
  };
}

/** The templates that have a token window, by their field in `NamingTemplates`. */
export const TEMPLATE_TARGETS = {
  movieFile: "movie_file",
  movieFolder: "movie_folder",
  episodeFile: "episode_file",
  seriesFolder: "series_folder",
  seasonFolder: "season_folder",
} as const satisfies Partial<Record<keyof NamingTemplates, NamingTarget>>;

export type TemplateField = keyof typeof TEMPLATE_TARGETS;

/** Whether a template names a film. */
export function namesAFilm(target: NamingTarget): boolean {
  return target === "movie_file" || target === "movie_folder";
}

/** The groups of tokens, in the order a token window shows them. */
export const TOKEN_GROUPS = [
  "movie",
  "series",
  "ids",
  "season",
  "episode",
  "air_date",
  "episode_title",
  "quality",
  "media_info",
  "other",
  "original",
  "short",
] as const satisfies readonly NamingTokenEntry["group"][];

/** The tokens listed for a template, by group, in the order of the catalog. */
export function tokensFor(
  tokens: readonly NamingTokenEntry[],
  target: NamingTarget,
): { group: NamingTokenEntry["group"]; tokens: NamingTokenEntry[] }[] {
  return TOKEN_GROUPS.map((group) => ({
    group,
    tokens: tokens.filter(
      (token) => token.group === group && token.targets.includes(target),
    ),
  })).filter((listed) => listed.tokens.length > 0);
}

/** What a token gives on the sample the template is shown on; "" when nothing. */
export function exampleOf(
  token: NamingTokenEntry,
  target: NamingTarget,
): string {
  return (namesAFilm(target) ? token.movieExample : token.seriesExample) ?? "";
}

/** The example a template is shown with under its field: the path it takes part in. */
export function exampleFor(
  field: TemplateField,
  examples: NamingExamples,
): string {
  return field === "movieFile" || field === "movieFolder"
    ? examples.movie
    : examples.episode;
}
