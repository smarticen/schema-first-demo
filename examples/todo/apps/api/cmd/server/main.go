package main

import (
	"example.com/todo/internal/biz"
	"example.com/todo/internal/bootstrap"
)

func main() {
	bootstrap.Run(biz.Build, webAssets())
}
