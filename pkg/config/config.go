package config

import (
	"os"

	"github.com/Twelveeee/golib/logger"
	"gopkg.in/yaml.v3"
)

// Config 应用配置
type Config struct {
	Database  DatabaseConfig `yaml:"database"`
	LLM       []LLMConfig    `yaml:"llm"`
	Prompt    PromptConfig   `yaml:"prompt"`
	Script    ScriptConfig   `yaml:"script"`
	API       APIConfig      `yaml:"api"`
	LogConfig logger.Config  `yaml:"log"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	DBName   string `yaml:"dbname"`
}

// LLMConfig LLM配置
type LLMConfig struct {
	Name     string `yaml:"name"`     // llm 名称
	Provider string `yaml:"provider"` // openai, deepseek, gemini
	APIKey   string `yaml:"api_key"`  // api_key
	BaseURL  string `yaml:"base_url"` // 可选，自定义API地址
	Model    string `yaml:"model"`    // 模型名称
	RPM      int    `yaml:"rpm"`      // 每分钟请求数限制
	Default  bool   `yaml:"default"`  // 是否默认使用
}

// PromptConfig prompt配置
type PromptConfig struct {
	TitleLLM          string `yaml:"title_llm"`           // 生成标题的LLM名称
	TitlePrompt       string `yaml:"title_prompt"`        // 生成标题的prompt
	ScoreLLM          string `yaml:"score_llm"`           // 评分的LLM名称
	ScorePrompt       string `yaml:"score_prompt"`        // 评分的prompt
	SummaryLLM        string `yaml:"summary_llm"`         // 总结的llm
	SummaryPrompt     string `yaml:"summary_prompt"`      // 总结的prompt
	SummaryHtmlLLM    string `yaml:"summary_html_llm"`    // 总结的html的llm
	SummaryHtmlPrompt string `yaml:"summary_html_prompt"` // 总结的html的prompt
}

// ScriptConfig 脚本配置
type ScriptConfig struct {
	Enable            *bool  `yaml:"enable"`             // 是否启用定时任务，默认true
	DefaultInterval   int    `yaml:"default_interval"`   // 默认抓取间隔(秒)
	Concurrent        int    `yaml:"concurrent"`         // 并发数
	FetchInterval     int    `yaml:"fetch_interval"`     // 检查抓取的间隔(分钟)，默认10分钟
	ReprocessInterval int    `yaml:"reprocess_interval"` // 重新处理未完成LLM的间隔(分钟)，默认5分钟
	RSSHubEndpoint    string `yaml:"rsshub_endpoint"`    // RSSHub 的端点，例如 https://rsshub.app
	RSSHubAccessKey   string `yaml:"rsshub_access_key"`  // RSSHub 的访问密钥，用于访问控制
}

// IsEnabled 返回是否启用定时任务，默认为true
func (s *ScriptConfig) IsEnabled() bool {
	if s.Enable == nil {
		return true // 默认启用
	}
	return *s.Enable
}

// APIConfig API配置
type APIConfig struct {
	HTTPPort int `yaml:"http_port"`
	MCPPort  int `yaml:"mcp_port"`
}

// LoadConfig 从文件加载配置
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// SaveConfig 保存配置到文件
func SaveConfig(path string, cfg *Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// GetLLM 根据名称获取LLM配置
// 选择逻辑：名字匹配 > 默认LLM > 第一个LLM
func (c *Config) GetLLM(name string) *LLMConfig {
	if len(c.LLM) == 0 {
		panic("no LLM config found")
	}

	// 如果指定了名称，先尝试按名称匹配
	if name != "" {
		for i := range c.LLM {
			if c.LLM[i].Name == name {
				return &c.LLM[i]
			}
		}
	}

	// 没有匹配到名称，查找默认LLM
	for i := range c.LLM {
		if c.LLM[i].Default {
			return &c.LLM[i]
		}
	}

	// 没有默认LLM，返回第一个
	return &c.LLM[0]
}
