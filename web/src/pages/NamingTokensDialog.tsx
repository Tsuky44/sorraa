import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";

import {
  type NamingCase,
  type NamingSeparator,
  type NamingTokenEntry,
  listNamingTokens,
} from "../api/client";
import { type MessageKey, t } from "../i18n";
import {
  TEMPLATE_TARGETS,
  type TemplateField,
  exampleOf,
  insertToken,
  tokensFor,
} from "../naming";
import { problemText } from "./problem";

/** The longest template the API accepts. */
export const TEMPLATE_LENGTH = 255;

const SEPARATORS = [
  "space",
  "dot",
  "dash",
  "underscore",
] as const satisfies readonly NamingSeparator[];
const CASES = [
  "default",
  "upper",
  "lower",
] as const satisfies readonly NamingCase[];

/** What is said, under a group, of how its tokens are written. */
const NOTES: Partial<Record<NamingTokenEntry["group"], MessageKey>> = {
  movie: "naming.group.movie.note",
  series: "naming.group.series.note",
  ids: "naming.group.ids.note",
  media_info: "naming.group.media_info.note",
  other: "naming.group.other.note",
  short: "naming.group.short.note",
};

/**
 * The tokens of one template in a window over the page, as Sonarr and Radarr
 * show theirs: ready formats, the tokens by group with what each gives, a
 * separator and a case to write them with, and the template itself at the
 * bottom, where a click puts a token at the caret.
 */
export function NamingTokensDialog({
  field,
  value,
  example,
  problem,
  onChange,
  onClose,
}: {
  field: TemplateField;
  value: string;
  /** What the template gives, as the field shows it. */
  example: string;
  /** Why the templates cannot be used, or "". */
  problem: string;
  onChange: (value: string) => void;
  onClose: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const id = useId();
  const [separator, setSeparator] = useState<NamingSeparator>("space");
  const [casing, setCasing] = useState<NamingCase>("default");
  const catalog = useQuery({
    queryKey: ["naming-tokens", separator, casing],
    queryFn: () => listNamingTokens(separator, casing),
    staleTime: Infinity,
    placeholderData: (previous) => previous,
  });
  const target = TEMPLATE_TARGETS[field];
  const groups =
    catalog.data === undefined ? [] : tokensFor(catalog.data.tokens, target);
  const formats =
    catalog.data?.formats.filter((format) => format.target === target) ?? [];

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal();
  }, []);

  /** Puts a token where the caret of the template is, and gives the caret back. */
  function insert(token: string) {
    const element = input.current;
    const placed = insertToken(
      value,
      token,
      element?.selectionStart ?? value.length,
      element?.selectionEnd ?? value.length,
      TEMPLATE_LENGTH,
    );
    onChange(placed.text);
    requestAnimationFrame(() => {
      element?.focus();
      element?.setSelectionRange(placed.caret, placed.caret);
    });
  }

  return (
    <dialog
      ref={dialog}
      className="search-dialog tokens-dialog"
      aria-labelledby={`${id}-title`}
      onClose={onClose}
    >
      <header>
        <div>
          <h2 id={`${id}-title`}>{t("naming.tokens.title")}</h2>
          <p className="meta">{t(`settings.naming.${field}`)}</p>
        </div>
        <div className="actions">
          <label htmlFor={`${id}-separator`} className="meta">
            {t("naming.tokens.separator")}
          </label>
          <select
            id={`${id}-separator`}
            value={separator}
            onChange={(event) =>
              setSeparator(event.target.value as NamingSeparator)
            }
          >
            {SEPARATORS.map((option) => (
              <option key={option} value={option}>
                {t(`naming.tokens.separator.${option}`)}
              </option>
            ))}
          </select>
          <label htmlFor={`${id}-case`} className="meta">
            {t("naming.tokens.case")}
          </label>
          <select
            id={`${id}-case`}
            value={casing}
            onChange={(event) => setCasing(event.target.value as NamingCase)}
          >
            {CASES.map((option) => (
              <option key={option} value={option}>
                {t(`naming.tokens.case.${option}`)}
              </option>
            ))}
          </select>
          <button
            type="button"
            className="quiet"
            onClick={() => dialog.current?.close()}
          >
            {t("why.close")}
          </button>
        </div>
      </header>
      <div className="dialog-body">
        <p role="alert" className="error">
          {catalog.isError ? problemText(catalog.error) : ""}
        </p>
        {formats.length > 0 && (
          <section aria-labelledby={`${id}-ready`}>
            <h3 id={`${id}-ready`}>{t("naming.tokens.ready")}</h3>
            <ul className="ready-formats">
              {formats.map((format) => (
                <li key={format.template}>
                  <button
                    type="button"
                    onClick={() => onChange(format.template)}
                  >
                    <code>{format.template}</code>
                    <span>{format.example}</span>
                  </button>
                </li>
              ))}
            </ul>
          </section>
        )}
        {groups.map(({ group, tokens }) => {
          const note = NOTES[group];

          return (
            <section key={group} aria-labelledby={`${id}-${group}`}>
              <h3 id={`${id}-${group}`}>{t(`naming.group.${group}`)}</h3>
              <ul className="token-grid">
                {tokens.map((token) => (
                  <li key={token.token}>
                    <button type="button" onClick={() => insert(token.token)}>
                      <code>{token.token}</code>
                      <span className={token.known ? undefined : "unknown"}>
                        {token.known
                          ? exampleOf(token, target) || "—"
                          : t("naming.tokens.unknown")}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              {note !== undefined && <p className="meta">{t(note)}</p>}
            </section>
          );
        })}
      </div>
      <footer>
        <label htmlFor={`${id}-template`} className="visually-hidden">
          {t(`settings.naming.${field}`)}
        </label>
        <div className="compose">
          <input
            id={`${id}-template`}
            ref={input}
            type="text"
            maxLength={TEMPLATE_LENGTH}
            spellCheck={false}
            autoComplete="off"
            value={value}
            onChange={(event) => onChange(event.target.value)}
          />
          <button
            type="button"
            className="quiet"
            onClick={() => dialog.current?.close()}
          >
            {t("why.close")}
          </button>
        </div>
        <p role="alert" className="error">
          {problem}
        </p>
        <p className="meta">
          {t("naming.tokens.gives")} <span className="path">{example}</span>
        </p>
      </footer>
    </dialog>
  );
}
