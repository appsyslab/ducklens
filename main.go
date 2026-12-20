package main

//go:generate go run ./cmd/typegen

import (
	"fmt"
	"os"

	laravel "go.laravel.com"

	"github.com/appsyslab/ducklens/bootstrap"
	"github.com/appsyslab/ducklens/commands"
	"github.com/appsyslab/ducklens/services"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Printf("ducklens %s (commit: %s, built: %s)\n", version, commit, date)
			return
		case "setup":
			os.Exit(commands.RunSetupCLI(os.Args[2:], func() laravel.Options { return bootstrap.Options() }))
		}
	}
	services.ApplyLocalBindDefault()
	laravel.Run(bootstrap.Options())
}
