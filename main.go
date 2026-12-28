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
		case "--help", "-h", "help":
			fmt.Printf(`DuckLens %s — Local-first DuckDB analytics workbench & CLI

Usage:
  ducklens [server flags]          Start the web workbench (default: 127.0.0.1:8000)
  ducklens setup [flags]           Interactive first-run configuration wizard
  ducklens open <dir> [flags]      Validate and inspect a Git-native workspace directory
  ducklens run <file.sql> [flags]  Execute a SQL query headlessly (--workspace, --param, --format, --output, --json)
  ducklens check [path] [flags]    Run ODCS v3 data contract checks (defaults to <workspace>/contracts)
  ducklens diff [flags]            Compare two sources or SQL queries (--left, --right, --keys, --fail-on-diff)
  ducklens --version, -v           Print version, commit, and build date
`, version)
			return
		case "setup":
			os.Exit(commands.RunSetupCLI(os.Args[2:], func() laravel.Options { return bootstrap.Options() }))
		case "open":
			_, code := commands.RunOpenCLI(os.Args[2:], os.Stdout, os.Stderr)
			os.Exit(code)
		case "run":
			os.Exit(commands.RunQueryCLI(os.Args[2:], os.Stdout, os.Stderr))
		case "check":
			os.Exit(commands.RunCheckCLI(os.Args[2:], os.Stdout, os.Stderr))
		case "diff":
			os.Exit(commands.RunDiffCLI(os.Args[2:], os.Stdout, os.Stderr))
		}
	}
	services.ApplyLocalBindDefault()
	laravel.Run(bootstrap.Options())
}
