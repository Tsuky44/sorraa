package core_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNewRemoteShare(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		draft    core.RemoteShareDraft
		wantPort int
		wantErr  bool
	}{
		{"sftp takes its default port", core.RemoteShareDraft{Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "box.example.net"}, 22, false},
		{"a stated port is kept", core.RemoteShareDraft{Name: "Seedbox", Protocol: core.RemoteShareFTP, Host: "box.example.net", Port: 2121}, 2121, false},
		{"smb names its share", core.RemoteShareDraft{Name: "NAS", Protocol: core.RemoteShareSMB, Host: "192.168.1.5", Share: "/media/"}, 445, false},
		{"smb without a share", core.RemoteShareDraft{Name: "NAS", Protocol: core.RemoteShareSMB, Host: "nas"}, 0, true},
		{"no name", core.RemoteShareDraft{Protocol: core.RemoteShareSFTP, Host: "box"}, 0, true},
		{"unknown protocol", core.RemoteShareDraft{Name: "x", Protocol: "webdav", Host: "box"}, 0, true},
		{"a host with a scheme", core.RemoteShareDraft{Name: "x", Protocol: core.RemoteShareSFTP, Host: "sftp://box"}, 0, true},
		{"a port out of range", core.RemoteShareDraft{Name: "x", Protocol: core.RemoteShareSFTP, Host: "box", Port: 70000}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			share, err := core.NewRemoteShare(tt.draft)
			if tt.wantErr {
				if !errors.Is(err, core.ErrInvalid) {
					t.Fatalf("NewRemoteShare() error = %v, want ErrInvalid", err)
				}

				return
			}
			if err != nil {
				t.Fatalf("NewRemoteShare() error = %v", err)
			}
			if share.Port != tt.wantPort {
				t.Errorf("Port = %d, want %d", share.Port, tt.wantPort)
			}
		})
	}
}

func TestNewRemoteShareKeepsShareNameOfSMBOnly(t *testing.T) {
	t.Parallel()

	smb, _ := core.NewRemoteShare(core.RemoteShareDraft{Name: "NAS", Protocol: core.RemoteShareSMB, Host: "nas", Share: `\media\`})
	if smb.Share != "media" {
		t.Errorf("smb Share = %q, want %q", smb.Share, "media")
	}
	sftp, _ := core.NewRemoteShare(core.RemoteShareDraft{Name: "Box", Protocol: core.RemoteShareSFTP, Host: "box", Share: "ignored"})
	if sftp.Share != "" {
		t.Errorf("sftp Share = %q, want none", sftp.Share)
	}
}

func TestRemoteShareFailureOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want core.RemoteShareFailure
	}{
		{fmt.Errorf("dial: %w", core.ErrRemoteShareUnreachable), core.RemoteShareFailureUnreachable},
		{core.ErrRemoteShareUnauthorized, core.RemoteShareFailureUnauthorized},
		{core.ErrRemoteShareHostKeyChanged, core.RemoteShareFailureHostKeyChanged},
		{core.ErrRemoteSharePasswordUnreadable, core.RemoteShareFailurePasswordUnreadable},
		{errors.New("boom"), ""},
	}
	for _, tt := range tests {
		if got := core.RemoteShareFailureOf(tt.err); got != tt.want {
			t.Errorf("RemoteShareFailureOf(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestResolvePathSaysWhichShareHoldsTheFiles(t *testing.T) {
	t.Parallel()

	mappings := []core.PathMapping{
		{DownloadClientID: 1, Remote: "/downloads", Local: "/home/user/files", RemoteShareID: 7},
		{DownloadClientID: 1, Remote: "/other", Local: "/mnt/other"},
	}

	local, share := core.ResolvePath(mappings, 1, "/downloads/Film (2020)/film.mkv")
	if local != "/home/user/files/Film (2020)/film.mkv" || share != 7 {
		t.Errorf("ResolvePath() = %q, %d; want the path on share 7", local, share)
	}
	if local, share := core.ResolvePath(mappings, 1, "/other/x.mkv"); local != "/mnt/other/x.mkv" || share != 0 {
		t.Errorf("ResolvePath() = %q, %d; want a path of the local disk", local, share)
	}
}
