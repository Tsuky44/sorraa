package smb_test

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/remotefs/smb"
	"github.com/Tsuky44/sorraa/internal/core"
)

// No pure Go SMB server exists (ADR 0019): the protocol itself is not
// tested here, only what the connector says of a host that does not answer.
func TestDialNamesAnUnreachableHost(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	share, err := core.NewRemoteShare(core.RemoteShareDraft{
		Name: "NAS", Protocol: core.RemoteShareSMB, Host: "127.0.0.1", Port: port, Username: "me", Password: "secret", Share: "media",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := smb.New().Dial(context.Background(), share); !errors.Is(err, core.ErrRemoteShareUnreachable) {
		t.Errorf("Dial(closed port) error = %v, want %v", err, core.ErrRemoteShareUnreachable)
	}
}
