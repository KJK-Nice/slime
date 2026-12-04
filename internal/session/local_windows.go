package session

import (
	"fmt"
	"os"
	"os/exec"
	"sync"

	"github.com/aymanbagabas/go-pty"
)

// localBridge on Windows runs the shell in a ConPTY (creack/pty has none).
type localBridge struct {
	pty  pty.Pty
	cmd  *pty.Cmd
	once sync.Once
}

// windowsShell is pwsh, else Windows PowerShell, else %ComSpec% (cmd.exe).
func windowsShell() string {
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	if c := os.Getenv("ComSpec"); c != "" {
		return c
	}
	return "cmd.exe"
}

func openLocal(cols, rows int) (Bridge, error) {
	p, err := pty.New()
	if err != nil {
		return nil, fmt.Errorf("start local pty: %w", err)
	}
	cmd := p.Command(windowsShell())
	if dir := localWorkingDir(); dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(shellEnv(os.Environ()),
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
	)
	b := &localBridge{pty: p, cmd: cmd}
	if err := b.Resize(cols, rows); err != nil {
		_ = p.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("start local pty: %w", err)
	}
	return b, nil
}

func (b *localBridge) Read(p []byte) (int, error)  { return b.pty.Read(p) }
func (b *localBridge) Write(p []byte) (int, error) { return b.pty.Write(p) }

func (b *localBridge) Resize(cols, rows int) error {
	cols, rows = ClampSize(cols, rows)
	return b.pty.Resize(cols, rows)
}

func (b *localBridge) Close() error {
	var err error
	b.once.Do(func() {
		if b.cmd.Process != nil {
			err = b.cmd.Process.Kill()
			_ = b.cmd.Wait()
		}
		_ = b.pty.Close()
	})
	return err
}
