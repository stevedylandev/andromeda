// Jeeves CLI: self-hosted AI chat with a web UI and a terminal UI.
//
//	jeeves                            launch the interactive TUI
//	jeeves tui [-r URL] [-k KEY]      launch the interactive TUI
//	jeeves auth                       save remote URL + API key to config
//	jeeves server [--host H] [--port P] start the web server
//	jeeves --help
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/stevedylandev/andromeda/apps/jeeves/internal/ai"
	"github.com/stevedylandev/andromeda/apps/jeeves/tui"
)

const defaultModel = ai.DefaultModel

const usage = `jeeves — self-hosted AI chat

usage:
  jeeves                              launch interactive TUI
  jeeves tui [-r URL] [-k KEY] [--db PATH]
  jeeves auth                         save remote URL + API key to ~/.config/jeeves/config.toml
  jeeves server [--host HOST] [--port PORT]
  jeeves --help

env:
  JEEVES_REMOTE_URL  default remote URL for the TUI
  JEEVES_API_KEY     API key for /api endpoints (server) and remote TUI requests
  JEEVES_DB_PATH     local sqlite path for TUI in local mode
  OPENROUTER_API_KEY required for local-mode chat
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		runTUI(nil)
		return
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Print(usage)
	case "server":
		runServer(args[1:])
	case "tui":
		runTUI(args[1:])
	case "auth":
		runAuth(args[1:])
	default:
		fmt.Print(usage)
	}
}

func runTUI(args []string) {
	if err := tui.Run(tui.ParseArgs(args)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func configuredModels() ([]string, string) {
	return ai.ConfiguredModels()
}

func loadSystemPrompt() (string, error) {
	return ai.LoadSystemPrompt()
}

func formatTime(value string) string {
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.UTC)
	if err != nil {
		return value
	}
	return parsed.Format("Jan 2, 15:04")
}
