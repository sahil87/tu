package main

import (
	"io"

	"github.com/sahil87/shll/src/telemetry"

	"github.com/sahil87/tu/internal/command"
)

// telemetryTool is this binary's name in the toolkit's shared telemetry
// contract (the collector's tool allowlist).
const telemetryTool = "tu"

// runCounted runs the command and records the day's use for the toolkit's
// shared telemetry. Parsed version and housekeeping requests record nothing.
// For all other invocations, including usage errors, the library applies its
// rules to the original arguments. Start makes no network request: it writes
// the use to a local state file and starts `shll telemetry flush` as a
// detached background process, which sends the ping. Wait has nothing to
// wait for outside tests.
func runCounted(args []string, stdout, stderr io.Writer) int {
	var ping *telemetry.Run // Wait is a no-op on a nil Run
	if !skipUsagePing(args) {
		ping = telemetry.Start(telemetryTool, version, args)
	}
	code := run(args, stdout, stderr)
	ping.Wait()
	return code
}

// skipUsagePing checks the parsed command because tu's grammar strips global
// flags before finding the verb, which the library's check of the original
// arguments cannot see (`tu --no-color skill`, `tu --no-color help`). Parsed
// version requests (`-V`, `-v` after a source) record nothing and start no
// process, which keeps the version path purely local, as the toolkit version
// standard requires.
func skipUsagePing(args []string) bool {
	req, usageErr := command.Parse(args)
	if usageErr != nil {
		return false
	}
	return req.Version || (req.Command != "" && telemetry.Housekeeping([]string{req.Command}))
}
