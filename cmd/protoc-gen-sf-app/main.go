package main

import (
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sfapp"
)

func main() {
	plugin.Main(sfapp.Run)
}
