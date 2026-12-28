// Command protoc-gen-sf-topology runs the topology generator as a protoc plugin.
package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sftopology"
)

func main() {
	plugin.Main(sftopology.Run)
}
