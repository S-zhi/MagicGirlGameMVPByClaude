// Package chatmodel 模型调用抽象层（R-17 前置件）。
//
// 对上只暴露 eino 的 model.BaseChatModel 接口；对下按 Provider 分发到具体
// 厂商实现。MVP 只实现 OpenAI 兼容协议（DeepSeek），Anthropic 留扩展位。
package chatmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
)

const (
	// DefaultBaseURL DeepSeek 的 OpenAI 兼容接入点。
	DefaultBaseURL = "https://api.deepseek.com"
	// DefaultModel MVP 默认单模型。
	DefaultModel = "deepseek-chat"
	// EnvAPIKey API Key 的环境变量名（在项目根目录 .env 中配置）。
	EnvAPIKey = "DEEPSEEK_API_KEY"

	defaultTimeout = 60 * time.Second
)

// Config 构造一个 ChatModel 所需的全部参数。
type Config struct {
	Provider    string // "openai"（默认）/ "anthropic"（预留）
	BaseURL     string // 空值默认 DefaultBaseURL
	APIKey      string // 空值从环境变量 EnvAPIKey 读取
	Model       string // 空值默认 DefaultModel
	Temperature *float32
	MaxTokens   *int
	Timeout     time.Duration
}

// New 按配置构造 eino ChatModel。调用方只依赖 model.BaseChatModel 接口，
// 换 provider 不影响上层代码。
func New(ctx context.Context, cfg Config) (model.BaseChatModel, error) {
	switch cfg.Provider {
	case "", "openai":
		return newOpenAICompatible(ctx, cfg)
	case "anthropic":
		return nil, fmt.Errorf("chatmodel: provider %q 尚未实现（R-17 预留位）", cfg.Provider)
	default:
		return nil, fmt.Errorf("chatmodel: 未知 provider %q", cfg.Provider)
	}
}

func newOpenAICompatible(ctx context.Context, cfg Config) (model.BaseChatModel, error) {
	apiKey := cfg.APIKey
	if apiKey == "" {
		apiKey = os.Getenv(EnvAPIKey)
	}
	if apiKey == "" {
		return nil, fmt.Errorf("chatmodel: 缺少 API Key（请在 .env 配置 %s）", EnvAPIKey)
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	modelName := cfg.Model
	if modelName == "" {
		modelName = DefaultModel
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	return openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:      apiKey,
		BaseURL:     baseURL,
		Model:       modelName,
		Temperature: cfg.Temperature,
		MaxTokens:   cfg.MaxTokens,
		Timeout:     timeout,
	})
}

func init() {
	err := loadProviderEnvMapper("src/cfg/chatmodel.json")
	log.Fatal("加载ChatModel Env变量 Failed", err)
}

var providerEnvMapper map[string]map[string]string

func loadProviderEnvMapper(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read provider config: %w", err)
	}
	if err := json.Unmarshal(data, &providerEnvMapper); err != nil {
		return fmt.Errorf("parse provider config: %w", err)
	}
	return nil
}

func NewChatModel(ctx context.Context, provider string) (*openai.ChatModel, error) {

	cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:          providerEnvMapper[provider]["api_key"],
		Model:           providerEnvMapper[provider]["model_name"],
		BaseURL:         providerEnvMapper[provider]["base_url"],
		ReasoningEffort: openai.ReasoningEffortLevelHigh,
	})
	if err != nil {
		log.Fatalf("NewChatModel failed, err=%v", err)
	}
	return cm, nil
}
