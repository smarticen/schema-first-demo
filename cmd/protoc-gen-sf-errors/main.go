// Command protoc-gen-sf-errors runs the errors generator as a protoc plugin.
package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sferrors"
)

func main() {
	plugin.Main(sferrors.Run)
}
