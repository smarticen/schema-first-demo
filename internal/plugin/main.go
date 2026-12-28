package plugin

import (
	"fmt"
	"os"
)

// Main keeps process diagnostics off the protoc response stream. Generator
// errors are already encoded in CodeGeneratorResponse by the plugin's Run.
func Main(run func() error) {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "pass plugin options via CodeGeneratorRequest.parameter")
		os.Exit(1)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
