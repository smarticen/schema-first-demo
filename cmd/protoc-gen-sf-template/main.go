// Command protoc-gen-sf-template runs the template generator as a protoc plugin.
package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sftemplate"
)

func main() {
	plugin.Main(sftemplate.Run)
}
