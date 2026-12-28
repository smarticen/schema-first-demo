package main

import (
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/web"
	"example.com/wiki/cmd/server"
)

func main() {
	bootstrap.Run(biz.Build, web.Files())
}
