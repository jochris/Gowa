package storage

import (
	"encoding/json"
	"fmt"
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
	DeleteReaction string   `json:"delete_reaction"`
	LuneeAPIKey    string   `json:"lunee_api_key"`
	YTDLAPIKey     string   `json:"ytdl_api_key,omitempty"`
	MaxSubBots     int      `json:"max_subbots,omitempty"`
	FilePath       string   `json:"-"`
	Parent         *Config  `json:"-"`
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
		DeleteReaction: "❌",
		LuneeAPIKey:    "",
		YTDLAPIKey:     "",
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
	if strings.TrimSpace(c.LuneeAPIKey) == "" {
		if envKey := strings.TrimSpace(os.Getenv("LUNEE_API_KEY")); envKey != "" {
			c.LuneeAPIKey = envKey
		}
	}
	if strings.TrimSpace(c.YTDLAPIKey) == "" {
		if envKey := strings.TrimSpace(os.Getenv("YTDL_API_KEY")); envKey != "" {
			c.YTDLAPIKey = envKey
		}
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

func (c *Config) GetLuneeAPIKey() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	key := strings.TrimSpace(c.LuneeAPIKey)
	if key != "" {
		return key
	}
	if c.Parent != nil {
		return c.Parent.GetLuneeAPIKey()
	}
	return strings.TrimSpace(os.Getenv("LUNEE_API_KEY"))
}

func (c *Config) GetYTDLAPIKey() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	key := strings.TrimSpace(c.YTDLAPIKey)
	if key != "" {
		return key
	}
	if c.Parent != nil {
		return c.Parent.GetYTDLAPIKey()
	}
	return strings.TrimSpace(os.Getenv("YTDL_API_KEY"))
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
			_ = cfg.Save()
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

func SaveConfig(path string, cfg *Config) error {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()
	return saveConfigLocked(path, cfg)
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
		_ = os.Remove(tmpFile)
		return fmt.Errorf("gagal mengganti berkas konfigurasi secara atomik: %w", err)
	}

	return nil
}
