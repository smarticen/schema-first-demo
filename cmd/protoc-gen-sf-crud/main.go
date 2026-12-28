// Command protoc-gen-sf-crud runs the crud generator as a protoc plugin.
package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sfcrud"
)

func main() {
	plugin.Main(sfcrud.Run)
}
