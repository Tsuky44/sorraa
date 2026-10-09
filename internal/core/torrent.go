package core

import (
	"crypto/sha1" //nolint:gosec // BitTorrent v1 identifies a torrent by a SHA-1: it is not a choice
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// ErrInvalidTorrent reports something that is not a torrent: a file that
// is not one, or a magnet link without a BitTorrent v1 hash.
var ErrInvalidTorrent = errors.New("not a torrent")

const (
	// maxBencodeDepth bounds the nesting read in a torrent file.
	maxBencodeDepth = 64
	infoHashLength  = 20
	magnetHashURN   = "urn:btih:"
)

// TorrentInfoHash returns the info hash of a torrent file, in lower-case
// hexadecimal: what a download client knows the torrent by.
func TorrentInfoHash(file []byte) (string, error) {
	if len(file) == 0 || file[0] != 'd' {
		return "", fmt.Errorf("%w: not a bencoded dictionary", ErrInvalidTorrent)
	}

	at := 1
	for at < len(file) && file[at] != 'e' {
		key, next, err := bencodeString(file, at)
		if err != nil {
			return "", err
		}
		end, err := bencodeSkip(file, next, 0)
		if err != nil {
			return "", err
		}
		if key == "info" {
			if file[next] != 'd' {
				return "", fmt.Errorf("%w: its info is not a dictionary", ErrInvalidTorrent)
			}
			sum := sha1.Sum(file[next:end]) //nolint:gosec // as above

			return hex.EncodeToString(sum[:]), nil
		}
		at = end
	}

	return "", fmt.Errorf("%w: no info dictionary", ErrInvalidTorrent)
}

// bencodeString reads the string that starts at at and returns it with the
// position after it.
func bencodeString(data []byte, at int) (string, int, error) {
	colon := at
	for colon < len(data) && data[colon] >= '0' && data[colon] <= '9' {
		colon++
	}
	if colon == at || colon >= len(data) || data[colon] != ':' {
		return "", 0, fmt.Errorf("%w: a string is expected at byte %d", ErrInvalidTorrent, at)
	}
	length, err := strconv.Atoi(string(data[at:colon]))
	if err != nil || length > len(data)-colon-1 {
		return "", 0, fmt.Errorf("%w: a string runs past the end of the file", ErrInvalidTorrent)
	}
	start := colon + 1

	return string(data[start : start+length]), start + length, nil
}

// bencodeSkip returns the position after the value that starts at at.
func bencodeSkip(data []byte, at, depth int) (int, error) {
	if at >= len(data) {
		return 0, fmt.Errorf("%w: the file stops midway", ErrInvalidTorrent)
	}
	if depth > maxBencodeDepth {
		return 0, fmt.Errorf("%w: nested too deep", ErrInvalidTorrent)
	}

	switch data[at] {
	case 'i':
		end := at + 1
		for end < len(data) && data[end] != 'e' {
			end++
		}
		if end >= len(data) {
			return 0, fmt.Errorf("%w: the file stops midway", ErrInvalidTorrent)
		}

		return end + 1, nil
	case 'l', 'd':
		isDict := data[at] == 'd'
		at++
		for at < len(data) && data[at] != 'e' {
			var err error
			if isDict {
				if _, at, err = bencodeString(data, at); err != nil {
					return 0, err
				}
			}
			if at, err = bencodeSkip(data, at, depth+1); err != nil {
				return 0, err
			}
		}
		if at >= len(data) {
			return 0, fmt.Errorf("%w: the file stops midway", ErrInvalidTorrent)
		}

		return at + 1, nil
	default:
		_, next, err := bencodeString(data, at)

		return next, err
	}
}

// IsMagnet tells a magnet link from any other address.
func IsMagnet(link string) bool {
	return strings.HasPrefix(strings.ToLower(link), "magnet:")
}

// MagnetInfoHash returns the BitTorrent v1 info hash a magnet link names,
// in lower-case hexadecimal.
func MagnetInfoHash(link string) (string, error) {
	if !IsMagnet(link) {
		return "", fmt.Errorf("%w: not a magnet link", ErrInvalidTorrent)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		return "", fmt.Errorf("%w: a magnet link that cannot be read", ErrInvalidTorrent)
	}

	for _, topic := range parsed.Query()["xt"] {
		if len(topic) < len(magnetHashURN) || !strings.EqualFold(topic[:len(magnetHashURN)], magnetHashURN) {
			continue
		}
		hash := topic[len(magnetHashURN):]
		// 40 hexadecimal digits, or the same 20 bytes in base32.
		if raw, err := hex.DecodeString(hash); err == nil && len(raw) == infoHashLength {
			return strings.ToLower(hash), nil
		}
		if raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(hash)); err == nil && len(raw) == infoHashLength {
			return hex.EncodeToString(raw), nil
		}
	}

	return "", fmt.Errorf("%w: a magnet link without a BitTorrent v1 hash", ErrInvalidTorrent)
}
