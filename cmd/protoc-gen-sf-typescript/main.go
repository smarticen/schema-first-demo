// Command protoc-gen-sf-typescript runs the typescript generator as a protoc plugin.
package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sftypescript"
)

func main() {
	plugin.Main(sftypescript.Run)
}
