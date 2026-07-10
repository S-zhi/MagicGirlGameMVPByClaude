// Package logger 结构化日志接入：以标准库 log/slog 为统一 API，控制台输出
// 常开；配置了火山引擎日志服务（TLS）后，日志同时经官方异步 producer
// （攒批 / 重试 / 优雅冲刷）上报到云端 topic。
//
// SDK 参考 https://www.volcengine.com/docs/6470/116567 （volc-sdk-golang 的
// service/tls 模块）。与 DEEPSEEK_API_KEY / COZELOOP_* 一致，云端上报是
// 「可选」的：TLS_* 环境变量不全时静默降级为仅控制台，不阻塞启动。
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/volcengine/volc-sdk-golang/service/tls/common"
	"github.com/volcengine/volc-sdk-golang/service/tls/producer"
)

// TLS 接入配置的环境变量（在项目根目录 .env 配置，全部非空才启用上报）。
const (
	EnvEndpoint  = "TLS_ENDPOINT"          // 如 https://tls-cn-beijing.volces.com
	EnvRegion    = "TLS_REGION"            // 如 cn-beijing
	EnvAccessKey = "TLS_ACCESS_KEY_ID"     // 火山引擎 AK
	EnvSecretKey = "TLS_ACCESS_KEY_SECRET" // 火山引擎 SK
	EnvTopicID   = "TLS_TOPIC_ID"          // 日志主题 ID
	// EnvLevel 控制台与上报的最低日志级别：debug / info / warn / error，默认 info。
	EnvLevel = "LOG_LEVEL"
)

// Config 日志接入配置。字段留空时回落到对应环境变量。
type Config struct {
	Endpoint        string
	Region          string
	AccessKeyID     string
	AccessKeySecret string
	TopicID         string

	// Level 最低日志级别；nil 时读 LOG_LEVEL，再默认 Info。
	Level slog.Leveler
	// Console 控制台输出目标；nil 默认 os.Stdout。
	Console io.Writer

	// producer 测试注入口：非 nil 时不走真实 SDK 构造。
	producer producer.Producer
}

// Setup 初始化日志：返回 slog.Logger、退出前必须调用的 shutdown（冲刷
// producer 队列防丢日志）、是否启用了 TLS 上报。TLS 配置不全时 enabled=false，
// 返回仅控制台的 logger 与 no-op shutdown。
func Setup(cfg Config) (*slog.Logger, func(), bool) {
	level := resolveLevel(cfg.Level)
	console := cfg.Console
	if console == nil {
		console = os.Stdout
	}
	consoleHandler := slog.NewTextHandler(console, &slog.HandlerOptions{Level: level})

	fillFromEnv(&cfg)
	if cfg.Endpoint == "" || cfg.Region == "" || cfg.AccessKeyID == "" || cfg.AccessKeySecret == "" || cfg.TopicID == "" {
		return slog.New(consoleHandler), func() {}, false
	}

	p := cfg.producer
	if p == nil {
		pcfg := producer.GetDefaultProducerConfig()
		pcfg.ClientConfig = common.ClientConfig{
			Endpoint:        cfg.Endpoint,
			Region:          cfg.Region,
			AccessKeyID:     cfg.AccessKeyID,
			AccessKeySecret: cfg.AccessKeySecret,
		}
		p = producer.NewProducer(pcfg)
	}
	p.Start()

	source, _ := os.Hostname()
	tls := &tlsHandler{p: p, topic: cfg.TopicID, source: source, level: level}
	logg := slog.New(multiHandler{consoleHandler, tls})
	shutdown := func() { p.Close() } // 优雅关闭：冲刷队列中未上报的日志
	return logg, shutdown, true
}

// MustSetup Setup 的便捷封装：把 logger 设为 slog 全局默认（stdlib log.Printf
// 也会随之桥接到本日志链路），并打印启用状态。返回 shutdown。
func MustSetup(cfg Config) (*slog.Logger, func()) {
	logg, shutdown, enabled := Setup(cfg)
	slog.SetDefault(logg)
	if enabled {
		logg.Info("[logger] 已启用火山引擎 TLS 日志上报", "topic", cfg.TopicID)
	} else {
		logg.Info(fmt.Sprintf("[logger] 未配置 %s/%s/%s/%s/%s，仅输出到控制台",
			EnvEndpoint, EnvRegion, EnvAccessKey, EnvSecretKey, EnvTopicID))
	}
	return logg, shutdown
}

func fillFromEnv(cfg *Config) {
	if cfg.Endpoint == "" {
		cfg.Endpoint = strings.TrimSpace(os.Getenv(EnvEndpoint))
	}
	if cfg.Region == "" {
		cfg.Region = strings.TrimSpace(os.Getenv(EnvRegion))
	}
	if cfg.AccessKeyID == "" {
		cfg.AccessKeyID = strings.TrimSpace(os.Getenv(EnvAccessKey))
	}
	if cfg.AccessKeySecret == "" {
		cfg.AccessKeySecret = strings.TrimSpace(os.Getenv(EnvSecretKey))
	}
	if cfg.TopicID == "" {
		cfg.TopicID = strings.TrimSpace(os.Getenv(EnvTopicID))
	}
}

func resolveLevel(l slog.Leveler) slog.Leveler {
	if l != nil {
		return l
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvLevel))) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// ---------------------------------------------------------------- TLS handler

// tlsHandler 把 slog.Record 转成 TLS 日志（key-value Contents），经异步
// producer 上报。producer 内部自带攒批 / 重试 / 内存限流。
type tlsHandler struct {
	p      producer.Producer
	topic  string
	source string
	level  slog.Leveler

	attrs  []slog.Attr // WithAttrs 预置字段
	groups []string    // WithGroup 前缀
}

func (h *tlsHandler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= h.level.Level()
}

func (h *tlsHandler) Handle(_ context.Context, r slog.Record) error {
	m := map[string]string{
		"level": r.Level.String(),
		"msg":   r.Message,
	}
	for _, a := range h.attrs { // 预置字段的 key 已在 WithAttrs 时按当时的 group 解析
		m[a.Key] = fmt.Sprint(a.Value.Any())
	}
	r.Attrs(func(a slog.Attr) bool {
		m[h.key(a.Key)] = fmt.Sprint(a.Value.Any())
		return true
	})
	log := producer.GenerateLog(r.Time.UnixMilli(), m)
	// 回调传 nil：失败重试由 producer 配置负责，最终失败记录其内部日志
	return h.p.SendLog("", h.topic, h.source, "", log, nil)
}

func (h *tlsHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	nh := *h
	resolved := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs { // 按「此刻已打开的 group」解析 key（slog 语义）
		resolved = append(resolved, slog.Attr{Key: h.key(a.Key), Value: a.Value})
	}
	nh.attrs = append(append([]slog.Attr{}, h.attrs...), resolved...)
	return &nh
}

func (h *tlsHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	nh := *h
	nh.groups = append(append([]string{}, h.groups...), name)
	return &nh
}

func (h *tlsHandler) key(k string) string {
	if len(h.groups) == 0 {
		return k
	}
	return strings.Join(h.groups, ".") + "." + k
}

// ---------------------------------------------------------------- 多路 handler

// multiHandler 把一条日志同时分发给多个 handler（控制台 + TLS）。
type multiHandler []slog.Handler

func (m multiHandler) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range m {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (m multiHandler) Handle(ctx context.Context, r slog.Record) error {
	var firstErr error
	for _, h := range m {
		if !h.Enabled(ctx, r.Level) {
			continue
		}
		if err := h.Handle(ctx, r.Clone()); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make(multiHandler, len(m))
	for i, h := range m {
		out[i] = h.WithAttrs(attrs)
	}
	return out
}

func (m multiHandler) WithGroup(name string) slog.Handler {
	out := make(multiHandler, len(m))
	for i, h := range m {
		out[i] = h.WithGroup(name)
	}
	return out
}
