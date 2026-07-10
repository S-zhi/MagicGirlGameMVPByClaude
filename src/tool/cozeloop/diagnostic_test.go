package cozeloop

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/coze-dev/cozeloop-go"
	"github.com/joho/godotenv"
)

// TestCozeLoop_ManualSpanDiagnostic 只向 CozeLoop 上报一个最小手动 span，
// 不触发任何 LLM 调用（零 API 费用），用于隔离「span 上报 400」故障：
//   - 若此处 Flush 也报 400 → 问题在 SDK / 配置（base_url / workspace / token）
//   - 若此处成功、只有 Eino handler 的 span 失败 → 问题在 handler 的 span 格式
//
// 需要 .env 配置 COZELOOP_*，且显式 RUN_COZELOOP_DIAG=1 才执行。
func TestCozeLoop_ManualSpanDiagnostic(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(thisFile), "..", "..", "..") // src/tool/cozeloop -> 项目根
	_ = godotenv.Load(filepath.Join(root, ".env"))

	if os.Getenv(EnvAPIToken) == "" || os.Getenv(EnvWorkspaceID) == "" {
		t.Skipf("未配置 %s / %s，跳过", EnvAPIToken, EnvWorkspaceID)
	}
	if os.Getenv("RUN_COZELOOP_DIAG") != "1" {
		t.Skip("需显式 RUN_COZELOOP_DIAG=1 才执行（仅上报 CozeLoop，无 LLM 费用）")
	}

	ctx := context.Background()
	client, err := cozeloop.NewClient(
		cozeloop.WithAPIToken(os.Getenv(EnvAPIToken)),
		cozeloop.WithWorkspaceID(os.Getenv(EnvWorkspaceID)),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close(ctx)

	// 最小合法 span：模拟一次 LLM 调用的标准字段
	sctx, span := client.StartSpan(ctx, "diagnostic_probe", "model")
	span.SetTags(sctx, map[string]interface{}{
		"input":         "诊断探针：你好",
		"output":        "诊断探针：收到",
		"input_tokens":  3,
		"output_tokens": 3,
		"model":         "deepseek-chat",
	})
	span.Finish(sctx)

	t.Logf("已提交手动 span，trace_id=%s span_id=%s，开始 Flush…", span.GetTraceID(), span.GetSpanID())
	client.Flush(ctx) // 强制同步上报；若失败会在日志打印 remote error
	t.Log("Flush 完成。若上方无 [cozeloop] Error 日志，说明手动 span 上报成功。")
}
