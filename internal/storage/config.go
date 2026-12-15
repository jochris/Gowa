package storage

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Config struct {
	mu             sync.RWMutex
	BotName        string   `json:"bot_name"`
	Prefix         string   `json:"prefix"`
	DBPath         string   `json:"db_path"`
	PhoneNumber    string   `json:"phone_number"`
	LogLevel       string   `json:"log_level"`
	IsPublic       bool     `json:"is_public"`
	OwnerNumbers   []string `json:"owner_numbers"`
	IgnoreOffline  bool     `json:"ignore_offline"`
	AntiCall       bool     `json:"anti_call"`
	DeleteReaction string   `json:"delete_reaction"`
	MaxSubBots     int      `json:"max_subbots,omitempty"`
	TrustedGroups  []string `json:"trusted_groups,omitempty"`
	FilePath       string   `json:"-"`
}

func defaultConfig() Config {
	return Config{
		BotName:        "Gowa",
		Prefix:         ".",
		DBPath:         "data/gowa.db",
		PhoneNumber:    "",
		LogLevel:       "INFO",
		IsPublic:       true,
		OwnerNumbers:   []string{},
		IgnoreOffline:  true,
		AntiCall:       true,
		DeleteReaction: "❌",
		MaxSubBots:     10,
		FilePath:       "config.json",
	}
}

func (c *Config) Validate() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if strings.TrimSpace(c.BotName) == "" {
		c.BotName = "Gowa"
	}
	if strings.TrimSpace(c.Prefix) == "" {
		c.Prefix = "."
	}
	if strings.TrimSpace(c.DBPath) == "" {
		c.DBPath = "data/gowa.db"
	}
	if strings.TrimSpace(c.LogLevel) == "" {
		c.LogLevel = "INFO"
	}
	if c.OwnerNumbers == nil {
		c.OwnerNumbers = []string{}
	}
	if strings.TrimSpace(c.DeleteReaction) == "" {
		c.DeleteReaction = "❌"
	}
	if c.MaxSubBots <= 0 {
		c.MaxSubBots = 10
	}
}

func (c *Config) GetIsPublic() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.IsPublic
}

func (c *Config) SetIsPublic(v bool) {
	c.mu.Lock()
	c.IsPublic = v
	c.mu.Unlock()
}

func (c *Config) ToggleIsPublic() bool {
	c.mu.Lock()
	c.IsPublic = !c.IsPublic
	v := c.IsPublic
	c.mu.Unlock()
	return v
}

func (c *Config) GetAntiCall() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.AntiCall
}

func (c *Config) SetAntiCall(v bool) {
	c.mu.Lock()
	c.AntiCall = v
	c.mu.Unlock()
}

func (c *Config) ToggleAntiCall() bool {
	c.mu.Lock()
	c.AntiCall = !c.AntiCall
	v := c.AntiCall
	c.mu.Unlock()
	return v
}

func (c *Config) GetPrefix() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if strings.TrimSpace(c.Prefix) == "" {
		return "."
	}
	return c.Prefix
}

func (c *Config) SetPrefix(p string) {
	p = strings.TrimSpace(p)
	if p == "" {
		p = "."
	}
	c.mu.Lock()
	c.Prefix = p
	c.mu.Unlock()
}

func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	path := c.FilePath
	if path == "" {
		path = "config.json"
	}
	return saveConfigLocked(path, c)
}

func LoadConfig(path string) (*Config, error) {
	cfg := defaultConfig()
	cfg.FilePath = path

	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg.Validate()
			if err := cfg.Save(); err != nil {
				log.Printf("config: gagal menyimpan config: %v", err)
			}
			return &cfg, nil
		}
		return nil, fmt.Errorf("gagal membuka berkas konfigurasi: %w", err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("gagal membedah JSON konfigurasi: %w", err)
	}

	cfg.FilePath = path
	cfg.Validate()
	return &cfg, nil
}

func saveConfigLocked(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("gagal serialisasi konfigurasi: %w", err)
	}

	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("gagal membuat direktori konfigurasi: %w", err)
		}
	}

	tmpFile := path + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0600); err != nil {
		return fmt.Errorf("gagal menulis berkas sementara: %w", err)
	}

	if err := os.Rename(tmpFile, path); err != nil {
		if rmErr := os.Remove(tmpFile); rmErr != nil {
			log.Printf("config: gagal menghapus file sementara %s: %v", tmpFile, rmErr)
		}
		return fmt.Errorf("gagal mengganti berkas konfigurasi secara atomik: %w", err)
	}

	return nil
}

// IsTrustedGroup reports whether a group JID is trusted by the owner.
// Trusted groups keep responding to commands even in self mode.
func (c *Config) IsTrustedGroup(chatJID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, g := range c.TrustedGroups {
		if g == chatJID {
			return true
		}
	}
	return false
}

func (c *Config) AddTrustedGroup(chatJID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, g := range c.TrustedGroups {
		if g == chatJID {
			return false
		}
	}
	c.TrustedGroups = append(c.TrustedGroups, chatJID)
	return true
}

func (c *Config) RemoveTrustedGroup(chatJID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, g := range c.TrustedGroups {
		if g == chatJID {
			c.TrustedGroups = append(c.TrustedGroups[:i], c.TrustedGroups[i+1:]...)
			return true
		}
	}
	return false
}

func (c *Config) ListTrustedGroups() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]string(nil), c.TrustedGroups...)
}
