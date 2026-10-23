package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestRemoteSharesRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	draft := core.RemoteShareDraft{Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "box.example.net", Username: "me", Password: "v1.sealed"}
	made, err := core.NewRemoteShare(draft)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateRemoteShare(ctx, made)
	if err != nil || created.ID == 0 {
		t.Fatalf("CreateRemoteShare() = %+v, %v", created, err)
	}
	if got, err := s.RemoteShare(ctx, created.ID); err != nil || got != created {
		t.Errorf("RemoteShare() = %+v, %v; want %+v", got, err, created)
	}
	if _, err := s.CreateRemoteShare(ctx, made); !errors.Is(err, core.ErrRemoteShareExists) {
		t.Errorf("CreateRemoteShare(same name) error = %v, want %v", err, core.ErrRemoteShareExists)
	}

	if err := s.PinRemoteShareHostKey(ctx, created.ID, "SHA256:abc"); err != nil {
		t.Fatalf("PinRemoteShareHostKey() error = %v", err)
	}
	pinned, _ := s.RemoteShare(ctx, created.ID)
	if pinned.HostKey != "SHA256:abc" {
		t.Errorf("HostKey = %q, want the pinned one", pinned.HostKey)
	}

	pinned.Host = "other.example.net"
	if err := s.UpdateRemoteShare(ctx, pinned); err != nil {
		t.Fatalf("UpdateRemoteShare() error = %v", err)
	}
	if list, err := s.RemoteShares(ctx); err != nil || len(list) != 1 || list[0] != pinned {
		t.Errorf("RemoteShares() = %+v, %v; want the updated share", list, err)
	}
	if _, err := s.RemoteShare(ctx, 99); !errors.Is(err, core.ErrRemoteShareNotFound) {
		t.Errorf("RemoteShare(unknown) error = %v, want %v", err, core.ErrRemoteShareNotFound)
	}
	if err := s.DeleteRemoteShare(ctx, 99); !errors.Is(err, core.ErrRemoteShareNotFound) {
		t.Errorf("DeleteRemoteShare(unknown) error = %v, want %v", err, core.ErrRemoteShareNotFound)
	}
}

func TestARemoteShareAPathMappingPointsToStays(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	client, err := s.CreateDownloadClient(ctx, downloadClient(t, core.DownloadClientDraft{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080"}))
	if err != nil {
		t.Fatal(err)
	}
	made, _ := core.NewRemoteShare(core.RemoteShareDraft{Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "box"})
	share, err := s.CreateRemoteShare(ctx, made)
	if err != nil {
		t.Fatal(err)
	}

	mapping, _ := core.NewPathMapping(client.ID, "/downloads", "/home/me/files")
	mapping.RemoteShareID = share.ID
	created, err := s.CreatePathMapping(ctx, mapping)
	if err != nil {
		t.Fatalf("CreatePathMapping() error = %v", err)
	}
	if list, err := s.PathMappings(ctx); err != nil || len(list) != 1 || list[0] != created || list[0].RemoteShareID != share.ID {
		t.Errorf("PathMappings() = %+v, %v; want the mapping with its share", list, err)
	}

	if err := s.DeleteRemoteShare(ctx, share.ID); !errors.Is(err, core.ErrRemoteShareInUse) {
		t.Errorf("DeleteRemoteShare(in use) error = %v, want %v", err, core.ErrRemoteShareInUse)
	}
	if err := s.DeletePathMapping(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRemoteShare(ctx, share.ID); err != nil {
		t.Errorf("DeleteRemoteShare() error = %v", err)
	}

	unknown, _ := core.NewPathMapping(client.ID, "/other", "/x")
	unknown.RemoteShareID = 77
	if _, err := s.CreatePathMapping(ctx, unknown); !errors.Is(err, core.ErrRemoteShareNotFound) {
		t.Errorf("CreatePathMapping(unknown share) error = %v, want %v", err, core.ErrRemoteShareNotFound)
	}
}
