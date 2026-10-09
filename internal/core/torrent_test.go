package core_test

import (
	"crypto/sha1" //nolint:gosec // BitTorrent v1 identifies a torrent by a SHA-1
	"encoding/base32"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// A torrent whose info dictionary is exactly `d6:lengthi12e4:name5:a.mkv12:piece lengthi16384e6:pieces20:AAAAAAAAAAAAAAAAAAAAe`.
const (
	torrentInfo = "d6:lengthi12e4:name5:a.mkv12:piece lengthi16384e6:pieces20:AAAAAAAAAAAAAAAAAAAAe"
	torrentFile = "d8:announce27:http://tracker.example/abcd13:announce-listll27:http://tracker.example/abcdee4:info" + torrentInfo + "e"
)

func TestTorrentInfoHash(t *testing.T) {
	t.Parallel()

	sum := sha1.Sum([]byte(torrentInfo)) //nolint:gosec // as above
	got, err := core.TorrentInfoHash([]byte(torrentFile))
	if err != nil || got != hex.EncodeToString(sum[:]) {
		t.Errorf("TorrentInfoHash() = %q, %v; want the SHA-1 of the info dictionary", got, err)
	}

	for name, data := range map[string]string{
		"a web page":             "<html><body>Please log in</body></html>",
		"an empty file":          "",
		"a list, not a file":     "l4:infoe",
		"no info dictionary":     "d8:announce3:urle",
		"info that is no dict":   "d4:info3:abce",
		"a truncated file":       torrentFile[:len(torrentFile)-10],
		"a string past the end":  "d4:infod4:name99:abcee",
		"a negative length":      "d4:infod4:name-1:ee",
		"nesting without bottom": "d4:info" + strings.Repeat("l", 5000) + strings.Repeat("e", 5000) + "e",
	} {
		if got, err := core.TorrentInfoHash([]byte(data)); !errors.Is(err, core.ErrInvalidTorrent) || got != "" {
			t.Errorf("TorrentInfoHash(%s) = %q, %v; want ErrInvalidTorrent", name, got, err)
		}
	}
}

func TestMagnetInfoHash(t *testing.T) {
	t.Parallel()

	const hash = "0123456789abcdef0123456789abcdef01234567"
	raw, err := hex.DecodeString(hash)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		"magnet:?xt=urn:btih:" + hash + "&dn=The.Matrix":                             hash,
		"magnet:?dn=x&xt=urn:btih:" + strings.ToUpper(hash) + "&tr=http://t.example": hash,
		// The same 20 bytes written in base32, as older links do.
		"magnet:?xt=urn:btih:" + base32.StdEncoding.EncodeToString(raw): hash,
	}
	for link, want := range tests {
		if got, err := core.MagnetInfoHash(link); err != nil || got != want {
			t.Errorf("MagnetInfoHash(%q) = %q, %v; want %q", link, got, err, want)
		}
	}

	for _, link := range []string{
		"http://tracker.example/file.torrent",
		"magnet:?dn=no-hash",
		"magnet:?xt=urn:btih:tooshort",
		"magnet:?xt=urn:btmh:1220" + hash + hash[:24],
	} {
		if got, err := core.MagnetInfoHash(link); !errors.Is(err, core.ErrInvalidTorrent) || got != "" {
			t.Errorf("MagnetInfoHash(%q) = %q, %v; want ErrInvalidTorrent", link, got, err)
		}
	}
}
