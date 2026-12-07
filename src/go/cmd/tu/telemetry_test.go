package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sahil87/shll/src/telemetry"
	"github.com/sahil87/shll/src/telemetry/telemetrytest"

	"github.com/sahil87/tu/internal/command"
	"github.com/sahil87/tu/internal/watch"
)

// pingCollector is a local stand-in for the telemetry collector: it answers
// every request 204 and remembers how many arrived and the last User-Agent
// (the uploader sets it to "<tool>/<version>", so the wiring's tool name and
// version are checked without reading a payload).
type pingCollector struct {
	*httptest.Server
	mu        sync.Mutex
	requests  int
	userAgent string
}

func newPingCollector(t *testing.T) *pingCollector {
	t.Helper()
	c := &pingCollector{}
	c.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.requests++
		c.userAgent = r.Header.Get("User-Agent")
		c.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(c.Close)
	return c
}

func (c *pingCollector) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.requests
}

func (c *pingCollector) lastUserAgent() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.userAgent
}

// telemetryRig stamps the binary version for one test and isolates the
// telemetry library: a local collector as the endpoint, a temporary HOME, CI
// and DO_NOT_TRACK cleared (CI sets CI=true, which would otherwise switch
// telemetry off), and the one-time notice recorded as shown two days before
// at. A shipped tu records the use and leaves the upload to a background
// `shll telemetry flush`; under Isolate that upload runs inside the test
// process, so a recorded use arrives at the collector as one ping.
func telemetryRig(t *testing.T, stamp string, at time.Time) *pingCollector {
	t.Helper()
	orig := version
	version = stamp
	t.Cleanup(func() { version = orig })

	c := newPingCollector(t)
	telemetrytest.SetNow(t, func() time.Time { return at })
	telemetrytest.Isolate(t, c.URL)
	return c
}

// snapshotArgs is a counted invocation — a person or an agent asking for
// today's usage numbers — and emptySnapshot its stdout against the placeholder
// corpus (the dates never match today).
var snapshotArgs = []string{"--no-color"}

const emptySnapshot = "\n📊 Combined Usage (daily)\n\n  No usage\n\n"

// A release build reports a day of use once: the second run on the same UTC
// day sends nothing, and the next day sends again.
func TestRunCountedPingsOncePerDay(t *testing.T) {
	day1 := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	c := telemetryRig(t, "v1.2.3", day1)

	runSnapshot := func() {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := runCounted(snapshotArgs, &stdout, &stderr); code != 0 {
			t.Fatalf("runCounted(%q) exit = %d, stderr = %q", snapshotArgs, code, stderr.String())
		}
		if stdout.String() != emptySnapshot || stderr.Len() != 0 {
			t.Errorf("runCounted(%q) stdout = %q, stderr = %q; want the plain snapshot", snapshotArgs, stdout.String(), stderr.String())
		}
	}

	runSnapshot()
	if got := c.count(); got != 1 {
		t.Fatalf("pings after the first run of the day = %d, want 1", got)
	}
	if got, want := c.lastUserAgent(), "tu/1.2.3"; got != want {
		t.Errorf("ping User-Agent = %q, want %q (tool name and release version)", got, want)
	}

	runSnapshot()
	if got := c.count(); got != 1 {
		t.Errorf("pings after a second run on the same day = %d, want 1", got)
	}

	telemetrytest.SetNow(t, func() time.Time { return day1.Add(24 * time.Hour) })
	runSnapshot()
	if got := c.count(); got != 2 {
		t.Errorf("pings after a run on the next day = %d, want 2", got)
	}
}

// Which invocations count as use. Every row also pins output stability
// through the wiring: runCounted's streams and exit code are run's.
func TestRunCountedWhatCounts(t *testing.T) {
	const release = "v1.2.3"
	for _, tc := range []struct {
		name       string
		stamp      string
		args       []string
		doNotTrack string
		want       int
		wantExit   int
	}{
		{name: "release build, usage snapshot", stamp: release, args: snapshotArgs, want: 1},
		{name: "release build, status", stamp: release, args: []string{"status"}, want: 1},
		{name: "status after a global flag", stamp: release, args: []string{"--no-color", "status"}, want: 1},
		{name: "DO_NOT_TRACK=0 leaves it on", stamp: release, args: snapshotArgs, doNotTrack: "0", want: 1},
		{name: "unknown argument counts", stamp: release, args: []string{"bogus"}, want: 1, wantExit: command.ExitUsage},

		{name: "DO_NOT_TRACK=1", stamp: release, args: snapshotArgs, doNotTrack: "1"},
		{name: "development build", stamp: "dev", args: snapshotArgs},
		{name: "git-describe build between tags", stamp: "v0.12.4-10-ge4ebb01", args: snapshotArgs},

		// The library's housekeeping verbs also match after global flags.
		{name: "shell-init", stamp: release, args: []string{"shell-init", "zsh"}},
		{name: "shell-init after a global flag", stamp: release, args: []string{"--no-color", "shell-init", "zsh"}},
		{name: "help", stamp: release, args: []string{"help"}},
		{name: "help after a global flag", stamp: release, args: []string{"--no-color", "help"}},
		{name: "-h", stamp: release, args: []string{"-h"}},
		{name: "help-dump", stamp: release, args: []string{"help-dump"}},
		{name: "help-dump after a global flag", stamp: release, args: []string{"--json", "help-dump"}},
		{name: "skill bundle", stamp: release, args: []string{"skill"}},
		{name: "skill bundle after a global flag", stamp: release, args: []string{"--no-color", "skill"}},
		{name: "update off Homebrew", stamp: release, args: []string{"update"}},
		{name: "update after --skip-brew-update", stamp: release, args: []string{"--skip-brew-update", "update"}},
		{name: "update before --skip-brew-update", stamp: release, args: []string{"update", "--skip-brew-update"}},
		{name: "--version", stamp: release, args: []string{"--version"}},
		{name: "--version after a source", stamp: release, args: []string{"cc", "--version"}},
		{name: "--version after a global flag", stamp: release, args: []string{"--no-color", "--version"}},

		// tu's own version shorthands — the same version path.
		{name: "-v", stamp: release, args: []string{"-v"}},
		{name: "-V", stamp: release, args: []string{"-V"}},
		{name: "-v after a source", stamp: release, args: []string{"cc", "-v"}},
		{name: "-v after a global flag", stamp: release, args: []string{"--no-color", "-v"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := telemetryRig(t, tc.stamp, time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC))
			if tc.doNotTrack != "" {
				t.Setenv("DO_NOT_TRACK", tc.doNotTrack)
			}

			// run never reaches the library, so its result is the reference.
			var wantOut, wantErr bytes.Buffer
			wantCode := run(tc.args, &wantOut, &wantErr)

			var stdout, stderr bytes.Buffer
			code := runCounted(tc.args, &stdout, &stderr)
			if code != tc.wantExit {
				t.Errorf("runCounted(%q) exit = %d, want %d", tc.args, code, tc.wantExit)
			}
			if code != wantCode || stdout.String() != wantOut.String() || stderr.String() != wantErr.String() {
				t.Errorf("runCounted(%q) = exit %d, stdout %q, stderr %q; run gives exit %d, stdout %q, stderr %q",
					tc.args, code, stdout.String(), stderr.String(), wantCode, wantOut.String(), wantErr.String())
			}

			if got := c.count(); got != tc.want {
				t.Errorf("runCounted(%q) pings = %d, want %d", tc.args, got, tc.want)
			}
			if tc.want == 0 {
				// An invocation that does not count records no use (the state
				// file is what the background uploader reads) and leaves no
				// install ID behind.
				stateDir, err := telemetry.StateDir()
				if err != nil {
					t.Fatal(err)
				}
				configPath, err := telemetry.ConfigPath()
				if err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{filepath.Join(stateDir, telemetryTool+".json"), configPath} {
					if _, err := os.Stat(path); !os.IsNotExist(err) {
						t.Errorf("runCounted(%q) left %s behind (stat err = %v), want no telemetry file", tc.args, path, err)
					}
				}
			}
		})
	}
}

// A watch session is use of the tool: the use is recorded before the loop
// takes the terminal and Wait runs when the loop hands it back.
func TestRunCountedWatchSession(t *testing.T) {
	c := telemetryRig(t, "v1.2.3", time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC))

	var termBuf bytes.Buffer
	constructed := false
	withWatchSeams(t, &termBuf, &constructed, func(ctx context.Context, o watch.Options) []string {
		if _, _, err := o.Poll(ctx, watch.Frame{MaxRows: 15, Width: 100}); err != nil {
			t.Errorf("poll: %v", err)
		}
		return []string{"L1"}
	})

	var stdout, stderr bytes.Buffer
	if code := runCounted([]string{"-w"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "L1\n" || stderr.Len() != 0 {
		t.Errorf("stdout = %q, stderr = %q; want the loop's last lines only", stdout.String(), stderr.String())
	}
	if got := c.count(); got != 1 {
		t.Errorf("pings for a watch session = %d, want 1", got)
	}
}

// goEnv is the environment the test binary started with. TestMain
// (e2e_test.go) then points HOME at a temporary directory and puts a fake git
// first on PATH; the go command needs the real ones to find its module cache.
var goEnv = os.Environ()

// The shipped binary links no network code: telemetry records the use in a
// local file and leaves the upload to `shll telemetry flush`, and nothing
// else in tu makes a request. A dependency that brings net/http or crypto/tls
// back (about 5 MB per binary) fails here, on each release target.
func TestTuLinksNoNetworkCode(t *testing.T) {
	for _, target := range []struct{ goos, goarch string }{
		{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "arm64"}, {"darwin", "amd64"},
	} {
		t.Run(target.goos+"/"+target.goarch, func(t *testing.T) {
			cmd := exec.Command("go", "list", "-buildvcs=false", "-deps", "./cmd/tu")
			cmd.Dir = filepath.Join("..", "..") // src/go, the module root
			cmd.Env = append(append([]string{}, goEnv...), "CGO_ENABLED=0", "GOOS="+target.goos, "GOARCH="+target.goarch)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("go list -deps ./cmd/tu: %v\n%s", err, stderr.String())
			}
			deps := strings.Fields(string(out))
			if len(deps) == 0 {
				t.Fatal("go list -deps ./cmd/tu printed no packages")
			}
			for _, dep := range deps {
				if dep == "net/http" || dep == "crypto/tls" {
					t.Errorf("cmd/tu links %s; the shipped binary must not link network code", dep)
				}
			}
		})
	}
}
