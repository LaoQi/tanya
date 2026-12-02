package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/battlelab/tools"
)

type UI struct {
	ShowReasoning   bool              `yaml:"show_reasoning"`
	Bell            bool              `yaml:"bell"`
	NotifyOSC       bool              `yaml:"notify_osc"`
	NotifyCmd       string            `yaml:"notify_cmd"`
	Colors          string            `yaml:"colors"`
	Theme           string            `yaml:"theme"`
	Palette         map[string]string `yaml:"palette"`
	ToolOutputLines int               `yaml:"tool_output_lines"`
	ImageMaxBytes   int               `yaml:"image_max_bytes"`
	ImageResize     bool              `yaml:"image_resize"`
}

type Config struct {
	agent.Config      `yaml:",inline"`
	UI                `yaml:",inline"`
	Shell             string `yaml:"shell"`
	LogFile           string `yaml:"log_file"`
	HandoffHintTokens int    `yaml:"handoff_hint_tokens"`
	Path              string `yaml:"-"`
}

var Version = "dev"

const DefaultShell = "vbash"

const MsgBadHandoffHintFmt = "handoff_hint_tokens 不能为负（%d）；0 表示关闭，留空用默认值"

const (
	DefaultLocalDir          = ".tanya"
	UserAgentProduct         = "tanya"
	UserAgentURL             = "https://github.com/LaoQi/tanya"
	DefaultToolOutputLines   = 20
	DefaultMaxRetries        = 2
	maxRetriesLimit          = 20
	DefaultImageDetail       = "low"
	DefaultTheme             = "nord"
	DefaultSessionMode       = "auto"
	DefaultDataDirSuffix     = ".local/share/tanya"
	DefaultLogFileSuffix     = ".local/state/tanya/tanya.log"
	DefaultConfigPathSuffix  = ".config/tanya/config.yaml"
	GlobalAgentsSuffix       = ".config/tanya/AGENTS.md"
	DefaultHandoffHintTokens = 196000
)

// UserAgent 组装出站 UA（与 -v 同源的版本号）。
func UserAgent(version string) string {
	return fmt.Sprintf("%s/%s (+%s)", UserAgentProduct, version, UserAgentURL)
}

// GlobalAgentsPath 返回"全局说明"文件路径（agent 侧不预设路径，由调用方注入）。
func GlobalAgentsPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, filepath.FromSlash(GlobalAgentsSuffix))
}

func defaultDataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, filepath.FromSlash(DefaultDataDirSuffix))
}

// DefaultLogFile 返回默认日志路径（XDG state 目录，与 data_dir 分开）。
func DefaultLogFile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, filepath.FromSlash(DefaultLogFileSuffix))
}

func defaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, filepath.FromSlash(DefaultConfigPathSuffix))
}

func Default() *Config {
	return &Config{
		Config: agent.Config{
			BaseURL:          "https://api.openai.com/v1",
			Model:            "deepseek-v4-flash",
			Temperature:      0.7,
			ImageDetail:      DefaultImageDetail,
			ApiProtocol:      "responses",
			MaxRetries:       DefaultMaxRetries,
			SessionMode:      DefaultSessionMode,
			LocalDir:         DefaultLocalDir,
			UserAgent:        UserAgent(Version),
			DataDir:          defaultDataDir(),
			AutoArchive:      true,
			ArchiveThreshold: agent.DefaultArchiveThreshold,
			ArchiveKeep:      agent.DefaultArchiveKeep,
		},
		Path:              defaultConfigPath(),
		Shell:             DefaultShell,
		LogFile:           DefaultLogFile(),
		HandoffHintTokens: DefaultHandoffHintTokens,
		UI: UI{
			Theme:           DefaultTheme,
			ToolOutputLines: DefaultToolOutputLines,
			ImageMaxBytes:   tools.DefaultImageMaxBytes,
			ImageResize:     true,
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()
	if path == "" {
		path = cfg.Path
	} else {
		path = normalizeConfigPath(path)
	}
	cfg.Path = path
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := yaml.Unmarshal(b, cfg); err != nil {
			return nil, fmt.Errorf(agent.MsgConfigParse, path, err)
		}
	case !os.IsNotExist(err):
		return nil, err
	}

	if v := os.Getenv("TANYA_BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
	if v := os.Getenv("TANYA_API_KEY"); v != "" {
		cfg.APIKey = v
	}
	if v := os.Getenv("TANYA_MODEL"); v != "" {
		cfg.Model = v
	}
	if v := os.Getenv("TANYA_TEMPERATURE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.Temperature = f
		}
	}
	if v := os.Getenv("TANYA_REASONING_EFFORT"); v != "" {
		cfg.ReasoningEffort = v
	}
	if v := os.Getenv("TANYA_IMAGE_DETAIL"); v != "" {
		cfg.ImageDetail = v
	}
	if v := os.Getenv("TANYA_API_PROTOCOL"); v != "" {
		cfg.ApiProtocol = v
	}
	if v := os.Getenv("TANYA_MAX_RETRIES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxRetries = n
		}
	}
	if v := os.Getenv("TANYA_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("TANYA_SESSION_MODE"); v != "" {
		cfg.SessionMode = v
	}
	if v := os.Getenv("TANYA_THEME"); v != "" {
		cfg.Theme = v
	}
	if v := os.Getenv("TANYA_USER_AGENT"); v != "" {
		cfg.UserAgent = v
	}
	if v := os.Getenv("TANYA_SHELL"); v != "" {
		cfg.Shell = v
	}
	if v := os.Getenv("TANYA_TOOL_OUTPUT_LINES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.ToolOutputLines = n
		}
	}

	if cfg.ToolOutputLines < 1 || cfg.ToolOutputLines > 1000 {
		cfg.ToolOutputLines = DefaultToolOutputLines
	}
	if cfg.ImageMaxBytes < 1 {
		cfg.ImageMaxBytes = tools.DefaultImageMaxBytes
	}
	if cfg.MaxRetries < 0 || cfg.MaxRetries > maxRetriesLimit {
		cfg.MaxRetries = DefaultMaxRetries
	}
	if cfg.HandoffHintTokens < 0 {
		return nil, fmt.Errorf(MsgBadHandoffHintFmt, cfg.HandoffHintTokens)
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = UserAgent(Version)
	}
	cfg.NotifyCmd = strings.TrimSpace(cfg.NotifyCmd)
	cfg.ReasoningEffort = agent.NormalizeEffort(cfg.ReasoningEffort)
	cfg.ImageDetail = agent.NormalizeImageDetail(cfg.ImageDetail)
	rawProtocol := cfg.ApiProtocol
	cfg.ApiProtocol = agent.NormalizeApiProtocol(cfg.ApiProtocol)
	if cfg.ApiProtocol == "" {
		return nil, fmt.Errorf(agent.MsgBadApiProtocol, rawProtocol)
	}
	cfg.SessionMode = strings.ToLower(strings.TrimSpace(cfg.SessionMode))
	cfg.DataDir = expandHome(cfg.DataDir)
	if cfg.DataDir == "" {
		cfg.DataDir = defaultDataDir()
	}
	cfg.LogFile = strings.TrimSpace(expandHome(cfg.LogFile))
	if cfg.LogFile == "" {
		cfg.LogFile = DefaultLogFile()
	}
	if cfg.SessionMode == "" {
		cfg.SessionMode = DefaultSessionMode
	}
	if strings.TrimSpace(cfg.LocalDir) == "" {
		cfg.LocalDir = DefaultLocalDir
	}
	cfg.ConfigPath = cfg.Path

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf(agent.MsgNilConfig)
	}
	return c.Config.Validate()
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

func normalizeConfigPath(p string) string {
	p = expandHome(p)
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}
