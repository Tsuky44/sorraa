import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useId, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";

import {
  type MediaKind,
  type RootFolder,
  addRootFolder,
  listRootFolders,
  removeRootFolder,
  updateRootFolder,
} from "../api/client";
import { t } from "../i18n";
import { Page } from "../layout/Layout";
import {
  SETTINGS_SECTIONS,
  type SettingsSlug,
  settingsSection,
} from "../navigation";
import { ApiKeysSection } from "./ApiKeysSection";
import { CleanupSection } from "./CleanupSection";
import { CustomFormatsSection } from "./CustomFormatsSection";
import { DownloadClientsSection } from "./DownloadClientsSection";
import { ImportSection } from "./ImportSection";
import { MetadataSection } from "./MetadataSection";
import { NamingSection } from "./NamingSection";
import { IndexersSection } from "./IndexersSection";
import { problemText } from "./problem";
import { QualityProfilesSection } from "./QualityProfilesSection";
import { ReleaseTester } from "./ReleaseTester";
import { RemoteSharesSection } from "./RemoteSharesSection";
import { ScoringSection } from "./ScoringSection";
import { WebhooksSection } from "./WebhooksSection";

/** The query key of the root folders, shared by every screen that lists them. */
export const ROOT_FOLDERS = ["root-folders"] as const;

const KINDS = ["movie", "series"] as const satisfies readonly MediaKind[];

/** What each part of the settings shows. */
const SECTIONS: Record<SettingsSlug, () => ReactNode> = {
  folders: () => <RootFolders />,
  profiles: () => <QualityProfilesSection />,
  formats: () => <CustomFormatsSection />,
  scores: () => <ScoringSection />,
  indexers: () => <IndexersSection />,
  clients: () => <DownloadClientsSection />,
  shares: () => <RemoteSharesSection />,
  import: () => <ImportSection />,
  naming: () => <NamingSection />,
  metadata: () => <MetadataSection />,
  apikeys: () => <ApiKeysSection />,
  webhooks: () => <WebhooksSection />,
  cleanup: () => <CleanupSection />,
  tester: () => <ReleaseTester />,
};

/** The settings, one part at a time, with the list of the parts beside it. */
export function SettingsPage() {
  const section = settingsSection(useParams().section);

  return (
    <Page title={t("settings.title")}>
      <div className="settings">
        <nav className="settings-nav" aria-label={t("settings.sections")}>
          {SETTINGS_SECTIONS.map(({ slug, label }) => (
            <Link
              key={slug}
              to={`/settings/${slug}`}
              aria-current={slug === section ? "page" : undefined}
            >
              {t(label)}
            </Link>
          ))}
        </nav>
        <div className="settings-panel">{SECTIONS[section]()}</div>
      </div>
    </Page>
  );
}

function RootFolders() {
  const queryClient = useQueryClient();
  const folders = useQuery({
    queryKey: ROOT_FOLDERS,
    queryFn: listRootFolders,
  });
  const onSuccess = () =>
    queryClient.invalidateQueries({ queryKey: ROOT_FOLDERS });
  const update = useMutation({ mutationFn: updateRootFolder, onSuccess });
  const remove = useMutation({ mutationFn: removeRootFolder, onSuccess });
  const failure = update.error ?? remove.error;

  function toggle(folder: RootFolder, kind: MediaKind, on: boolean) {
    const defaultFor = on
      ? [...folder.defaultFor, kind]
      : folder.defaultFor.filter((other) => other !== kind);
    update.mutate({ rootFolderId: folder.id, defaultFor });
  }

  return (
    <section aria-labelledby="root-folders-title">
      <h2 id="root-folders-title">{t("settings.folders.title")}</h2>
      <p className="meta">{t("settings.folders.hint")}</p>
      {folders.isError && (
        <p role="alert" className="error">
          {problemText(folders.error)}
        </p>
      )}
      <p role="alert" className="error">
        {failure === null ? "" : problemText(failure)}
      </p>
      {folders.data?.length === 0 && (
        <p className="empty">{t("settings.folders.none")}</p>
      )}
      {folders.data !== undefined && folders.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t("settings.folders.path")}</th>
                <th scope="col">{t("settings.folders.default")}</th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">
                    {t("settings.folders.import")}
                  </span>
                </th>
                <th scope="col" className="narrow">
                  <span className="visually-hidden">
                    {t("settings.folders.remove")}
                  </span>
                </th>
              </tr>
            </thead>
            <tbody>
              {folders.data.map((folder) => (
                <tr key={folder.id}>
                  <th scope="row" className="path">
                    {folder.path}
                  </th>
                  <td>
                    <span className="checks">
                      {KINDS.map((kind) => (
                        <label key={kind}>
                          <input
                            type="checkbox"
                            checked={folder.defaultFor.includes(kind)}
                            disabled={update.isPending}
                            aria-label={`${folder.path} : ${t(`settings.folders.default.${kind}`)}`}
                            onChange={(event) =>
                              toggle(folder, kind, event.target.checked)
                            }
                          />
                          {t(`library.filter.${kind}`)}
                        </label>
                      ))}
                    </span>
                  </td>
                  <td className="narrow">
                    <Link
                      to={`/root-folders/${folder.id}/import`}
                      aria-label={`${t("settings.folders.import")} : ${folder.path}`}
                    >
                      {t("settings.folders.import")}
                    </Link>
                  </td>
                  <td className="narrow">
                    <button
                      type="button"
                      className="quiet"
                      disabled={remove.isPending}
                      aria-label={`${t("settings.folders.remove")} : ${folder.path}`}
                      onClick={() => remove.mutate(folder.id)}
                    >
                      {t("settings.folders.remove")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <AddRootFolder />
    </section>
  );
}

function AddRootFolder() {
  const [path, setPath] = useState("");
  const pathId = useId();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const add = useMutation({
    mutationFn: addRootFolder,
    onSuccess: async (folder) => {
      setPath("");
      await queryClient.invalidateQueries({ queryKey: ROOT_FOLDERS });
      // What the folder already holds is shown at once, to be brought in.
      await navigate(`/root-folders/${folder.id}/import`);
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    add.mutate({ path: path.trim() });
  }

  return (
    <>
      <form className="search" onSubmit={submit}>
        <label htmlFor={pathId}>{t("settings.folders.add.label")}</label>
        <input
          id={pathId}
          type="text"
          required
          spellCheck={false}
          autoComplete="off"
          value={path}
          onChange={(event) => setPath(event.target.value)}
        />
        <button type="submit" disabled={path.trim() === "" || add.isPending}>
          {t("settings.folders.add.submit")}
        </button>
      </form>
      <p role="alert" className="error">
        {add.isError ? problemText(add.error) : ""}
      </p>
    </>
  );
}
