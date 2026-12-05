package main

//go:generate go run ./cmd/typegen

import (
	"os"

	laravel "go.laravel.com"

	"app/bootstrap"
	"app/commands"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "setup" {
		os.Exit(commands.RunSetupCLI(os.Args[2:], bootstrap.Options))
	}
	laravel.Run(bootstrap.Options())
}
