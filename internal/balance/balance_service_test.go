package balance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newTestServer 构造模拟 MiniMax 余量接口的测试服务器，并校验请求路径与认证头
func newTestServer(t *testing.T, respBody string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/backend/account/token_plan/remains_percent" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer test-subscription-key" {
			t.Errorf("unexpected authorization header: %s", auth)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(respBody))
	}))
	t.Cleanup(server.Close)
	return server
}

// withRemainsURL 临时覆盖余量接口地址并初始化 httpClient
func withRemainsURL(t *testing.T, serverURL string) {
	t.Helper()
	NewBalanceService()
	original := minimaxRemainsURL
	minimaxRemainsURL = serverURL + "/backend/account/token_plan/remains_percent"
	t.Cleanup(func() { minimaxRemainsURL = original })
}

func TestHandleMiniMaxRemainsBalance_Success(t *testing.T) {
	server := newTestServer(t, `{
		"model_remains": [
			{
				"model_name": "general",
				"current_interval_used_percent": "8%",
				"current_interval_total_percent": "100%",
				"current_interval_status": 1,
				"end_time": 1796731215319,
				"remains_time": 1553506,
				"current_weekly_used_percent": "19%",
				"current_weekly_total_percent": "100%",
				"current_weekly_status": 1,
				"weekly_end_time": 1797274352477,
				"weekly_remains_time": 544690664
			}
		],
		"base_resp": {
			"status_code": 0,
			"status_msg": "success"
		}
	}`)
	withRemainsURL(t, server.URL)

	info, err := handleMiniMaxRemainsBalance(context.Background(), "https://api.minimaxi.com", "test-subscription-key", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	if info.BalanceTotal != "92%" {
		t.Errorf("expected balance total 92%%, got %s", info.BalanceTotal)
	}
	if info.BalanceUsed != "8%" {
		t.Errorf("expected balance used 8%%, got %s", info.BalanceUsed)
	}
	if info.Status != "normal" {
		t.Errorf("expected status normal, got %s", info.Status)
	}
	// 周窗口：100% - 19% = 81% 余量，已用 19%
	if info.WeeklyBalanceTotal != "81%" {
		t.Errorf("expected weekly balance total 81%%, got %s", info.WeeklyBalanceTotal)
	}
	if info.WeeklyBalanceUsed != "19%" {
		t.Errorf("expected weekly balance used 19%%, got %s", info.WeeklyBalanceUsed)
	}
}

func TestHandleMiniMaxRemainsBalance_ExhaustedStatus(t *testing.T) {
	server := newTestServer(t, `{
		"model_remains": [
			{
				"model_name": "general",
				"current_interval_used_percent": "100%",
				"current_interval_total_percent": "100%",
				"current_interval_status": 2,
				"current_weekly_used_percent": "55%",
				"current_weekly_total_percent": "100%",
				"current_weekly_status": 1
			}
		],
		"base_resp": { "status_code": 0, "status_msg": "success" }
	}`)
	withRemainsURL(t, server.URL)

	info, err := handleMiniMaxRemainsBalance(context.Background(), "https://api.minimaxi.com", "test-subscription-key", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	if info.BalanceTotal != "0%" {
		t.Errorf("expected balance total 0%%, got %s", info.BalanceTotal)
	}
	if info.Status != "exhausted" {
		t.Errorf("expected status exhausted, got %s", info.Status)
	}
	if info.WeeklyBalanceTotal != "45%" {
		t.Errorf("expected weekly balance total 45%%, got %s", info.WeeklyBalanceTotal)
	}
}

func TestHandleMiniMaxRemainsBalance_PrefersGeneralModel(t *testing.T) {
	server := newTestServer(t, `{
		"model_remains": [
			{
				"model_name": "other",
				"current_interval_used_percent": "50%",
				"current_interval_total_percent": "100%",
				"current_interval_status": 1
			},
			{
				"model_name": "general",
				"current_interval_used_percent": "10%",
				"current_interval_total_percent": "100%",
				"current_interval_status": 1
			}
		],
		"base_resp": { "status_code": 0, "status_msg": "success" }
	}`)
	withRemainsURL(t, server.URL)

	info, err := handleMiniMaxRemainsBalance(context.Background(), "https://api.minimaxi.com", "test-subscription-key", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	// 应优先使用 general 模型的余量（100% - 10% = 90%）
	if info.BalanceTotal != "90%" {
		t.Errorf("expected balance total 90%%, got %s", info.BalanceTotal)
	}
}

func TestHandleMiniMaxRemainsBalance_BaseRespError(t *testing.T) {
	server := newTestServer(t, `{
		"model_remains": [],
		"base_resp": { "status_code": 1004, "status_msg": "Authentication error" }
	}`)
	withRemainsURL(t, server.URL)

	info, err := handleMiniMaxRemainsBalance(context.Background(), "https://api.minimaxi.com", "test-subscription-key", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Success {
		t.Fatal("expected failure, got success")
	}
	if info.ErrorMessage == "" {
		t.Error("expected error message to be set")
	}
}

func TestHandleMiniMaxRemainsBalance_EmptyModelRemains(t *testing.T) {
	server := newTestServer(t, `{
		"model_remains": [],
		"base_resp": { "status_code": 0, "status_msg": "success" }
	}`)
	withRemainsURL(t, server.URL)

	info, err := handleMiniMaxRemainsBalance(context.Background(), "https://api.minimaxi.com", "test-subscription-key", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Success {
		t.Fatal("expected failure for empty model_remains, got success")
	}
}

func TestParsePercent(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"8%", 8, true},
		{"8.5%", 8.5, true},
		{"100%", 100, true},
		{"", 0, false},
		{"N/A", 0, false},
		{"abc", 0, false},
	}
	for _, c := range cases {
		got, ok := parsePercent(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("parsePercent(%q) = (%v, %v), want (%v, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}
