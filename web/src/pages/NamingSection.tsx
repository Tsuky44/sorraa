import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { Link } from "react-router";

import {
  ApiError,
  type ColonReplacement,
  type ImportSettings,
  type MultiEpisodeStyle,
  type NamingTemplates,
  getImportSettings,
  previewNaming,
  setImportSettings,
} from "../api/client";
import { fill } from "../decision";
import { t } from "../i18n";
import { type TemplateField, exampleFor } from "../naming";
import { IMPORT_SETTINGS } from "./ImportSection";
import { TitleLanguage } from "./MetadataSection";
import { NamingTokensDialog, TEMPLATE_LENGTH } from "./NamingTokensDialog";
import { problemText } from "./problem";

const COLONS = [
  "delete",
  "dash",
  "space_dash",
  "space_dash_space",
  "smart",
] as const satisfies readonly ColonReplacement[];
const STYLES = [
  "extend",
  "duplicate",
  "repeat",
  "scene",
  "range",
  "prefixed_range",
] as const satisfies readonly MultiEpisodeStyle[];

/** What files and folders are called, films and series apart, as Sonarr and Radarr set it. */
export function NamingSection() {
  const settings = useQuery({
    queryKey: IMPORT_SETTINGS,
    queryFn: getImportSettings,
  });

  return (
    <section aria-labelledby="naming-title">
      <h2 id="naming-title">{t("settings.naming.section")}</h2>
      <p className="meta">{t("settings.naming.hint")}</p>
      <TitleLanguage hint={t("settings.naming.language.hint")} />
      {settings.isError && (
        <p role="alert" className="error">
          {problemText(settings.error)}
        </p>
      )}
      {settings.data !== undefined && <NamingForm settings={settings.data} />}
    </section>
  );
}

/** One setting: its name on the left, what sets it on the right. */
function Setting({
  label,
  htmlFor,
  children,
}: {
  label: string;
  htmlFor?: string;
  children: ReactNode;
}) {
  return (
    <div className="setting">
      {htmlFor === undefined ? (
        <span className="setting-name">{label}</span>
      ) : (
        <label htmlFor={htmlFor} className="setting-name">
          {label}
        </label>
      )}
      <div className="setting-value">{children}</div>
    </div>
  );
}

/** The first folder of a path: "Breaking Bad (2008)" of ".../Season 02/x.mkv". */
function folderOf(path: string, depth: number): string {
  return path.split("/")[depth] ?? "";
}

/** Why templates cannot be used, with the token at fault when the server names one. */
function namingProblem(error: unknown): string {
  const token =
    error instanceof ApiError
      ? /\{[^{}]*(\{[^{}]*\})?[^{}]*\}/.exec(error.message)?.[0]
      : undefined;

  return token === undefined
    ? t("settings.naming.invalid")
    : fill(t("settings.naming.invalid.token"), { token });
}

function NamingForm({ settings }: { settings: ImportSettings }) {
  const [naming, setNaming] = useState<NamingTemplates>(settings.naming);
  // The template whose token window is open.
  const [open, setOpen] = useState<TemplateField>();
  const id = useId();
  const queryClient = useQueryClient();
  // What the templates being typed give; the last good examples stay while they are not valid.
  const preview = useQuery({
    queryKey: ["naming-preview", naming],
    queryFn: () => previewNaming(naming),
    retry: false,
    placeholderData: (previous) => previous,
  });
  const save = useMutation({
    mutationFn: setImportSettings,
    onSuccess: (saved) => queryClient.setQueryData(IMPORT_SETTINGS, saved),
  });
  const examples = preview.data ?? settings.examples;
  const problem = preview.isError ? namingProblem(preview.error) : "";

  function set<K extends keyof NamingTemplates>(
    key: K,
    value: NamingTemplates[K],
  ) {
    setNaming((current) => ({ ...current, [key]: value }));
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    save.mutate({
      mode: settings.mode,
      naming: { ...naming, movieFolder: naming.movieFolder ?? "" },
    });
  }

  /** A template with its "?" button, which opens its token window. */
  function template(field: TemplateField, required = true) {
    return (
      <div className="template-input">
        <input
          id={`${id}-${field}`}
          type="text"
          required={required}
          maxLength={TEMPLATE_LENGTH}
          spellCheck={false}
          autoComplete="off"
          value={naming[field] ?? ""}
          onChange={(event) => set(field, event.target.value)}
        />
        <button
          type="button"
          aria-label={fill(t("naming.tokens.open"), {
            field: t(`settings.naming.${field}`),
          })}
          onClick={() => setOpen(field)}
        >
          ?
        </button>
      </div>
    );
  }

  function check(
    key:
      | "movieRename"
      | "movieReplaceIllegal"
      | "seriesRename"
      | "seriesReplaceIllegal",
    label: string,
    hint: string,
  ) {
    return (
      <>
        <label>
          <input
            type="checkbox"
            checked={naming[key] ?? true}
            onChange={(event) => set(key, event.target.checked)}
          />
          {label}
        </label>
        <p className="meta">{hint}</p>
      </>
    );
  }

  function colon(key: "movieColon" | "seriesColon", illegal: boolean) {
    const value = naming[key] ?? "space_dash";

    return (
      <>
        <select
          id={`${id}-${key}`}
          value={value}
          disabled={!illegal}
          onChange={(event) => set(key, event.target.value as ColonReplacement)}
        >
          {COLONS.map((option) => (
            <option key={option} value={option}>
              {t(`settings.naming.colon.${option}`)}
            </option>
          ))}
        </select>
        <p className="meta">
          {illegal
            ? t(`settings.naming.colon.${value}.hint`)
            : t("settings.naming.colon.removed")}
        </p>
      </>
    );
  }

  function example(label: string, path: string) {
    return (
      <p className="example">
        {label} <span className="path">{path}</span>
      </p>
    );
  }

  const movieIllegal = naming.movieReplaceIllegal ?? true;
  const seriesIllegal = naming.seriesReplaceIllegal ?? true;

  return (
    <>
      <form
        className="naming"
        onSubmit={submit}
        aria-label={t("settings.naming.section")}
      >
        <fieldset className="editor wide">
          <legend>{t("settings.naming.movies")}</legend>
          <Setting label={t("settings.naming.movieRename")}>
            {check(
              "movieRename",
              t("settings.naming.rename.label"),
              t("settings.naming.movieRename.hint"),
            )}
          </Setting>
          <Setting label={t("settings.naming.illegal")}>
            {check(
              "movieReplaceIllegal",
              t("settings.naming.illegal.label"),
              t("settings.naming.illegal.hint"),
            )}
          </Setting>
          <Setting
            label={t("settings.naming.colon")}
            htmlFor={`${id}-movieColon`}
          >
            {colon("movieColon", movieIllegal)}
          </Setting>
          <Setting
            label={t("settings.naming.movieFile")}
            htmlFor={`${id}-movieFile`}
          >
            {template("movieFile")}
            {example(t("settings.naming.example.movie"), examples.movie)}
          </Setting>
          <Setting
            label={t("settings.naming.movieFolder")}
            htmlFor={`${id}-movieFolder`}
          >
            {template("movieFolder", false)}
            <p className="meta">{t("settings.naming.movieFolder.hint")}</p>
          </Setting>
        </fieldset>

        <fieldset className="editor wide">
          <legend>{t("settings.naming.series")}</legend>
          <Setting label={t("settings.naming.seriesRename")}>
            {check(
              "seriesRename",
              t("settings.naming.rename.label"),
              t("settings.naming.seriesRename.hint"),
            )}
          </Setting>
          <Setting label={t("settings.naming.illegal")}>
            {check(
              "seriesReplaceIllegal",
              t("settings.naming.illegal.label"),
              t("settings.naming.illegal.hint"),
            )}
          </Setting>
          <Setting
            label={t("settings.naming.colon")}
            htmlFor={`${id}-seriesColon`}
          >
            {colon("seriesColon", seriesIllegal)}
          </Setting>
          <Setting
            label={t("settings.naming.episodeFile")}
            htmlFor={`${id}-episodeFile`}
          >
            {template("episodeFile")}
            {example(t("settings.naming.example.episode"), examples.episode)}
            {example(t("settings.naming.example.multi"), examples.multiEpisode)}
            {example(
              t("settings.naming.example.special"),
              examples.special ?? "",
            )}
            <p className="meta">{t("settings.naming.episodeFile.hint")}</p>
          </Setting>
          <Setting
            label={t("settings.naming.multiEpisode")}
            htmlFor={`${id}-multiEpisode`}
          >
            <select
              id={`${id}-multiEpisode`}
              value={naming.multiEpisodeStyle ?? "scene"}
              onChange={(event) =>
                set(
                  "multiEpisodeStyle",
                  event.target.value as MultiEpisodeStyle,
                )
              }
            >
              {STYLES.map((option) => (
                <option key={option} value={option}>
                  {t(`settings.naming.multiEpisode.${option}`)}
                </option>
              ))}
            </select>
          </Setting>
          <Setting
            label={t("settings.naming.seriesFolder")}
            htmlFor={`${id}-seriesFolder`}
          >
            {template("seriesFolder")}
            {example(
              t("settings.naming.example.folder"),
              folderOf(examples.episode, 0),
            )}
          </Setting>
          <Setting
            label={t("settings.naming.seasonFolder")}
            htmlFor={`${id}-seasonFolder`}
          >
            {template("seasonFolder")}
            {example(
              t("settings.naming.example.folder"),
              folderOf(examples.episode, 1),
            )}
          </Setting>
          <Setting
            label={t("settings.naming.specialsFolder")}
            htmlFor={`${id}-specialsFolder`}
          >
            <input
              id={`${id}-specialsFolder`}
              type="text"
              required
              maxLength={TEMPLATE_LENGTH}
              spellCheck={false}
              autoComplete="off"
              value={naming.specialsFolder ?? ""}
              onChange={(event) => set("specialsFolder", event.target.value)}
            />
            {example(
              t("settings.naming.example.folder"),
              folderOf(examples.special ?? "", 1),
            )}
          </Setting>
        </fieldset>

        <p role="alert" className="error">
          {problem}
        </p>
        <p role="alert" className="error">
          {save.isError ? problemText(save.error) : ""}
        </p>
        <div className="actions">
          <button type="submit" disabled={save.isPending || preview.isError}>
            {t("settings.profiles.save")}
          </button>
          <Link to="/maintenance?tab=rename" className="button quiet">
            {t("settings.naming.bulkRename")}
          </Link>
          <span role="status" className="meta">
            {save.isSuccess
              ? t("settings.import.saved")
              : t("settings.naming.notApplied")}
          </span>
        </div>
      </form>
      {open !== undefined && (
        <NamingTokensDialog
          field={open}
          value={naming[open] ?? ""}
          example={exampleFor(open, examples)}
          problem={problem}
          onChange={(value) => set(open, value)}
          onClose={() => setOpen(undefined)}
        />
      )}
    </>
  );
}
