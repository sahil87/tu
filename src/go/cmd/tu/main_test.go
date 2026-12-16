package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sahil87/tu/internal/command"
	"github.com/sahil87/tu/internal/harness"
	"github.com/sahil87/tu/internal/toolkit"
)

// Same shape the retired TypeScript implementation's version pinning test
// enforced and the toolkit `version` standard recommends: `<tool> version vX.Y.Z`.
var versionLineRE = regexp.MustCompile(`^tu version v\d+(\.\d+)*$`)

func TestRunVersionFlags(t *testing.T) {
	orig := version
	version = "v1.2.3"
	t.Cleanup(func() { version = orig })

	for _, args := range [][]string{{"--version"}, {"-V"}, {"-v"}, {"cc", "--version"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Errorf("run(%q) exit = %d, want 0", args, code)
		}
		if got := stdout.String(); got != "tu version v1.2.3\n" {
			t.Errorf("run(%q) stdout = %q, want %q", args, got, "tu version v1.2.3\n")
		}
		if stderr.Len() != 0 {
			t.Errorf("run(%q) stderr = %q, want empty", args, stderr.String())
		}
		first := firstNonEmptyLine(stdout.String())
		if !versionLineRE.MatchString(first) {
			t.Errorf("run(%q) first stdout line %q does not match %s", args, first, versionLineRE)
		}
	}
}

func TestRunDevFallback(t *testing.T) {
	orig := version
	version = "dev"
	t.Cleanup(func() { version = orig })

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got := stdout.String(); got != "tu version dev\n" {
		t.Errorf("stdout = %q, want %q", got, "tu version dev\n")
	}
}

// TestRunNotImplemented covers the recognized-but-unported surface. {} and
// {"cc"} left this list in V2; {"m","dh","--json"} and {"--csv"} left it in
// B2 (history + the csv/md encoders) — they now fetch and render (covered
// end-to-end in e2e_test.go). {"--help"} left it in B8 (the toolkit layer);
// the multi-mode data cases left it in B3; {"h","--by-machine"} left it in
// B4; {"lb"} left it in B5; {"sync"} left it in B6; the watch surface left it
// in B7 (-w on every display is real — covered in e2e_test.go behind the
// watch seams). What remains is --skip-brew-update on a data command (the B8
// toolkit flag family), pinned here under a staged MULTI home.
func TestRunNotImplemented(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	if err := harness.StageHome(home, harness.ConfMulti, e2eSeedDir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	for _, args := range [][]string{{"--skip-brew-update"}, {"cc", "--skip-brew-update"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 1 {
			t.Errorf("run(%q) exit = %d, want 1", args, code)
		}
		if stdout.Len() != 0 {
			t.Errorf("run(%q) stdout = %q, want empty", args, stdout.String())
		}
		if got := stderr.String(); got != notImplementedMsg+"\n" {
			t.Errorf("run(%q) stderr = %q, want %q", args, got, notImplementedMsg+"\n")
		}
	}
}

// TestRunVersionAfterValidation pins the TS order: flag validation runs
// before the version check, so a conflicting argv is a usage error, not a
// version line.
func TestRunVersionAfterValidation(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--json", "--csv", "--version"}, &stdout, &stderr)
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if got := stderr.String(); got != "Error: --json and --csv are incompatible\n" {
		t.Errorf("stderr = %q", got)
	}
}

// TestRunDryRunMisuse pins the --dry-run misuse guard (B1's row of the
// exit-code table): byte-exact message, no usage block, exit 2 — and it fires
// before $HOME is consulted.
func TestRunDryRunMisuse(t *testing.T) {
	t.Setenv("HOME", "")
	for _, args := range [][]string{{"--dry-run"}, {"cc", "--dry-run"}, {"status", "--dry-run"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 2 {
			t.Errorf("run(%q) exit = %d, want 2", args, code)
		}
		if stdout.Len() != 0 {
			t.Errorf("run(%q) stdout = %q, want empty", args, stdout.String())
		}
		want := "Error: --dry-run is supported only with 'tu sync' — run 'tu sync --dry-run' to preview a sync.\n"
		if got := stderr.String(); got != want {
			t.Errorf("run(%q) stderr = %q, want %q", args, got, want)
		}
	}
}

// TestRunInitMetricsArity pins the arity usage error: the message, then
// ShortUsage, exit 2 — before $HOME is consulted (the TS checks arity at
// dispatch).
func TestRunInitMetricsArity(t *testing.T) {
	t.Setenv("HOME", "")
	var stdout, stderr bytes.Buffer
	code := run([]string{"init-metrics", "a", "b"}, &stdout, &stderr)
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	want := "Error: init-metrics takes at most one argument (repo-url)\n" + command.ShortUsage + "\n"
	if got := stderr.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

// TestRunNoHome pins the config-home failure: exit 1 with the byte-exact
// message, but only after a successful parse — a usage error with HOME unset
// still exits 2. The setup commands hit the same error (arity precedes it).
func TestRunNoHome(t *testing.T) {
	t.Setenv("HOME", "")

	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 1 {
		t.Errorf("run(nil) exit = %d, want 1", code)
	}
	if got := stderr.String(); got != "tu: $HOME is not set; cannot locate config\n" {
		t.Errorf("run(nil) stderr = %q", got)
	}
	if stdout.Len() != 0 {
		t.Errorf("run(nil) stdout = %q, want empty", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"bogus"}, &stdout, &stderr); code != 2 {
		t.Errorf("run(bogus) exit = %d, want 2 (parse precedes the HOME check)", code)
	}
	if got := stderr.String(); got != "Unknown argument: bogus\n"+command.ShortUsage+"\n" {
		t.Errorf("run(bogus) stderr = %q", got)
	}
}

// TestRunHelp covers the four help argv shapes (the help check precedes the
// --dry-run guard, so "help --dry-run" parses as help). None of them touches
// $HOME — R9 runs them with HOME unset.
func TestRunHelp(t *testing.T) {
	t.Setenv("HOME", "")
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {"help", "--dry-run"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Errorf("run(%q) exit = %d, want 0", args, code)
		}
		if got, want := stdout.String(), command.FullHelp+"\n"; got != want {
			t.Errorf("run(%q) stdout = %q, want FullHelp+newline", args, got[:min(60, len(got))])
		}
		if stderr.Len() != 0 {
			t.Errorf("run(%q) stderr = %q, want empty", args, stderr.String())
		}
	}
}

// TestRunHelpDump pins the help-dump envelope: valid JSON, the bare version
// (the stamp carries a leading v), the help text's `<date>` raw (never
// HTML-escaped), stderr empty, exit 0 — with HOME unset.
func TestRunHelpDump(t *testing.T) {
	t.Setenv("HOME", "")
	orig := version
	version = "v1.2.3"
	t.Cleanup(func() { version = orig })

	var stdout, stderr bytes.Buffer
	if code := run([]string{"help-dump"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	var doc struct {
		Tool          string `json:"tool"`
		Version       string `json:"version"`
		SchemaVersion int    `json:"schema_version"`
		Root          struct {
			Text string `json:"text"`
		} `json:"root"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("help-dump output is not valid JSON: %v", err)
	}
	if doc.Tool != "tu" || doc.SchemaVersion != 1 {
		t.Errorf("envelope tool/schema_version = %q/%d", doc.Tool, doc.SchemaVersion)
	}
	if doc.Version != "1.2.3" {
		t.Errorf("version = %q, want bare %q", doc.Version, "1.2.3")
	}
	if !strings.Contains(doc.Root.Text, "<date>") {
		t.Error("root.text lost the raw <date> (HTML escaping?)")
	}
	if doc.Root.Text != command.FullHelp+"\n" {
		t.Error("root.text is not FullHelp + newline verbatim")
	}
}

// TestRunSkill pins `tu skill` (any args — the TS ignores them) to the
// embedded bundle, stderr empty, exit 0, HOME unset.
func TestRunSkill(t *testing.T) {
	t.Setenv("HOME", "")
	for _, args := range [][]string{{"skill"}, {"skill", "topics"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Errorf("run(%q) exit = %d, want 0", args, code)
		}
		if !bytes.Equal(stdout.Bytes(), toolkit.Skill) {
			t.Errorf("run(%q) stdout != toolkit.Skill", args)
		}
		if stderr.Len() != 0 {
			t.Errorf("run(%q) stderr = %q, want empty", args, stderr.String())
		}
	}
}

// TestRunShellInit covers the five harness rows plus ignored extra args: the
// three scripts byte-equal the embedded completions with no added newline;
// missing/unknown shell write the exact stderr lines, leave stdout empty, and
// exit 2. HOME unset throughout.
func TestRunShellInit(t *testing.T) {
	t.Setenv("HOME", "")
	for _, shell := range []string{"bash", "zsh", "fish"} {
		for _, args := range [][]string{{"shell-init", shell}, {"shell-init", shell, "extra"}} {
			var stdout, stderr bytes.Buffer
			code := run(args, &stdout, &stderr)
			if code != 0 {
				t.Errorf("run(%q) exit = %d, want 0", args, code)
			}
			script, _ := toolkit.Completion(shell)
			if !bytes.Equal(stdout.Bytes(), script) {
				t.Errorf("run(%q) stdout != embedded %s script", args, shell)
			}
			if stderr.Len() != 0 {
				t.Errorf("run(%q) stderr = %q, want empty", args, stderr.String())
			}
		}
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"shell-init"}, &stdout, &stderr); code != 2 {
		t.Errorf("run(shell-init) exit = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("run(shell-init) stdout = %q, want empty", stdout.String())
	}
	if got, want := stderr.String(), toolkit.ShellInitUsage+"\n"; got != want {
		t.Errorf("run(shell-init) stderr = %q, want the usage block", got)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"shell-init", "tcsh"}, &stdout, &stderr); code != 2 {
		t.Errorf("run(shell-init tcsh) exit = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("run(shell-init tcsh) stdout = %q, want empty", stdout.String())
	}
	if got, want := stderr.String(), "Unknown shell: tcsh. Supported: bash, zsh, fish\n"; got != want {
		t.Errorf("run(shell-init tcsh) stderr = %q, want %q", got, want)
	}
}

// TestRunUpdateHelp pins the flag-discovery probe: --help/-h anywhere in the
// update args prints FullHelp and exits 0 without touching brew — with HOME
// unset.
func TestRunUpdateHelp(t *testing.T) {
	t.Setenv("HOME", "")
	for _, args := range [][]string{{"update", "--help"}, {"update", "-h"}, {"update", "--skip-brew-update", "-h"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 0 {
			t.Errorf("run(%q) exit = %d, want 0", args, code)
		}
		if got, want := stdout.String(), command.FullHelp+"\n"; got != want {
			t.Errorf("run(%q) stdout = %q, want FullHelp+newline", args, got[:min(60, len(got))])
		}
		if stderr.Len() != 0 {
			t.Errorf("run(%q) stderr = %q, want empty", args, stderr.String())
		}
	}
}

// TestRunUpdateOffManaged pins the deterministic gate path: the go test
// binary never resolves under shll/ or /Cellar/tu/, so `update` prints the
// two off-managed lines and exits 0 without touching shll or brew.
func TestRunUpdateOffManaged(t *testing.T) {
	orig := version
	version = "v1.2.3"
	t.Cleanup(func() { version = orig })

	var stdout, stderr bytes.Buffer
	code := run([]string{"update"}, &stdout, &stderr)
	if code != 0 {
		t.Errorf("exit = %d, want 0", code)
	}
	want := "tu v1.2.3 was not installed via shll or Homebrew.\n" +
		"Update manually, or reinstall with: curl -fsSL https://hexokit.com/install | sh\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

type stubShll struct {
	path      string
	lookErr   error
	updateErr error
	out       string
	errOut    string
	called    []string
}

func (s *stubShll) LookPath() (string, error) {
	return s.path, s.lookErr
}

func (s *stubShll) Update(_ context.Context, shllPath string, _ io.Reader, stdout, stderr io.Writer) error {
	s.called = append(s.called, shllPath)
	if s.out != "" {
		io.WriteString(stdout, s.out)
	}
	if s.errOut != "" {
		io.WriteString(stderr, s.errOut)
	}
	return s.updateErr
}

type stubBrew struct {
	calls      []string
	infoOut    []byte
	upgradeOut string
}

func (b *stubBrew) Update(_ context.Context) error {
	b.calls = append(b.calls, "update")
	return nil
}

func (b *stubBrew) Info(_ context.Context) ([]byte, error) {
	b.calls = append(b.calls, "info")
	return b.infoOut, nil
}

func (b *stubBrew) Upgrade(_ context.Context, _ io.Reader, stdout, _ io.Writer) error {
	b.calls = append(b.calls, "upgrade")
	if b.upgradeOut != "" {
		io.WriteString(stdout, b.upgradeOut)
	}
	return nil
}

func TestRunUpdateDispatch(t *testing.T) {
	orig := version
	version = "v0.12.10"
	t.Cleanup(func() { version = orig })

	const (
		shllExe = "/home/user/.local/share/shll/libexec/tu/0.12.10/tu"
		brewExe = "/opt/homebrew/Cellar/tu/0.12.10/bin/tu"
		devExe  = "/home/user/code/tu/bin/tu"
	)
	noFile := func(string) bool { return false }

	t.Run("help prints FullHelp without touching shll or brew", func(t *testing.T) {
		shll := &stubShll{path: "/usr/local/bin/shll"}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		req := command.Request{Command: "update", Args: []string{"--help"}}
		code := runUpdateWith(req, shllExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 0 || stdout.String() != command.FullHelp+"\n" || stderr.Len() != 0 {
			t.Fatalf("got code=%d stderr=%q", code, stderr.String())
		}
		if len(shll.called) != 0 || len(brew.calls) != 0 {
			t.Errorf("unexpected driver calls: shll=%v brew=%v", shll.called, brew.calls)
		}
	})

	t.Run("shll-managed binary with shll on PATH delegates cleanly", func(t *testing.T) {
		shll := &stubShll{path: "/home/user/.local/share/shll/bin/shll", out: "tu updated\n"}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		req := command.Request{Command: "update"}
		code := runUpdateWith(req, shllExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 0 || stdout.String() != "tu updated\n" || stderr.Len() != 0 {
			t.Fatalf("got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if !slices.Equal(shll.called, []string{"/home/user/.local/share/shll/bin/shll"}) || len(brew.calls) != 0 {
			t.Errorf("calls: shll=%v brew=%v", shll.called, brew.calls)
		}
	})

	t.Run("shll-managed binary accepts --skip-brew-update as no-op", func(t *testing.T) {
		shll := &stubShll{path: "/home/user/.local/share/shll/bin/shll"}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		req := command.Request{Command: "update", Flags: command.Flags{SkipBrewUpdate: true}}
		code := runUpdateWith(req, shllExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 0 || len(shll.called) != 1 || len(brew.calls) != 0 {
			t.Fatalf("got code=%d shll=%v brew=%v", code, shll.called, brew.calls)
		}
	})

	t.Run("shll non-zero exit code is preserved", func(t *testing.T) {
		exitErr := exec.Command("sh", "-c", "exit 3").Run()
		shll := &stubShll{path: "/usr/local/bin/shll", errOut: "network error\n", updateErr: exitErr}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		code := runUpdateWith(command.Request{Command: "update"}, shllExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 3 || stderr.String() != "network error\n" {
			t.Fatalf("got code=%d stderr=%q, want code=3 stderr=network error", code, stderr.String())
		}
	})

	t.Run("shll start failure writes stderr and exits 1", func(t *testing.T) {
		shll := &stubShll{path: "/usr/local/bin/shll", updateErr: errors.New("permission denied")}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		code := runUpdateWith(command.Request{Command: "update"}, shllExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "permission denied") {
			t.Fatalf("got code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("Homebrew install with shll on PATH delegates to shll for migration", func(t *testing.T) {
		shll := &stubShll{path: "/home/user/.local/share/shll/bin/shll", out: "migrated\n"}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		code := runUpdateWith(command.Request{Command: "update"}, brewExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 0 || stdout.String() != "migrated\n" || len(shll.called) != 1 || len(brew.calls) != 0 {
			t.Fatalf("got code=%d stdout=%q shll=%v brew=%v", code, stdout.String(), shll.called, brew.calls)
		}
	})

	t.Run("Homebrew install without shll falls back to brew", func(t *testing.T) {
		shll := &stubShll{lookErr: exec.ErrNotFound}
		brew := &stubBrew{
			infoOut:    []byte(`{"formulae":[{"versions":{"stable":"0.12.11"}}]}`),
			upgradeOut: "==> Upgrading tu\n",
		}
		var stdout, stderr bytes.Buffer
		req := command.Request{Command: "update", Flags: command.Flags{SkipBrewUpdate: true}}
		code := runUpdateWith(req, brewExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("got code=%d stderr=%q", code, stderr.String())
		}
		if !slices.Equal(brew.calls, []string{"info", "upgrade"}) || len(shll.called) != 0 {
			t.Errorf("calls: brew=%v shll=%v", brew.calls, shll.called)
		}
		if !strings.Contains(stdout.String(), "Updated to v0.12.11.") {
			t.Errorf("stdout = %q, want Updated to v0.12.11.", stdout.String())
		}
	})

	t.Run("shll-managed binary without shll on PATH uses sibling binary", func(t *testing.T) {
		shll := &stubShll{lookErr: exec.ErrNotFound, out: "via sibling\n"}
		brew := &stubBrew{}
		hasSibling := func(p string) bool { return p == "/home/user/.local/share/shll/bin/shll" }
		var stdout, stderr bytes.Buffer
		code := runUpdateWith(command.Request{Command: "update"}, shllExe, nil, shll, brew, hasSibling, nil, &stdout, &stderr)
		if code != 0 || stdout.String() != "via sibling\n" {
			t.Fatalf("got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if !slices.Equal(shll.called, []string{"/home/user/.local/share/shll/bin/shll"}) {
			t.Errorf("shll.called = %v", shll.called)
		}
	})

	t.Run("shll-managed binary with no shll anywhere errors on stderr", func(t *testing.T) {
		shll := &stubShll{lookErr: exec.ErrNotFound}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		code := runUpdateWith(command.Request{Command: "update"}, shllExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 1 || stdout.Len() != 0 || stderr.String() != toolkit.ShllNotFoundMessage()+"\n" {
			t.Fatalf("got code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("dev binary prints off-managed guidance and exits 0", func(t *testing.T) {
		shll := &stubShll{path: "/usr/local/bin/shll"}
		brew := &stubBrew{}
		var stdout, stderr bytes.Buffer
		code := runUpdateWith(command.Request{Command: "update"}, devExe, nil, shll, brew, noFile, nil, &stdout, &stderr)
		if code != 0 || stderr.Len() != 0 || len(shll.called) != 0 || len(brew.calls) != 0 {
			t.Fatalf("got code=%d stderr=%q shll=%v brew=%v", code, stderr.String(), shll.called, brew.calls)
		}
		if !strings.Contains(stdout.String(), "was not installed via shll or Homebrew.") {
			t.Errorf("stdout = %q", stdout.String())
		}
	})
}

func firstNonEmptyLine(s string) string {
	for _, line := range bytes.Split([]byte(s), []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 {
			return string(line)
		}
	}
	return ""
}

// terminalWidth falls back to 80 for a non-*os.File writer (the e2e suite's
// bytes.Buffer) — R19; COLUMNS is never read.
func TestTerminalWidthFallback(t *testing.T) {
	t.Setenv("COLUMNS", "199")
	var buf bytes.Buffer
	if got := terminalWidth(&buf); got != 80 {
		t.Errorf("terminalWidth(bytes.Buffer) = %d, want 80", got)
	}
}
