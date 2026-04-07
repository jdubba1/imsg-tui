package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
)

type UserConfig struct {
	Favorites            []string `json:"favorites"`
	SidebarWidth         int      `json:"sidebar_width,omitempty"`
	SentColor            string   `json:"sent_color,omitempty"`
	RecvColor            string   `json:"recv_color,omitempty"`
	Placeholder          string   `json:"placeholder,omitempty"`
	PollSeconds          int      `json:"poll_seconds,omitempty"`
	ShowHelp             *bool    `json:"show_help,omitempty"`
	ExperimentalMarkRead *bool    `json:"experimental_mark_read,omitempty"`
}

func defaultUserConfig() UserConfig {
	return UserConfig{
		Favorites:    []string{},
		SidebarWidth: 22,
		Placeholder:  "message",
		PollSeconds:  3,
	}
}

func loadUserConfig() UserConfig {
	home, err := os.UserHomeDir()
	if err != nil {
		return defaultUserConfig()
	}
	path := filepath.Join(home, ".config", "imsg-tui", "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		uc := defaultUserConfig()
		if b, err := json.MarshalIndent(uc, "", "  "); err == nil {
			os.MkdirAll(filepath.Dir(path), 0755)
			os.WriteFile(path, b, 0644)
		}
		return uc
	}
	uc := defaultUserConfig()
	if err := json.Unmarshal(data, &uc); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: config.json parse error: %v (using defaults)\n", err)
	}
	// Enforce minimums
	if uc.SidebarWidth < 16 {
		uc.SidebarWidth = 16
	}
	if uc.PollSeconds < 1 {
		uc.PollSeconds = 3
	}
	return uc
}

func main() {
	// Check for --demo flag
	demo := false
	var args []string
	for _, arg := range os.Args[1:] {
		if arg == "--demo" {
			demo = true
		} else {
			args = append(args, arg)
		}
	}

	var db *DB
	var contacts *ContactStore
	var uc UserConfig

	if demo {
		var err error
		db, err = OpenDemoDB()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		contacts = &ContactStore{Contacts: DemoContacts()}
		uc = loadUserConfig()
	} else {
		var wg sync.WaitGroup
		var dbErr, contactsErr error

		wg.Add(3)
		go func() {
			defer wg.Done()
			db, dbErr = OpenDB()
		}()
		go func() {
			defer wg.Done()
			contacts, contactsErr = NewContactStore()
		}()
		go func() {
			defer wg.Done()
			uc = loadUserConfig()
		}()
		wg.Wait()

		if dbErr != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", dbErr)
			os.Exit(1)
		}
		if contactsErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not load contacts: %v\n", contactsErr)
			contacts = &ContactStore{Contacts: make(map[string]string)}
		}
	}
	defer db.Close()
	if !demo && uc.ExperimentalMarkRead != nil && *uc.ExperimentalMarkRead {
		if err := db.OpenDBWrite(); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not open chat.db for writing: %v\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "⚠ experimental_mark_read enabled — writing to chat.db\n")
		}
	}

	config := DefaultConfig()
	if demo {
		config.Favorites = demoNames[:5]
		config.ShowHelp = true
		config.Demo = true
	} else {
		config.Favorites = uc.Favorites
		config.SidebarWidth = uc.SidebarWidth
		config.Placeholder = uc.Placeholder
		config.SentColor = uc.SentColor
		config.RecvColor = uc.RecvColor
		config.PollSeconds = uc.PollSeconds
		if uc.ShowHelp != nil {
			config.ShowHelp = *uc.ShowHelp
		} else {
			config.ShowHelp = true
		}
		if uc.ExperimentalMarkRead != nil && *uc.ExperimentalMarkRead {
			config.ExperimentalMarkRead = true
		}
	}

	if len(args) > 0 {
		config.OpenTo = strings.Join(args, " ")
	}

	model := NewModel(db, contacts, config)

	p := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
