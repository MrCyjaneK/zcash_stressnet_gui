// Package stack controls the local docker compose project.
package stack

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const composeFile = "docker-compose.yml"

// Images built by docker-compose.yml. Create and Start build them only when missing.
var images = []string{
	"zcash-stressnet-zebra:local",
	"zcash-stressnet-lightwalletd:local",
	"zcash-stressnet-faucet:local",
}

// Stack is the compose project living in Root.
type Stack struct {
	Root string
}

// FindRoot locates the directory that contains docker-compose.yml.
func FindRoot() (string, error) {
	var starts []string
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, start := range starts {
		dir := start
		for {
			if _, err := os.Stat(filepath.Join(dir, composeFile)); err == nil {
				return dir, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", fmt.Errorf("docker-compose.yml not found; run this from the zcash_stressnet directory")
}

// EnsureImages builds the stack the first time the images are absent.
func (s Stack) EnsureImages(ctx context.Context, progress func(string)) error {
	missing := false
	for _, image := range images {
		cmd := exec.CommandContext(ctx, "docker", "image", "inspect", image)
		cmd.Stdout = nil
		cmd.Stderr = nil
		if err := cmd.Run(); err != nil {
			missing = true
			break
		}
	}
	if !missing {
		return nil
	}
	_, err := s.runProgress(ctx, progress, "build")
	return err
}

// Up starts the stack in the background. Existing chain data is kept.
func (s Stack) Up(ctx context.Context) error {
	_, err := s.run(ctx, "up", "-d")
	return err
}

// Stop stops containers without deleting chain data.
func (s Stack) Stop(ctx context.Context) error {
	_, err := s.run(ctx, "stop")
	return err
}

// Down removes containers and named volumes.
func (s Stack) Down(ctx context.Context) error {
	_, err := s.run(ctx, "down", "-v", "--remove-orphans")
	return err
}

// ServiceRunning reports whether a compose service is currently running.
func (s Stack) ServiceRunning(ctx context.Context, service string) (bool, error) {
	out, err := s.run(ctx, "ps", "--status", "running", "--services")
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == service {
			return true, nil
		}
	}
	return false, nil
}

func (s Stack) run(ctx context.Context, args ...string) (string, error) {
	return s.runProgress(ctx, nil, args...)
}

func (s Stack) runProgress(ctx context.Context, progress func(string), args ...string) (string, error) {
	full := append([]string{"compose", "-f", composeFile}, args...)
	cmd := exec.CommandContext(ctx, "docker", full...)
	cmd.Dir = s.Root
	// Plain progress prints one line per step. The default TTY renderer
	// only redraws a status bar, which is useless in the log pane.
	cmd.Env = append(os.Environ(), "BUILDKIT_PROGRESS=plain")
	buf := &tailWriter{max: 64 * 1024}
	if progress != nil {
		buf.onChange = func(text string) {
			progress(lastLines(text, 14))
		}
	}
	cmd.Stdout = buf
	cmd.Stderr = buf
	err := cmd.Run()
	out := buf.String()
	if progress != nil && strings.TrimSpace(out) != "" {
		progress(lastLines(out, 14))
	}
	if err != nil {
		detail := strings.TrimSpace(out)
		if detail == "" {
			return out, fmt.Errorf("docker %s: %w", strings.Join(full, " "), err)
		}
		return out, fmt.Errorf("docker %s: %w\n%s", strings.Join(full, " "), err, lastLines(detail, 20))
	}
	return out, nil
}

// lastLines returns the last n lines, which is what fits in the log pane.
func lastLines(s string, n int) string {
	s = strings.TrimRight(s, "\n")
	if s == "" || n <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// tailWriter keeps the last max bytes written to it and reports that text
// while the command is still running.
type tailWriter struct {
	mu       sync.Mutex
	buf      []byte
	max      int
	onChange func(string)
	last     time.Time
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.buf = append(w.buf, p...)
	if w.max > 0 && len(w.buf) > w.max {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.max:]...)
	}
	text := string(w.buf)
	var notify func(string)
	if w.onChange != nil && (w.last.IsZero() || time.Since(w.last) >= 200*time.Millisecond) {
		w.last = time.Now()
		notify = w.onChange
	}
	w.mu.Unlock()
	if notify != nil {
		notify(strings.TrimSpace(text))
	}
	return len(p), nil
}

func (w *tailWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(bytes.TrimSpace(w.buf))
}
