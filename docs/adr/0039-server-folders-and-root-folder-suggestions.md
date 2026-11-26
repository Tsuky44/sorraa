# 0039. Server folders and root folder suggestions

- Status: Accepted
- Date: 2026-11-26

## Context

Declaring a root folder (EF-04) means typing a path exactly as the server sees it. In a container that path is not the one of the host (`/mnt/user/Films` on the host is `/media/Films` inside), so the person has to remember the volumes they mapped and type them without a mistake. sorraa can see those folders itself: it can list what the server holds and recognise what looks like a library.

Both need a route that reads the file system of the server on behalf of an API caller. Which folders it may show, and to whom, is the security question of this decision.

## Decision

### Two read-only routes

- **`GET /server-folders?path=`** lists the sub-folders of one folder of the server, by name, sorted, paginated by cursor (200 by default, 500 at most). Each item carries its absolute path and, when it is a root folder already, its id. The page says the folder above and the room free on its volume. Without `path`, the items are the **places** to start from: the mount points that are not the system's own (read from `/proc/self/mountinfo` on Linux), the folders commonly holding media that exist (`/media`, `/mnt`, `/srv`, `/data`, `/storage`, `/volume1`, `/share`, `/Volumes/*`), the home of the process, the drives on Windows.
- **`GET /root-folder-suggestions`** returns at most 12 folders that look like a library and are not declared yet, best first. Each carries its path, the kind of media it suits (`movie`, `series`, or none when the content is mixed), how many videos it holds, the room free on its volume and the **reasons** it is proposed, as typed values (`mount_point`, `library_name`, `several_titles`, `episodes`, `films`), so that the interface says why (EA-04). A second list names the folders left out on purpose, with their reason (`download_folder`, `root_folder`).

### What a suggestion is

The survey walks each place but the top of the tree (only listed) up to five levels deep, at most 100 000 entries and 10 000 videos per place, within a budget of five seconds for the whole request; a count that hit a cap is reported as a lower bound. It keeps, for each folder at most two levels below a place, the number of videos, the share of them that are episodes and the number of distinct titles (each folder directly under it, a season folder standing for the folder itself, and each title its own video files name, as `internal/parser` reads them). The choice is a pure function in `core`:

- A folder is proposed when its name is the name of a library (Films, Movies, Séries, Series, TV, Shows, Anime and their usual variants) or when it holds at least ten videos of at least three titles and is a mount point or directly under a place (a home or the top of a drive, which holds the system, never is by its content alone).
- Its kind comes from the content when at least ten videos say it (more than 60 % episodes: series; less than 20 %: films), else from its name.
- A folder is not proposed under another proposed folder, nor above one (`/media` is not proposed when `/media/Films` and `/media/Series` are), nor inside, above or at a declared root folder, nor at or under the local path of a path mapping or a folder named like a download area (`downloads`, `torrents`, `usenet`, `complete`, `incomplete`).

Adding a suggestion is the existing `POST /root-folders`; the interface asks for the folder to be the default of its kind when that kind has none yet.

### Security

- **Same guard as the rest of the API** (ADR 0023, ADR 0024): when access is required, a call from beyond the machine needs a session or a key. No route is exempt.
- **Names of folders only.** Neither route returns a file name, a file's content, its size or its owner. Suggestions give counts, not names.
- **Whatever the process can read, minus the pseudo file systems.** `/proc`, `/sys` and `/dev` and what is under them are refused (`folder_not_browsable`), and so are folders whose name starts with a dot. Anything else the process can read is listed. This gives no new power: a caller that can reach the API can already declare any directory as a root folder and list the videos under it (`/root-folders/{id}/folders`). What it adds is that the folders can be found without knowing their names.
- In a container the process sees only the volumes it was given, so the list is the mapping the person made. A sorraa installed on the host shows the host's folder tree to whoever may call the API; that is the case to protect with access required (ADR 0024).
- Nothing is written, created or followed outside the call: a symbolic link to a folder is listed as a folder and opened only if asked for.

## Consequences

- The person picks a folder in a browser of the server's folders, or adds a proposed one in one click; typing a path stays possible.
- A survey costs disk reads on every visit of the screen: it is bounded (entries, videos, time) and nothing is kept between two calls. On a slow network share the counts may come back as lower bounds.
- The rules of what is a library live in one pure function with table tests; a layout they get wrong is a test case added.
- Not done here: an allow-list of folders to browse in the configuration file, browsing a remote share (ADR 0019), the free space of declared root folders in their list.

## Alternatives considered

- **An allow-list in the configuration file**: the safest, but the person has to write down the folders before they can pick them, which is what this decision removes. It can be added later without changing the routes.
- **Only the mount points and their children**: misses the libraries of an installation on the host, which are seldom mount points of their own.
- **Returning file names in the browser**, to recognise a library by eye: more than needed to pick a folder, and more exposure.
- **Refusing to browse when access is not required**: in a container every call looks remote, so the people who need the browser most would be the ones refused.
