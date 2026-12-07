package cmdprofile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hijera/foxxycode-agent/internal/platform"
)

// BinaryNotFoundError reports that the profile's binary could not be resolved.
// Callers append install guidance (the detected package-manager command) to it.
type BinaryNotFoundError struct {
	Binary string
	Err    error
}

func (e *BinaryNotFoundError) Error() string {
	return fmt.Sprintf("command %q is not installed or not on PATH", e.Binary)
}

func (e *BinaryNotFoundError) Unwrap() error { return e.Err }

// ExecOptions bounds one profile run.
type ExecOptions struct {
	// CWD is the working directory of the child process.
	CWD string
	// ForbiddenRoot, when set, is a directory tree the resolved binary must
	// NOT live in — the run workspace, so a prior step cannot write a binary
	// and have the command step execute it.
	ForbiddenRoot string
	// TimeoutSeconds overrides the profile timeout when positive.
	TimeoutSeconds int
}

// lookPath is a test seam over exec.LookPath.
var lookPath = exec.LookPath

// isBatchFile reports whether path names a Windows batch file. CreateProcess
// launches one through cmd.exe, whose command-line re-parsing is an injection
// vector, so profiles may only run real executables.
func isBatchFile(path string) bool {
	lower := strings.ToLower(strings.TrimSpace(path))
	return strings.HasSuffix(lower, ".bat") || strings.HasSuffix(lower, ".cmd")
}

func batchFileError(path string) error {
	return fmt.Errorf("binary %q is a batch file, which command profiles refuse to execute", path)
}

// ResolveBinary resolves the profile's binary to the absolute path that would
// be executed, applying every safety rule: no implicit current-directory
// resolution (exec.ErrDot), absolute result only, no batch files, and not
// inside forbiddenRoot.
func ResolveBinary(spec ProfileSpec, forbiddenRoot string) (string, error) {
	binary := strings.TrimSpace(spec.Binary)
	if binary == "" {
		return "", &BinaryNotFoundError{Binary: spec.Name, Err: errors.New("profile declares no binary")}
	}
	// Refuse a batch file for what the profile declares, before any lookup.
	// Windows carries .bat and .cmd on PATHEXT, so lookPath finds one and the
	// post-resolution check below fires; on every other OS such a file has no
	// exec bit, lookPath fails first, and the caller would hear that the binary
	// is missing rather than that profiles refuse batch files outright.
	if isBatchFile(binary) {
		return "", batchFileError(binary)
	}
	resolved, err := lookPath(binary)
	if err != nil {
		// Go resolves a bare name found in the process working directory to a
		// relative ./name and flags it with ErrDot; executing it would run
		// whatever happens to sit in the CWD. Refuse explicitly.
		if errors.Is(err, exec.ErrDot) {
			return "", fmt.Errorf("binary %q resolves only via the current directory, which is not allowed", binary)
		}
		return "", &BinaryNotFoundError{Binary: binary, Err: err}
	}
	if !filepath.IsAbs(resolved) {
		abs, absErr := filepath.Abs(resolved)
		if absErr != nil {
			return "", fmt.Errorf("resolve %q to an absolute path: %w", resolved, absErr)
		}
		resolved = abs
	}
	// A bare name can still reach a batch file through PATHEXT, so the resolved
	// path is checked too.
	if isBatchFile(resolved) {
		return "", batchFileError(resolved)
	}
	if forbiddenRoot != "" {
		if inside, checkErr := pathInsideRoot(forbiddenRoot, resolved); checkErr == nil && inside {
			return "", fmt.Errorf("binary %q resolves inside the run workspace %q, which is not allowed", resolved, forbiddenRoot)
		}
	}
	return resolved, nil
}

// pathInsideRoot reports whether path lives under root, following symlinks on
// both sides best-effort so a link cannot dodge the check.
func pathInsideRoot(root, path string) (bool, error) {
	canonicalRoot := canonicalPath(root)
	canonicalTarget := canonicalPath(path)
	rel, err := filepath.Rel(canonicalRoot, canonicalTarget)
	if err != nil {
		// Different volumes on Windows: definitely outside.
		return false, nil
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))), nil
}

func canonicalPath(path string) string {
	cleaned := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return resolved
	}
	return cleaned
}

// killGrace bounds the group termination escalation, and drainAfterKill bounds
// how long Wait is given to reap the killed tree. They match the shell tool's
// stop grace, so a profile command is not held to a different standard than a
// run_command of the same size.
const (
	killGrace          = 3 * time.Second
	drainAfterKill     = 2 * time.Second
	waitPipeDrainDelay = 5 * time.Second
)

// Run builds the argv from the profile and params, resolves the binary, and
// executes it. The mirror of internal/svnws run: bounded by a timeout, hidden
// console window on Windows, ANSI-decoded output, stderr folded into the error.
// The child leads its own process group, so a timeout or a cancelled context
// tears down everything it spawned, not only the direct child.
func Run(ctx context.Context, spec ProfileSpec, params map[string]string, opts ExecOptions) (string, error) {
	argv, err := BuildArgv(spec, params)
	if err != nil {
		return "", err
	}
	resolved, err := ResolveBinary(spec, opts.ForbiddenRoot)
	if err != nil {
		return "", err
	}
	timeout := time.Duration(spec.ResolvedTimeout()) * time.Second
	if opts.TimeoutSeconds > 0 {
		timeout = time.Duration(opts.TimeoutSeconds) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Keep the process leader alive until the explicit process-tree reaper has
	// had a chance to find and terminate its children on Windows.
	cmd := exec.Command(resolved, argv...)
	cmd.Dir = opts.CWD
	cmd.WaitDelay = waitPipeDrainDelay
	platform.AdaptCommand(cmd)
	platform.HideConsoleWindow(cmd)
	platform.DetachProcessGroup(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := startAndReap(cmd, ctx)
	// Tools write in the system ANSI code page on legacy Windows installs;
	// decode so the caller never reads mojibake.
	stdoutText := platform.DecodeANSIOutput(stdout.Bytes())
	stderrText := platform.DecodeANSIOutput(stderr.Bytes())
	out := strings.TrimRight(stdoutText, "\r\n")
	if runErr != nil {
		detail := strings.TrimSpace(stderrText)
		if detail == "" {
			detail = strings.TrimSpace(stdoutText)
		}
		if ctx.Err() != nil {
			return out, fmt.Errorf("%s timed out after %s: %s", spec.ToolName(), timeout, detail)
		}
		return out, fmt.Errorf("%s: %w: %s", spec.ToolName(), runErr, detail)
	}
	return out, nil
}

// startAndReap runs cmd and, when the context ends before the command does,
// tears down the whole process group before reaping: a bare CommandContext
// kill reaches only the direct child, and a fixed-argv profile command can
// still spawn workers of its own that would otherwise outlive the run.
func startAndReap(cmd *exec.Cmd, ctx context.Context) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case err := <-waited:
		return err
	case <-ctx.Done():
		_ = platform.TerminateProcessGroup(cmd, killGrace)
		timer := time.NewTimer(drainAfterKill)
		defer timer.Stop()
		select {
		case err := <-waited:
			return err
		case <-timer.C:
			return ctx.Err()
		}
	}
}

// writeFile is a small helper shared by tests.
func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
