package main

//go:generate go run ./cmd/typegen

import (
	"os"

	laravel "go.laravel.com"

	"github.com/appsyslab/ducklens/bootstrap"
	"github.com/appsyslab/ducklens/commands"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "setup" {
		os.Exit(commands.RunSetupCLI(os.Args[2:], func() laravel.Options { return bootstrap.Options() }))
	}
	laravel.Run(bootstrap.Options())
}
