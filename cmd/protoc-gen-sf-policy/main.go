// Command protoc-gen-sf-policy runs the policy generator as a protoc plugin.
package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sfpolicy"
)

func main() {
	plugin.Main(sfpolicy.Run)
}
