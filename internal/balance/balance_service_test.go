package balance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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
	NewBalanceService(nil)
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

// newKimiUsageServer 构造模拟 Kimi Admin API 用量聚合接口的测试服务器
// pages 为每次请求依次返回的响应体（用于测试游标分页）
func newKimiUsageServer(t *testing.T, pages ...string) *httptest.Server {
	t.Helper()
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/admin/organizations/usage/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); !strings.HasPrefix(auth, "Bearer sk-") {
			t.Errorf("unexpected authorization header: %s", auth)
		}
		if q := r.URL.Query().Get("granularity"); q != "1d" {
			t.Errorf("unexpected granularity: %s", q)
		}
		if callCount >= len(pages) {
			t.Fatalf("unexpected extra request #%d", callCount+1)
		}
		body := pages[callCount]
		callCount++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

// newKimiCodingUsageServer 构造模拟 Kimi 个人版（Kimi Code）用量接口的测试服务器
func newKimiCodingUsageServer(t *testing.T, respBody string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/coding/v1/usages" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); !strings.HasPrefix(auth, "Bearer ") {
			t.Errorf("unexpected authorization header: %s", auth)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(respBody))
	}))
	t.Cleanup(server.Close)
	return server
}

// withKimiURL 临时覆盖 Kimi 企业版（Admin API）用量接口地址
func withKimiURL(t *testing.T, serverURL string) {
	t.Helper()
	NewBalanceService(nil)
	original := kimiUsageURL
	kimiUsageURL = serverURL + "/v1/admin/organizations/usage/completions"
	t.Cleanup(func() { kimiUsageURL = original })
}

// withKimiCodingURL 临时覆盖 Kimi 个人版（Kimi Code）用量接口地址
func withKimiCodingURL(t *testing.T, serverURL string) {
	t.Helper()
	NewBalanceService(nil)
	original := kimiCodingUsageURL
	kimiCodingUsageURL = serverURL + "/coding/v1/usages"
	t.Cleanup(func() { kimiCodingUsageURL = original })
}

func TestHandleKimiRemainsBalance_Success(t *testing.T) {
	server := newKimiUsageServer(t, `{
		"data": [
			{ "bucket_time": "2026-12-01T00:00:00Z", "model_id": "k2", "project_id": "p1", "key": "k1", "prompt_tokens": 6000000, "completion_tokens": 400000, "request_count": 100 },
			{ "bucket_time": "2026-12-02T00:00:00Z", "model_id": "k2", "project_id": "p1", "key": "k1", "prompt_tokens": 3000000, "completion_tokens": 100000, "request_count": 50 }
		],
		"has_more": false,
		"next": null
	}`)
	withKimiURL(t, server.URL)

	// 配额 10,000,000，已用 9,500,000（6,400,000 + 3,100,000）→ 已用 95%，余量 5%
	info, err := handleKimiRemainsBalance(context.Background(), "https://api.moonshot.cn", "sk-admin-test", 10000000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	if info.BalanceUsed != "95.0%" {
		t.Errorf("expected used 95.0%%, got %s", info.BalanceUsed)
	}
	if info.BalanceTotal != "5.0%" {
		t.Errorf("expected remains 5.0%%, got %s", info.BalanceTotal)
	}
	if info.Status != "normal" {
		t.Errorf("expected status normal, got %s", info.Status)
	}
}

func TestHandleKimiRemainsBalance_Pagination(t *testing.T) {
	server := newKimiUsageServer(t,
		`{
			"data": [ { "prompt_tokens": 500000, "completion_tokens": 50000 } ],
			"has_more": true,
			"next": "cursor-2"
		}`,
		`{
			"data": [ { "prompt_tokens": 500000, "completion_tokens": 50000 } ],
			"has_more": false,
			"next": null
		}`,
	)
	withKimiURL(t, server.URL)

	// 两页合计 1,100,000 token，配额 1,000,000 → 已用 110%，余量 0%（exhausted）
	info, err := handleKimiRemainsBalance(context.Background(), "https://api.moonshot.cn", "sk-admin-test", 1000000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	if info.BalanceUsed != "110.0%" {
		t.Errorf("expected used 110.0%%, got %s", info.BalanceUsed)
	}
	if info.BalanceTotal != "0.0%" {
		t.Errorf("expected remains 0.0%%, got %s", info.BalanceTotal)
	}
	if info.Status != "exhausted" {
		t.Errorf("expected status exhausted, got %s", info.Status)
	}
}

func TestHandleKimiRemainsBalance_MissingConfig(t *testing.T) {
	NewBalanceService(nil)

	if info, _ := handleKimiRemainsBalance(context.Background(), "https://api.moonshot.cn", "", 1000); info.Success {
		t.Error("expected failure when admin key is empty")
	}
	if info, _ := handleKimiRemainsBalance(context.Background(), "https://api.moonshot.cn", "sk-admin-test", 0); info.Success {
		t.Error("expected failure when quota is not configured")
	}
}

func TestHandleKimiRemainsBalance_Routing(t *testing.T) {
	NewBalanceService(nil)

	// 个人版上游：不要求月度配额，也不限制 Key 前缀（会员 Key 前缀无官方说明）
	server := newKimiCodingUsageServer(t, `{"usages":{"limit_month_total":{"used_ratio":0.25}}}`)
	withKimiCodingURL(t, server.URL)
	info, err := handleKimiRemainsBalance(context.Background(), "https://api.kimi.com", "kimi-membership-key", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success for coding upstream, got error: %s", info.ErrorMessage)
	}
	if info.BalanceUsed != "25.0%" || info.BalanceTotal != "75.0%" {
		t.Errorf("unexpected result: used=%s remains=%s", info.BalanceUsed, info.BalanceTotal)
	}
	info, _ = handleKimiRemainsBalance(context.Background(), "https://api.kimi.ai", "kimi-membership-key", 0)
	if !info.Success {
		t.Errorf("expected api.kimi.ai to be routed to coding endpoint, got error: %s", info.ErrorMessage)
	}

	// 企业版上游：非 sk-admin 前缀的 Key 提前报错
	if info, _ := handleKimiRemainsBalance(context.Background(), "https://api.moonshot.cn", "sk-regular-inference-key", 1000); info.Success {
		t.Error("expected failure for non-admin key prefix on admin upstream")
	}
}

func TestHandleKimiCodingUsage_OfficialResponse(t *testing.T) {
	// 官方客户端测试样本：5 小时 30%、月总额度 40%
	server := newKimiCodingUsageServer(t, `{
		"goods_version": 2,
		"usages": {
			"limit_5h":          { "used_ratio": 0.3,  "reset_time": "2026-09-11T18:00:00Z" },
			"limit_month_total": { "used_ratio": 0.4,  "reset_time": "2026-10-01T00:00:00Z" },
			"limit_month_code":  { "used_ratio": 0.25, "reset_time": "2026-10-01T00:00:00Z" }
		},
		"boosterWallet": null
	}`)
	withKimiCodingURL(t, server.URL)

	info, err := handleKimiRemainsBalance(context.Background(), "https://api.kimi.com", "kimi-membership-key", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	// 月额度取 limit_month_total（40%），而不是占比更小的 limit_month_code（25%）或 5 小时窗口（30%）
	if info.BalanceUsed != "40.0%" || info.BalanceTotal != "60.0%" {
		t.Errorf("monthly mapping: used=%s remains=%s", info.BalanceUsed, info.BalanceTotal)
	}
	if info.WeeklyBalanceUsed != "30.0%" || info.WeeklyBalanceTotal != "70.0%" {
		t.Errorf("5h mapping: used=%s remains=%s", info.WeeklyBalanceUsed, info.WeeklyBalanceTotal)
	}
	if info.Status != "normal" {
		t.Errorf("expected status normal, got %s", info.Status)
	}
}

func TestHandleKimiCodingUsage_Windows(t *testing.T) {
	NewBalanceService(nil)

	cases := []struct {
		name        string
		body        string
		wantTotal   string
		wantUsed    string
		want5hTotal string
		want5hUsed  string
		wantStatus  string
	}{
		{
			name:        "5-hour window exhausted marks status exhausted",
			body:        `{"usages":{"limit_5h":{"used_ratio":1},"limit_month_total":{"used_ratio":0.2}}}`,
			wantTotal:   "80.0%",
			wantUsed:    "20.0%",
			want5hTotal: "0.0%",
			want5hUsed:  "100.0%",
			wantStatus:  "exhausted",
		},
		{
			name:        "monthly exhausted",
			body:        `{"usages":{"limit_5h":{"used_ratio":0.1},"limit_month_total":{"used_ratio":1}}}`,
			wantTotal:   "0.0%",
			wantUsed:    "100.0%",
			want5hTotal: "90.0%",
			want5hUsed:  "10.0%",
			wantStatus:  "exhausted",
		},
		{
			name:       "falls back to monthly code share when monthly total is missing",
			body:       `{"usages":{"limit_month_code":{"used_ratio":"0.5"}}}`,
			wantTotal:  "50.0%",
			wantUsed:   "50.0%",
			wantStatus: "normal",
		},
		{
			name:        "ratio outside 0-1 is ignored",
			body:        `{"usages":{"limit_month_total":{"used_ratio":40},"limit_5h":{"used_ratio":0.2}}}`,
			wantTotal:   "N/A",
			wantUsed:    "N/A",
			want5hTotal: "80.0%",
			want5hUsed:  "20.0%",
			wantStatus:  "normal",
		},
		{
			name:        "legacy counted limits detail is used for the 5-hour window",
			body:        `{"limits":[{"type":"context_length","limit":{"unit":"tokens","value":262144},"usage":null},{"type":"five_hour","detail":{"limit":200,"remaining":50}}]}`,
			wantTotal:   "N/A",
			wantUsed:    "N/A",
			want5hTotal: "25.0%",
			want5hUsed:  "75.0%",
			wantStatus:  "normal",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := newKimiCodingUsageServer(t, c.body)
			withKimiCodingURL(t, server.URL)
			info, _ := handleKimiRemainsBalance(context.Background(), "https://api.kimi.com", "kimi-membership-key", 0)
			if !info.Success {
				t.Fatalf("expected success, got error: %s", info.ErrorMessage)
			}
			if info.BalanceTotal != c.wantTotal || info.BalanceUsed != c.wantUsed {
				t.Errorf("monthly: used=%s remains=%s, want %s / %s", info.BalanceUsed, info.BalanceTotal, c.wantUsed, c.wantTotal)
			}
			if info.WeeklyBalanceTotal != c.want5hTotal || info.WeeklyBalanceUsed != c.want5hUsed {
				t.Errorf("5h: used=%s remains=%s, want %s / %s", info.WeeklyBalanceUsed, info.WeeklyBalanceTotal, c.want5hUsed, c.want5hTotal)
			}
			if info.Status != c.wantStatus {
				t.Errorf("status = %s, want %s", info.Status, c.wantStatus)
			}
		})
	}
}

func TestHandleKimiCodingUsage_UnrecognizedResponse(t *testing.T) {
	NewBalanceService(nil)

	server := newKimiCodingUsageServer(t, `{"foo": "bar"}`)
	withKimiCodingURL(t, server.URL)
	info, _ := handleKimiRemainsBalance(context.Background(), "https://api.kimi.com", "kimi-membership-key", 0)
	if info.Success {
		t.Fatal("expected failure for unrecognized response")
	}
	if !strings.Contains(info.ErrorMessage, `{"foo": "bar"}`) {
		t.Errorf("expected raw response in error, got: %s", info.ErrorMessage)
	}
}

func TestHandleKimiCodingUsage_RealResponse(t *testing.T) {
	// 真实接口响应样本（2026-12-23 抓取）：
	// 新结构 usages（used_ratio 比例）+ 旧结构 limits[]/usage（百分比字符串）。
	// 回归验证：旧结构字段为字符串，解析失败会导致整个响应 unmarshal 报错。
	NewBalanceService(nil)
	server := newKimiCodingUsageServer(t, `{
		"usage": { "limit": "100", "used": "19", "remaining": "81", "resetTime": "2026-12-24T06:40:19.318071Z" },
		"limits": [
			{ "window": { "duration": 300, "timeUnit": "TIME_UNIT_MINUTE" }, "detail": { "limit": "100", "used": "6", "remaining": "94", "resetTime": "2026-12-23T04:40:19.318071Z" } }
		],
		"booster_wallet": { "id": "xxx", "status": "STATUS_DISABLED" },
		"usages": {
			"limit_5h":          { "used_ratio": 0.0621, "reset_time": "2026-12-23T04:40:18Z" },
			"limit_7d":          { "used_ratio": 0.1942, "reset_time": "2026-12-24T06:40:19Z" },
			"limit_month_total": { "used_ratio": 0.1921, "reset_time": "2027-01-14T06:40:19Z" },
			"limit_month_code":  { "used_ratio": 0.1297, "reset_time": "2027-01-14T06:40:19Z" }
		}
	}`)
	withKimiCodingURL(t, server.URL)

	info, err := handleKimiRemainsBalance(context.Background(), "https://api.kimi.com", "sk-kimi-sample-key", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	// 月额度取 limit_month_total（19.21%）
	if info.BalanceUsed != "19.2%" || info.BalanceTotal != "80.8%" {
		t.Errorf("monthly: used=%s remains=%s, want 19.2%% / 80.8%%", info.BalanceUsed, info.BalanceTotal)
	}
	// 5 小时窗口取 limit_5h（6.21%）
	if info.WeeklyBalanceUsed != "6.2%" || info.WeeklyBalanceTotal != "93.8%" {
		t.Errorf("5h: used=%s remains=%s, want 6.2%% / 93.8%%", info.WeeklyBalanceUsed, info.WeeklyBalanceTotal)
	}
	if info.Status != "normal" {
		t.Errorf("status = %s, want normal", info.Status)
	}
}

func TestHandleKimiCodingUsage_LegacyLimitsOnly(t *testing.T) {
	// 仅旧结构（limits[].detail 百分比字符串）可用时的 5 小时窗口回退解析
	NewBalanceService(nil)
	server := newKimiCodingUsageServer(t, `{
		"limits": [
			{ "window": { "duration": 300, "timeUnit": "TIME_UNIT_MINUTE" }, "detail": { "limit": "100", "used": "6", "remaining": "94", "resetTime": "2026-12-23T04:40:19Z" } }
		]
	}`)
	withKimiCodingURL(t, server.URL)

	info, err := handleKimiRemainsBalance(context.Background(), "https://api.kimi.com", "sk-kimi-sample-key", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Success {
		t.Fatalf("expected success, got error: %s", info.ErrorMessage)
	}
	// (100-94)/100 = 6%
	if info.WeeklyBalanceUsed != "6.0%" || info.WeeklyBalanceTotal != "94.0%" {
		t.Errorf("legacy 5h: used=%s remains=%s, want 6.0%% / 94.0%%", info.WeeklyBalanceUsed, info.WeeklyBalanceTotal)
	}
	if info.BalanceTotal != "N/A" || info.BalanceUsed != "N/A" {
		t.Errorf("monthly should be N/A, got %s / %s", info.BalanceTotal, info.BalanceUsed)
	}
}

func TestHandleKimiRemainsBalance_Unauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","code":"invalid_api_key","message":"bad key"}}`))
	}))
	defer server.Close()
	withKimiURL(t, server.URL)

	info, err := handleKimiRemainsBalance(context.Background(), "https://api.moonshot.cn", "sk-admin-bad", 1000000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Success {
		t.Fatal("expected failure on 401")
	}
}
