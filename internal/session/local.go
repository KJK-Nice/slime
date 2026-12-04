package session

import (
	"io"
	"os"
	"strings"

	"slime/internal/store"
)

// shellEnv returns environ without the daemon's secret variables
// (store.SecretEnv): a program in a local shell can read its own
// environment.
func shellEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
next:
	for _, kv := range environ {
		for _, name := range store.SecretEnv {
			if strings.HasPrefix(kv, name+"=") {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

func localWorkingDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func (b *localBridge) ExitKind() ExitKind { return ExitClean }

var _ io.ReadWriter = (*localBridge)(nil)
