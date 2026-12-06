package main

import (
	"io"

	"github.com/sahil87/shll/src/telemetry"

	"github.com/sahil87/tu/internal/command"
)

// telemetryTool is this binary's name in the toolkit's shared telemetry
// contract (the collector's tool allowlist).
const telemetryTool = "tu"

// runCounted runs the command alongside the toolkit's daily usage ping.
// Parsed version and housekeeping requests skip the ping. For all other
// invocations, including usage errors, the sender applies its rules to the
// original arguments. Wait gives the request at most 300 ms at exit.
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
// flags before finding the verb. Parsed version requests skip the ping to
// satisfy the toolkit version standard's rule against network I/O.
func skipUsagePing(args []string) bool {
	req, usageErr := command.Parse(args)
	if usageErr != nil {
		return false
	}
	return req.Version || (req.Command != "" && telemetry.Housekeeping([]string{req.Command}))
}
