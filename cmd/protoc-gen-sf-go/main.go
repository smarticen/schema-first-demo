// Command protoc-gen-sf-go runs the go generator as a protoc plugin.
package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sfgo"
)

func main() {
	plugin.Main(sfgo.Run)
}
