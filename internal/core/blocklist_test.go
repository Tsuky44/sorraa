package core_test

import (
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestDecideRejectsABlockedReleaseByItsIdentity(t *testing.T) {
	t.Parallel()

	const hash = "0123456789abcdef0123456789abcdef01234567"
	blocked := []core.BlockedRelease{
		{ReleaseName: "The.Matrix.1999.1080p.BluRay.x264-BAD", Indexer: "Tracker", InfoHash: hash, GUID: "https://tracker.example/t/1"},
		{ReleaseName: "The.Matrix.1999.720p.WEB-DL.x264-NEWS", Indexer: "Usenet", GUID: "a1b2c3"},
		// Blocked before the identities were kept: its name alone.
		{ReleaseName: "The.Matrix.1999.1080p.WEB-DL.x264-OLD"},
	}
	release := func(name, indexer, infoHash, guid string) core.ReleaseInfo {
		return core.ReleaseInfo{
			Name: name, Indexer: indexer, InfoHash: infoHash, GUID: guid, Source: core.SourceBluray, Resolution: 1080, Revision: 1,
		}
	}
	tests := []struct {
		name    string
		release core.ReleaseInfo
		blocked bool
	}{
		{"the same name, however it is cased", release("the.matrix.1999.1080p.bluray.x264-bad", "", "", ""), true},
		{"the same torrent under another name", release("The.Matrix.1999.1080p.BluRay.x264-RENAMED", "Other tracker", hash, ""), true},
		{"the info hash written in capitals", release("Another.Name", "", "0123456789ABCDEF0123456789ABCDEF01234567", ""), true},
		{"the same release at the same indexer, renamed", release("The.Matrix.1999.720p.WEB-DL-NEWS", "Usenet", "", "a1b2c3"), true},
		{"the same identifier at another indexer is another release", release("Something.Else", "Other usenet", "", "a1b2c3"), false},
		{"an old entry still matches by name", release("The.Matrix.1999.1080p.WEB-DL.x264-OLD", "", "", ""), true},
		{"another release", release("The.Matrix.1999.1080p.BluRay.x264-GOOD", "Tracker", "ffffffffffffffffffffffffffffffffffffffff", "https://tracker.example/t/2"), false},
		{"a release that says nothing of itself", release("", "", "", ""), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			decision := core.Decide(core.Target{Profile: hd(t), Blocked: blocked}, test.release)
			got := len(decision.Rejections) == 1 && decision.Rejections[0].Reason == core.RejectBlocklisted
			if got != test.blocked || decision.Accepted == test.blocked {
				t.Errorf("Decide = %+v, want blocked %v", decision, test.blocked)
			}
		})
	}
}

func TestAFailedGrabIsBlockedWithItsIdentity(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	torrent := core.Grab{
		MediaID: 1, Indexer: "Tracker", ReleaseName: "A-B", GUID: "https://tracker.example/t/1", Protocol: core.DownloadTorrent,
		DownloadID: "0123456789ABCDEF0123456789ABCDEF01234567", Message: "error",
	}
	if got := torrent.Blocked(now); got.InfoHash != "0123456789abcdef0123456789abcdef01234567" || got.GUID != torrent.GUID || got.Indexer != "Tracker" {
		t.Errorf("Blocked(torrent) = %+v, want its info hash, in lower case, and its GUID", got)
	}
	usenet := core.Grab{MediaID: 1, Indexer: "Usenet", ReleaseName: "A-B", GUID: "a1b2c3", Protocol: core.DownloadUsenet, DownloadID: "SABnzbd_nzo_1"}
	if got := usenet.Blocked(now); got.InfoHash != "" || got.GUID != "a1b2c3" {
		t.Errorf("Blocked(usenet) = %+v, want no info hash and its GUID", got)
	}
}
