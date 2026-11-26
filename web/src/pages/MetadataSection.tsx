import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useId, useState } from "react";

import {
  type MetadataSettings,
  getMetadataSettings,
  setMetadataSettings,
} from "../api/client";
import { languageName } from "../languages";
import { t } from "../i18n";
import { problemText } from "./problem";

const METADATA_SETTINGS = ["settings", "metadata"] as const;

/** The languages TMDb is asked to write titles in, as language codes with their region. */
const METADATA_LANGUAGES = [
  "en-US",
  "fr-FR",
  "fr-CA",
  "de-DE",
  "es-ES",
  "es-MX",
  "it-IT",
  "pt-PT",
  "pt-BR",
  "nl-NL",
  "ja-JP",
  "ko-KR",
  "zh-CN",
  "ru-RU",
  "pl-PL",
  "sv-SE",
  "da-DK",
  "fi-FI",
  "tr-TR",
] as const;

/** In which language titles, episode names and overviews are written. */
export function MetadataSection() {
  const settings = useQuery({
    queryKey: METADATA_SETTINGS,
    queryFn: getMetadataSettings,
  });

  return (
    <section aria-labelledby="metadata-title">
      <h2 id="metadata-title">{t("settings.metadata.title")}</h2>
      <p className="meta">{t("settings.metadata.hint")}</p>
      {settings.isError && (
        <p role="alert" className="error">
          {problemText(settings.error)}
        </p>
      )}
      {settings.data !== undefined && <MetadataForm settings={settings.data} />}
    </section>
  );
}

/**
 * The language of titles at the top of the sections it matters to (Import,
 * Naming): the files are named after the titles in this language.
 */
export function TitleLanguage({ hint }: { hint: string }) {
  const settings = useQuery({
    queryKey: METADATA_SETTINGS,
    queryFn: getMetadataSettings,
  });
  const id = useId();

  return (
    <section
      className="editor wide title-language"
      aria-labelledby={`${id}-title`}
    >
      <h3 id={`${id}-title`}>{t("settings.metadata.title")}</h3>
      <p className="meta">{hint}</p>
      {settings.isError && (
        <p role="alert" className="error">
          {problemText(settings.error)}
        </p>
      )}
      {settings.data !== undefined && (
        <MetadataForm settings={settings.data} inline />
      )}
    </section>
  );
}

function MetadataForm({
  settings,
  inline = false,
}: {
  settings: MetadataSettings;
  inline?: boolean;
}) {
  const [language, setLanguage] = useState(settings.language);
  const id = useId();
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: setMetadataSettings,
    onSuccess: (saved) => {
      queryClient.setQueryData(METADATA_SETTINGS, saved);
      // Titles are rewritten by the refresh the change queues.
      void queryClient.invalidateQueries({ queryKey: ["media"] });
    },
  });
  // A language chosen elsewhere than from this list stays selectable.
  const options: readonly string[] = METADATA_LANGUAGES.includes(
    settings.language as never,
  )
    ? METADATA_LANGUAGES
    : [settings.language, ...METADATA_LANGUAGES];

  function submit(event: FormEvent) {
    event.preventDefault();
    save.mutate({ language });
  }

  return (
    <form
      className={inline ? "inline-form" : "editor"}
      onSubmit={submit}
      aria-label={t("settings.metadata.title")}
    >
      <div className="field">
        <label htmlFor={`${id}-language`}>
          {t("settings.metadata.language")}
        </label>
        <select
          id={`${id}-language`}
          value={language}
          onChange={(event) => setLanguage(event.target.value)}
        >
          {options.map((option) => (
            <option key={option} value={option}>
              {languageName(option)}
            </option>
          ))}
        </select>
      </div>
      <p role="alert" className="error">
        {save.isError ? problemText(save.error) : ""}
      </p>
      <div className="actions">
        <button
          type="submit"
          disabled={save.isPending || language === settings.language}
        >
          {t("settings.profiles.save")}
        </button>
        <span role="status" className="meta">
          {save.isSuccess ? t("settings.metadata.saved") : ""}
        </span>
      </div>
    </form>
  );
}
