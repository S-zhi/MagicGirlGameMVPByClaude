package logger

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/volcengine/volc-sdk-golang/service/tls/common"
	"github.com/volcengine/volc-sdk-golang/service/tls/producer"
)

// diagCallback 捕获 producer 的成败回调，给出确定性的上报结果。
type diagCallback struct{ ch chan *producer.Result }

func (c *diagCallback) Success(r *producer.Result) { c.ch <- r }
func (c *diagCallback) Fail(r *producer.Result)    { c.ch <- r }

// TestTLS_RealUploadDiagnostic 真实上报诊断（走网络，写入你的 TLS topic；
// 无 LLM 费用）。门禁：.env 配齐 TLS_* 且显式 RUN_TLS_DIAG=1 才执行：
//
//	RUN_TLS_DIAG=1 go test ./src/tool/logger/ -run TestTLS_RealUploadDiagnostic -v
//
// 两段验证：
//  1. 裸 producer + 回调：拿到确定性成败与 RequestId / ErrorCode；
//  2. 完整 Setup 链路：slog → tlsHandler → producer → shutdown 冲刷。
func TestTLS_RealUploadDiagnostic(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(thisFile), "..", "..", "..") // src/tool/logger -> 项目根
	_ = godotenv.Load(filepath.Join(root, ".env"))

	if os.Getenv("RUN_TLS_DIAG") != "1" {
		t.Skip("需显式 RUN_TLS_DIAG=1 才执行（真实写入 TLS topic）")
	}
	for _, k := range []string{EnvEndpoint, EnvRegion, EnvAccessKey, EnvSecretKey, EnvTopicID} {
		if os.Getenv(k) == "" {
			t.Skipf("未配置 %s，跳过", k)
		}
	}
	topic := os.Getenv(EnvTopicID)

	// ---- 第 1 段：裸 producer + 回调，确定性成败 ----
	pcfg := producer.GetDefaultProducerConfig()
	pcfg.ClientConfig = common.ClientConfig{
		Endpoint:        os.Getenv(EnvEndpoint),
		Region:          os.Getenv(EnvRegion),
		AccessKeyID:     os.Getenv(EnvAccessKey),
		AccessKeySecret: os.Getenv(EnvSecretKey),
	}
	pcfg.Retries = 1 // 诊断场景快速失败，不做长重试
	p := producer.NewProducer(pcfg)
	p.Start()

	cb := &diagCallback{ch: make(chan *producer.Result, 1)}
	log := producer.GenerateLog(time.Now().UnixMilli(), map[string]string{
		"msg":   "TLS 接入诊断探针",
		"level": "INFO",
		"from":  "magic-girl-game/diagnostic",
	})
	if err := p.SendLog("", topic, "diagnostic", "", log, cb); err != nil {
		t.Fatalf("SendLog 入队失败: %v", err)
	}

	select {
	case r := <-cb.ch:
		for i, a := range r.Attempts {
			t.Logf("attempt#%d success=%v requestId=%q errorCode=%q errorMessage=%q",
				i, a.SuccessFlag, a.RequestId, a.ErrorCode, a.ErrorMessage)
		}
		if !r.SuccessFlag {
			p.Close()
			t.Fatalf("上报失败（见上方 attempt 详情），常见原因：topic ID 不正确 / AK-SK 无该 topic 写权限 / endpoint 与 region 不匹配")
		}
		t.Log("✅ 裸 producer 上报成功")
	case <-time.After(30 * time.Second):
		p.Close()
		t.Fatal("等待上报回调超时（30s）")
	}
	p.Close()

	// ---- 第 2 段：完整 Setup 链路（slog → tlsHandler → producer）----
	var buf bytes.Buffer
	logg, shutdown, enabled := Setup(Config{Console: &buf})
	if !enabled {
		t.Fatal("Setup 应启用 TLS 上报")
	}
	logg.Info("魔女审判 · 日志链路端到端验证", "match_id", "diag-1", "agent_id", "lily", "round", 1)
	logg.Warn("对抗强度告警示例", "adversarial_level", "standard")
	shutdown() // Close 冲刷队列（同步等待发送完成）
	t.Log("✅ Setup 全链路已冲刷（如控制台无 [producer] 错误日志即成功；请到日志服务控制台检索验证）")
}
