package paths

import (
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"slime/internal/env"
)

const DefaultListen = "127.0.0.1:47241"

// LocalUser is the name of the user running Slime: $USER ($USERNAME on
// Windows), else the account the OS reports without a DOMAIN\ prefix, else "".
func LocalUser() string {
	for _, name := range []string{"USER", "USERNAME"} {
		if u := os.Getenv(name); u != "" {
			return u
		}
	}
	if u, err := user.Current(); err == nil {
		return stripDomain(u.Username)
	}
	return ""
}

// stripDomain turns Windows' DOMAIN\user into user: it becomes a default SSH user name.
func stripDomain(u string) string {
	if i := strings.LastIndexByte(u, '\\'); i >= 0 {
		return u[i+1:]
	}
	return u
}

func Addr() string {
	if v := env.Get("ADDR"); v != "" {
		return v
	}
	return DefaultListen
}

func PidFile(dataDir string) string {
	return filepath.Join(dataDir, "keel-serve.pid")
}

// TokenFile holds the secret that authenticates clients of slime serve.
func TokenFile(dataDir string) string {
	return filepath.Join(dataDir, "keel-serve.token")
}

// MCPTokenFile holds the secret slime mcp (the Claude Code bridge) sends.
// It opens only /api/mcp/, never the rest of the API.
func MCPTokenFile(dataDir string) string {
	return filepath.Join(dataDir, "keel-mcp.token")
}

func DataDir() string {
	if v := env.Get("DATA"); v != "" {
		return v
	}
	if dir, ok := portable(); ok {
		return dir
	}
	dir, err := os.UserConfigDir()
	if err == nil && dir != "" {
		return filepath.Join(dir, "keel")
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		return filepath.Join(home, ".keel")
	}
	return "data"
}

// SSHDir is the folder whose config the first-run import reads: ~/.ssh,
// or SLIME_SSH_DIR (tests point it at a fixture so they never read the real
// one). ~ in that config stands for the folder above it.
func SSHDir() string {
	if v := env.Get("SSH_DIR"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".ssh")
}

// portable is the data folder of a portable Windows copy: a folder named
// data next to the executable (the portable zip ships one; the installer does
// not). Checked once.
var portable = sync.OnceValues(func() (string, bool) {
	if runtime.GOOS != "windows" {
		return "", false
	}
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	return portableDir(filepath.Dir(exe))
})

func portableDir(exeDir string) (string, bool) {
	dir := filepath.Join(exeDir, "data")
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		return dir, true
	}
	return "", false
}

// Portable reports a portable Windows copy: its data stays in the data folder
// next to Slime.exe and the vault never touches the machine's Credential
// Manager.
func Portable() bool {
	_, ok := portable()
	return ok
}
