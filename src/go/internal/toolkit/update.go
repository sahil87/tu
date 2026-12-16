package toolkit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Shll is the driver seam for delegating `tu update` up to `shll update tu`
// (mirroring Brew: an injected driver, streams passed through, nothing printed
// by this package). ShllExec is the real driver; tests use a fake.
type Shll interface {
	// LookPath resolves `shll` on PATH.
	LookPath() (string, error)
	// Update runs `<shllPath> update tu` with the given streams attached.
	Update(ctx context.Context, shllPath string, stdin io.Reader, stdout, stderr io.Writer) error
}

// ShllExec drives the real shll found on PATH.
type ShllExec struct{}

// LookPath resolves `shll` on PATH.
func (ShllExec) LookPath() (string, error) {
	return exec.LookPath("shll")
}

// Update runs `<shllPath> update tu`, streaming stdio cleanly.
func (ShllExec) Update(ctx context.Context, shllPath string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := shllUpdateCmd(ctx, shllPath)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

func shllUpdateCmd(ctx context.Context, shllPath string) *exec.Cmd {
	return exec.CommandContext(ctx, shllPath, "update", "tu")
}

// IsShllInstall reports whether the symlink-resolved executable path lives
// under a shll-managed tree (`shll/libexec/` or `shll/bin/`).
func IsShllInstall(resolvedExe string) bool {
	slash := filepath.ToSlash(resolvedExe)
	return strings.Contains(slash, "/shll/libexec/") || strings.Contains(slash, "/shll/bin/")
}

// ShllSiblingBinary derives `<prefix>/shll/bin/shll` from a shll-managed
// executable path so `tu update` invoked by absolute path without shll/bin on
// PATH can still locate its sibling shll binary. Returns "" for non-shll paths.
func ShllSiblingBinary(resolvedExe string) string {
	slash := filepath.ToSlash(resolvedExe)
	for _, marker := range []string{"/shll/libexec/", "/shll/bin/"} {
		if idx := strings.Index(slash, marker); idx >= 0 {
			return filepath.FromSlash(slash[:idx] + "/shll/bin/shll")
		}
	}
	return ""
}

// ShllExitCode maps the error from Shll.Update to a process exit code and
// optional UpdateError. A nil error exits 0; an *exec.ExitError propagates
// shll's exit code (shll already printed its diagnostic to stderr); any other
// failure returns exit 1 with an UpdateError for cmd/tu to print to stderr.
func ShllExitCode(err error) (int, *UpdateError) {
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		if code <= 0 {
			return 1, nil
		}
		return code, nil
	}
	return 1, &UpdateError{Message: "Error: failed to run shll update tu: " + err.Error()}
}

// ShllNotFoundMessage returns the stderr error line when a shll-managed binary
// cannot locate shll on PATH or beside its installation.
func ShllNotFoundMessage() string {
	return msgShllNotFound
}

// Brew is the driver seam for the Homebrew subprocesses `tu update` runs (the
// internal/sync Exec precedent: an injected driver, streams passed through,
// nothing printed by this package). BrewExec is the real driver; tests use a
// fake. The argv is verbatim from the TS runUpdate.
type Brew interface {
	// Update runs `brew update --quiet`, streams captured (the TS stdio "pipe").
	Update(ctx context.Context) error
	// Info runs `brew info --json=v2 tu` and returns its stdout.
	Info(ctx context.Context) ([]byte, error)
	// Upgrade runs `brew upgrade tu` with the given streams attached (the TS
	// stdio "inherit" — the call is interactive).
	Upgrade(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) error
}

// BrewExec drives the real brew found on PATH.
type BrewExec struct{}

// Bounds for the brew metadata calls (the TS timeout: 600_000 / 60_000),
// sized for a network transfer per the toolkit update standard. `brew
// upgrade` is deliberately unbounded: a kill landing mid-transaction corrupts
// the keg, and the interactive call's escape hatch is Ctrl-C.
const (
	brewUpdateTimeout = 600 * time.Second
	brewInfoTimeout   = 60 * time.Second
	// brewGraceDelay is how long a bounded brew subprocess gets to unwind
	// after the graceful SIGTERM before the runtime's forced kill.
	brewGraceDelay = 10 * time.Second
)

// Update runs `brew update --quiet`, bounded at 600 s and SIGTERM-graceful.
func (BrewExec) Update(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, brewUpdateTimeout)
	defer cancel()
	return boundedBrewCmd(ctx, "update", "--quiet").Run()
}

// Info runs `brew info --json=v2 tu`, bounded at 60 s and SIGTERM-graceful,
// and returns its stdout.
func (BrewExec) Info(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, brewInfoTimeout)
	defer cancel()
	return boundedBrewCmd(ctx, "info", "--json=v2", "tu").Output()
}

// Upgrade runs `brew upgrade tu` with NO deadline and NO Cancel override:
// context.Background() semantics, the streams passed through, and
// HOMEBREW_NO_ASK=1 appended to the child environment (Homebrew 6 ask-mode
// suppression — the env var, not --no-ask, so Homebrew < 6 is unaffected).
func (BrewExec) Upgrade(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := upgradeBrewCmd()
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

// boundedBrewCmd builds a context-bounded brew command that terminates
// GRACEFULLY on expiry: ctx cancellation sends SIGTERM (trappable — brew can
// finish or roll back its transaction) instead of exec.CommandContext's
// default SIGKILL, and WaitDelay grants a grace period before the runtime's
// forced kill (the wt newBoundedBrewCmd helper, copied). Every bounded brew
// call goes through here so no code path can SIGKILL a package-manager
// subprocess mid-transaction.
func boundedBrewCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "brew", args...)
	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = brewGraceDelay
	return cmd
}

// upgradeBrewCmd builds the unbounded interactive upgrade command: no
// deadline, no Cancel (exec.Command, not CommandContext — the default Cancel
// kills on ctx completion, and the upgrade must never be killed on a timer),
// HOMEBREW_NO_ASK=1 in the environment.
func upgradeBrewCmd() *exec.Cmd {
	cmd := exec.Command("brew", "upgrade", "tu")
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_ASK=1")
	return cmd
}

// IsBrewInstall reports whether the symlink-resolved executable path lives
// under the formula's Cellar — the TS `__cli_dirname.includes("/Cellar/tu/")`
// gate, narrower than the siblings' "/Cellar/".
func IsBrewInstall(resolvedExe string) bool {
	return strings.Contains(resolvedExe, "/Cellar/tu/")
}

// NotManagedInstallLines is the two stdout lines of the off-managed path
// (exit 0 — dev builds, the `go test` binary, and dogfood installs take it).
func NotManagedInstallLines(version string) []string {
	return []string{
		"tu " + DisplayVersion(version) + " was not installed via shll or Homebrew.",
		"Update manually, or reinstall with: curl -fsSL https://hexokit.com/install | sh",
	}
}

// The wrapper lines around the brew calls and the three brew-failure stderr
// lines, byte-exact to the TS runUpdate. Version strings use DisplayVersion.
func CurrentVersionLine(version string) string {
	return "Current version: " + DisplayVersion(version)
}

func AlreadyUpToDateLine(version string) string {
	return "Already up to date (" + DisplayVersion(version) + ")."
}

func UpdatingLine(version, latest string) string {
	return "Updating " + DisplayVersion(version) + " → " + DisplayVersion(latest) + "..."
}

func UpdatedLine(latest string) string {
	return "Updated to " + DisplayVersion(latest) + "."
}

// UpdateError carries the exact stderr line of a brew failure; cmd/tu prints
// Message and exits 1.
type UpdateError struct{ Message string }

func (e *UpdateError) Error() string { return e.Message }

// Update failure messages.
const (
	msgUpdateFailed  = "Error: could not check for updates (brew update failed). Check your network connection."
	msgLatestUnknown = "Error: could not determine latest version."
	msgUpgradeFailed = "Error: brew upgrade failed."
	msgShllNotFound  = "Error: shll not found on PATH. Add shll to PATH or reinstall with: curl -fsSL https://hexokit.com/install | sh"
)

// CheckLatest runs the update-unless-skip then info+parse steps and returns
// the latest stable version brew reports (the bare form, e.g. "0.11.6").
// skipBrewUpdate gates ONLY the `brew update` tap-metadata refresh. Any
// update error maps to msgUpdateFailed; any exec/parse error or a
// missing/empty/non-string stable maps to msgLatestUnknown.
func CheckLatest(ctx context.Context, brew Brew, skipBrewUpdate bool) (string, *UpdateError) {
	if !skipBrewUpdate {
		if err := brew.Update(ctx); err != nil {
			return "", &UpdateError{Message: msgUpdateFailed}
		}
	}
	raw, err := brew.Info(ctx)
	if err != nil {
		return "", &UpdateError{Message: msgLatestUnknown}
	}
	// A non-string `stable` fails this typed unmarshal, matching the TS
	// `typeof stable !== "string"` guard.
	var info struct {
		Formulae []struct {
			Versions struct {
				Stable string `json:"stable"`
			} `json:"versions"`
		} `json:"formulae"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return "", &UpdateError{Message: msgLatestUnknown}
	}
	if len(info.Formulae) == 0 || strings.TrimSpace(info.Formulae[0].Versions.Stable) == "" {
		return "", &UpdateError{Message: msgLatestUnknown}
	}
	return info.Formulae[0].Versions.Stable, nil
}

// UpToDate reports whether brew's latest equals the binary's version (brew
// reports the bare form, so the binary's leading "v" is stripped first).
func UpToDate(version, latest string) bool {
	return BareVersion(version) == latest
}

// Upgrade runs the interactive `brew upgrade` through the driver with the
// streams passed through; any failure maps to msgUpgradeFailed. No code path
// reads stdin for a confirmation — HOMEBREW_NO_ASK=1 (set by BrewExec)
// suppresses Homebrew 6's ask prompt.
func Upgrade(ctx context.Context, brew Brew, stdin io.Reader, stdout, stderr io.Writer) *UpdateError {
	if err := brew.Upgrade(ctx, stdin, stdout, stderr); err != nil {
		return &UpdateError{Message: msgUpgradeFailed}
	}
	return nil
}
