package logger

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/volcengine/volc-sdk-golang/service/tls/pb"
	"github.com/volcengine/volc-sdk-golang/service/tls/producer"
)

// fakeProducer 实现 producer.Producer：记录 SendLog 调用，零网络。
type fakeProducer struct {
	mu      sync.Mutex
	started bool
	closed  bool
	topics  []string
	logs    []*pb.Log
}

func (f *fakeProducer) SendLog(_, topic, _, _ string, log *pb.Log, _ producer.CallBack) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.topics = append(f.topics, topic)
	f.logs = append(f.logs, log)
	return nil
}

func (f *fakeProducer) SendLogs(_, topic, _, _ string, logs *pb.LogGroup, _ producer.CallBack) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.topics = append(f.topics, topic)
	f.logs = append(f.logs, logs.Logs...)
	return nil
}

func (f *fakeProducer) ResetAccessKeyToken(_, _, _ string) {}
func (f *fakeProducer) SetAPIKey(_ string)                 {}
func (f *fakeProducer) Start()                             { f.started = true }
func (f *fakeProducer) Close()                             { f.closed = true }
func (f *fakeProducer) ForceClose()                        {}

func contents(l *pb.Log) map[string]string {
	m := make(map[string]string, len(l.Contents))
	for _, c := range l.Contents {
		m[c.Key] = c.Value
	}
	return m
}

func clearTLSEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{EnvEndpoint, EnvRegion, EnvAccessKey, EnvSecretKey, EnvTopicID, EnvLevel} {
		t.Setenv(k, "")
	}
}

// TestSetup_ConsoleOnlyWhenUnconfigured TLS_* 不全时仅控制台输出、不启用上报，
// shutdown 为可安全调用的 no-op。
func TestSetup_ConsoleOnlyWhenUnconfigured(t *testing.T) {
	clearTLSEnv(t)
	var buf bytes.Buffer
	logg, shutdown, enabled := Setup(Config{Console: &buf})
	if enabled {
		t.Fatal("未配置 TLS 时不应启用上报")
	}
	logg.Info("hello", "k", "v")
	if !strings.Contains(buf.String(), "hello") || !strings.Contains(buf.String(), "k=v") {
		t.Fatalf("控制台输出异常: %s", buf.String())
	}
	shutdown() // no-op
}

// TestSetup_TLSEnabled 配置齐全（注入 fake producer）：日志同时进控制台与 TLS，
// 字段完整转换，shutdown 触发 producer.Close 冲刷。
func TestSetup_TLSEnabled(t *testing.T) {
	clearTLSEnv(t)
	fp := &fakeProducer{}
	var buf bytes.Buffer
	logg, shutdown, enabled := Setup(Config{
		Endpoint: "https://tls-cn-beijing.volces.com", Region: "cn-beijing",
		AccessKeyID: "ak", AccessKeySecret: "sk", TopicID: "topic-1",
		Console: &buf, producer: fp,
	})
	if !enabled {
		t.Fatal("配置齐全应启用上报")
	}
	if !fp.started {
		t.Fatal("producer 未 Start")
	}

	logg.Info("审判开始", "match_id", "m-1", "round", 3)
	logg.With("agent_id", "lily").WithGroup("turn").Warn("轮次告警", "seq", 2)

	fp.mu.Lock()
	n := len(fp.logs)
	fp.mu.Unlock()
	if n != 2 {
		t.Fatalf("TLS 收到日志条数 = %d, 期望 2", n)
	}
	if fp.topics[0] != "topic-1" {
		t.Fatalf("topic = %q, 期望 topic-1", fp.topics[0])
	}

	m0 := contents(fp.logs[0])
	if m0["msg"] != "审判开始" || m0["level"] != "INFO" || m0["match_id"] != "m-1" || m0["round"] != "3" {
		t.Fatalf("日志字段转换异常: %+v", m0)
	}
	if fp.logs[0].Time <= 0 {
		t.Fatal("日志时间未填充")
	}

	// WithAttrs 预置字段 + WithGroup 前缀
	m1 := contents(fp.logs[1])
	if m1["agent_id"] != "lily" || m1["turn.seq"] != "2" || m1["level"] != "WARN" {
		t.Fatalf("WithAttrs/WithGroup 转换异常: %+v", m1)
	}

	// 控制台同样有输出（多路分发）
	if !strings.Contains(buf.String(), "审判开始") {
		t.Fatalf("控制台缺少输出: %s", buf.String())
	}

	shutdown()
	if !fp.closed {
		t.Fatal("shutdown 应调用 producer.Close 冲刷队列")
	}
}

// TestSetup_LevelFilter LOG_LEVEL 过滤：warn 级别下 Info 不上报、Warn 上报。
func TestSetup_LevelFilter(t *testing.T) {
	clearTLSEnv(t)
	fp := &fakeProducer{}
	logg, shutdown, _ := Setup(Config{
		Endpoint: "e", Region: "r", AccessKeyID: "a", AccessKeySecret: "s", TopicID: "t",
		Level: slog.LevelWarn, Console: &bytes.Buffer{}, producer: fp,
	})
	defer shutdown()

	logg.Info("应被过滤")
	logg.Warn("应上报")

	fp.mu.Lock()
	defer fp.mu.Unlock()
	if len(fp.logs) != 1 || contents(fp.logs[0])["msg"] != "应上报" {
		t.Fatalf("级别过滤异常: %d 条", len(fp.logs))
	}
}
