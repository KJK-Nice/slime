package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPidFile(t *testing.T) {
	got := PidFile("/tmp/keel-data")
	if got != "/tmp/keel-data/keel-serve.pid" {
		t.Fatalf("PidFile = %q", got)
	}
}

func TestAddrDefaultIsLoopback(t *testing.T) {
	t.Setenv("SLIME_ADDR", "")
	_ = os.Unsetenv("SLIME_ADDR")
	if Addr() != DefaultListen {
		t.Fatalf("Addr() = %q", Addr())
	}
}

func TestAddrOverride(t *testing.T) {
	t.Setenv("SLIME_ADDR", "0.0.0.0:9")
	if Addr() != "0.0.0.0:9" {
		t.Fatalf("Addr() = %q", Addr())
	}
}

func TestDataDirOverride(t *testing.T) {
	t.Setenv("SLIME_DATA", "/tmp/keel-test-data")
	if DataDir() != "/tmp/keel-test-data" {
		t.Fatalf("DataDir() = %q", DataDir())
	}
}

func TestDataDirUsesConfig(t *testing.T) {
	t.Setenv("SLIME_DATA", "")
	_ = os.Unsetenv("SLIME_DATA")
	got := DataDir()
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	want := filepath.Join(cfg, "keel")
	if got != want {
		t.Fatalf("DataDir() = %q, want %q", got, want)
	}
}

func TestStripDomain(t *testing.T) {
	for in, want := range map[string]string{`CORP\ada`: "ada", "ada": "ada", "": ""} {
		if got := stripDomain(in); got != want {
			t.Errorf("stripDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPortableDir(t *testing.T) {
	exeDir := t.TempDir()
	if _, ok := portableDir(exeDir); ok {
		t.Fatal("portable without a data folder")
	}
	data := filepath.Join(exeDir, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, ok := portableDir(exeDir); !ok || got != data {
		t.Fatalf("portableDir = %q, %v; want %q, true", got, ok, data)
	}
}
