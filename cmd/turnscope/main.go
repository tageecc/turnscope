package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/charmbracelet/bubbletea"

	"github.com/tageecc/turnscope/internal/analyzer"
	"github.com/tageecc/turnscope/internal/tui"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	home, _ := os.UserHomeDir()
	defaultCodexHome := filepath.Join(home, ".codex")

	codexHome := flag.String("codex-home", defaultCodexHome, "Codex state directory")
	threadID := flag.String("thread", "", "open a specific thread directly")
	latest := flag.Bool("latest", false, "open the most recent thread directly")
	plain := flag.Bool("plain", false, "print a text report instead of opening the TUI")
	noMotion := flag.Bool("no-motion", false, "disable TUI motion")
	turn := flag.Int("turn", -1, "zero-based turn index; -1 selects the latest turn")
	limit := flag.Int("limit", 100, "maximum recent sessions to list")
	showVersion := flag.Bool("version", false, "print version information")
	flag.Parse()
	if *showVersion {
		fmt.Printf("turnscope %s (%s, %s)\n", version, commit, date)
		return
	}

	store, err := analyzer.Open(*codexHome)
	if err != nil {
		fatal(err)
	}
	defer store.Close()

	threads, err := store.ListThreads(*limit)
	if err != nil {
		fatal(err)
	}
	if len(threads) == 0 {
		fatal(fmt.Errorf("no Codex sessions found under %s", *codexHome))
	}

	selected := *threadID
	if selected == "" && *latest {
		selected = threads[0].ID
	}

	if *plain {
		if selected == "" {
			selected = threads[0].ID
		}
		report, err := store.AnalyzeTurn(selected, *turn)
		if err != nil {
			fatal(err)
		}
		fmt.Print(analyzer.FormatPlain(report))
		return
	}

	model := tui.NewWithMotion(store, threads, selected, !*noMotion)
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "turnscope:", err)
	os.Exit(1)
}
