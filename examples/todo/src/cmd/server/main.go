package main

import (
	"example.com/todo/app/internal/biz"
	"example.com/todo/app/web"
	"example.com/todo/cmd/server"
)

func main() {
	bootstrap.Run(biz.Build, web.Files())
}
