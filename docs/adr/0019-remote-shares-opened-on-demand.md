# 0019. Remote shares, opened when an import needs them

- Status: Accepted
- Date: 2026-10-23

## Context

A download client often runs on another machine, a seedbox for instance. EF-24 maps the paths the client gives to the paths sorraa sees, but it assumes sorraa sees them: the folder of the seedbox has to be mounted on the host, then mounted again in the container, with the same layout. That is the part of Sonarr and Radarr nobody likes: an FTP, SSH or SMB mount kept alive for the container, only to read a file once in a while.

## Decision

- A **remote share** is a declared place a download is read from: a protocol (`sftp`, `ftp`, `ftps`, `smb`), a host, a port, a user, a sealed password (ADR 0014) and, for SMB, the name of the share. Shares are managed under `/api/v1/remote-shares`, like download clients, with a connection test that names the failure.
- A **path mapping may name a share** (`remoteShareId`). Its local path is then a path *on the share*, not on the disk of sorraa. Without a share the mapping is what it was.
- sorraa **connects only when an import needs the share** and closes the connection when the import ends: one connection per import, not one per file, and nothing stays mounted or connected between two imports.
- Files go through `fileops` as before (invariant 7). A file of a share is **always copied**, since a hard link cannot cross machines: the copy is journaled and written under a temporary name before it is renamed. The mode "move" removes the file on the share after a whole copy; "copy" and "hard link" leave it, so it keeps seeding.
- A connector of the new family `connector/remotefs` (one package per protocol) implements `core.RemoteFS`, which lists, opens and removes files. `core` carries only that interface; the protocols and their libraries stay in the connectors.
- **SSH host keys are pinned on first use**: the fingerprint seen by the first successful connection is stored with the share, and a later connection that sees another one fails with a named error instead of sending the password to it.
- Libraries: `github.com/pkg/sftp` with `golang.org/x/crypto/ssh`, `github.com/jlaffaye/ftp`, `github.com/cloudsoda/go-smb2`. All are pure Go, which keeps ADR 0004 intact (no cgo).

## Consequences

- A seedbox needs no mount at all: its address and credentials are enough, and the container needs no privileges nor FUSE.
- Every import of a remote download copies the whole file through sorraa: the speed is the one of the link, and the free space of the library has to hold the copy.
- The SMB and FTPS connectors are covered by tests of their own logic, not by a test against a real server (no pure Go SMB server exists); the SFTP and FTP connectors are tested against in-process servers.
- The self-signed certificate of an FTPS server is refused for now; a setting for it is added when someone needs it.
- Browsing a share to pick a folder, and following the download while it is still in progress, are not part of this decision.

## Alternatives considered

- Mounting the share inside the container (rclone, sshfs, cifs): works, needs privileges or a sidecar and a mount that outlives the work, which is what is being removed.
- Letting the download client push the files: not offered by qBittorrent, and a different product for each client.
- One generic connector over rclone as a library: large, and pulls in far more than three protocols.
