package main

import "testing"

func TestRequireLoopback(t *testing.T) {
	t.Parallel()

	tests := []struct {
		listen string
		wantOK bool
	}{
		{"127.0.0.1:8787", true},
		{"localhost:8787", true},
		{"[::1]:8787", true},
		{":8787", false},
		{"0.0.0.0:8787", false},
		{"192.168.1.10:8787", false},
		{"sorraa.example:8787", false},
		{"not-an-address", false},
	}

	for _, tt := range tests {
		t.Run(tt.listen, func(t *testing.T) {
			t.Parallel()

			err := requireLoopback(tt.listen)
			if (err == nil) != tt.wantOK {
				t.Errorf("requireLoopback(%q) error = %v, want ok = %v", tt.listen, err, tt.wantOK)
			}
		})
	}
}

func TestLoadConfigDefaultsToTheLocalMachine(t *testing.T) {
	t.Parallel()

	cfg := loadConfig(func(string) string { return "" })
	if cfg.listen != "127.0.0.1:8787" || cfg.dataDir != "data" {
		t.Errorf("loadConfig() = %+v", cfg)
	}
}

func TestLoadConfigAllowRemoteIsOptIn(t *testing.T) {
	t.Parallel()

	if loadConfig(func(string) string { return "" }).allowRemote {
		t.Error("allowRemote must be off by default")
	}
	on := loadConfig(func(k string) string {
		if k == "SORRAA_ALLOW_REMOTE" {
			return "true"
		}

		return ""
	})
	if !on.allowRemote {
		t.Error("SORRAA_ALLOW_REMOTE=true must enable allowRemote")
	}
}
