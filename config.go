package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds the few preferences Linux Centre itself remembers.
type Config struct {
	Theme          string `json:"theme"` // "system", "light", "dark"
	MenuPromptDone bool   `json:"menu_prompt_done"`
	ShowAllProcs   bool   `json:"show_all_processes"`
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "linux-centre", "config.json")
}

func loadConfig() Config {
	c := Config{Theme: "system"}
	if b, err := os.ReadFile(configPath()); err == nil {
		json.Unmarshal(b, &c)
	}
	if c.Theme == "" {
		c.Theme = "system"
	}
	return c
}

func (c Config) save() {
	p := configPath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(c, "", "  ")
	os.WriteFile(p, b, 0o644)
}
