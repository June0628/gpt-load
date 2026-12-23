package balance

import (
	"context"
	"encoding/json"
	"fmt"
	"gpt-load/internal/encryption"
	"gpt-load/internal/models"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"gorm.io/datatypes"
)

// BalanceInfo 是 models.BalanceInfo 的别名，便于本包使用
type BalanceInfo = models.BalanceInfo

// BalanceQueryResult 是 models.BalanceQueryResult 的别名，便于本包使用
type BalanceQueryResult = models.BalanceQueryResult

// BalanceService 处理不同平台的余额查询
type BalanceService struct{}

// 包级 httpClient，由 NewBalanceService 设置，供平台处理器使用
var serviceHTTPClient *http.Client

// minimaxRemainsURL MiniMax 订阅余量查询接口地址（测试时可覆盖）
var minimaxRemainsURL = "https://api.minimax.cn/backend/account/token_plan/remains_percent"

// kimiUsageURL Kimi（月之暗面）Admin API 用量聚合接口地址（测试时可覆盖）
var kimiUsageURL = "https://api.moonshot.cn/v1/admin/organizations/usage/completions"

// balanceEncryptionSvc 用于解密分组内加密存储的 Kimi Admin Key（由 NewBalanceService 注入，可为 nil）
var balanceEncryptionSvc encryption.Service

// Kimi 用量查询结果缓存：Kimi 用量为组织级数据，分组内多个 Key 触发查询时共享一次 HTTP 请求
var (
	kimiRemainsCacheMu sync.Mutex
	kimiRemainsCache   = make(map[uint]*kimiRemainsCacheEntry)
)

type kimiRemainsCacheEntry struct {
	info *BalanceInfo
	at   time.Time
}

const (
	kimiSuccessCacheTTL = 5 * time.Minute
	kimiFailureCacheTTL = 1 * time.Minute
)

func getKimiRemainsCache(groupID uint) (*BalanceInfo, bool) {
	kimiRemainsCacheMu.Lock()
	defer kimiRemainsCacheMu.Unlock()
	entry, ok := kimiRemainsCache[groupID]
	if !ok {
		return nil, false
	}
	ttl := kimiSuccessCacheTTL
	if !entry.info.Success {
		ttl = kimiFailureCacheTTL
	}
	if time.Since(entry.at) > ttl {
		delete(kimiRemainsCache, groupID)
		return nil, false
	}
	return entry.info, true
}

func setKimiRemainsCache(groupID uint, info *BalanceInfo) {
	kimiRemainsCacheMu.Lock()
	defer kimiRemainsCacheMu.Unlock()
	kimiRemainsCache[groupID] = &kimiRemainsCacheEntry{info: info, at: time.Now()}
}

// NewBalanceService 创建新的余额查询服务
// 使用自定义 HTTP Client，支持连接池复用和超时设置
// encryptionSvc 用于解密 Kimi Admin Key，可为 nil（此时直接使用数据库中的原始值）
func NewBalanceService(encryptionSvc encryption.Service) *BalanceService {
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 30,
		IdleConnTimeout:     90 * time.Second,
	}
	serviceHTTPClient = &http.Client{
		Timeout:   30 * time.Second,
		Transport: transport,
	}
	balanceEncryptionSvc = encryptionSvc
	return &BalanceService{}
}

// PlatformBalanceHandler 定义平台余额查询处理函数签名
type PlatformBalanceHandler func(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error)

// platformHandlers 注册各平台的余额查询处理器
var platformHandlers = map[string]PlatformBalanceHandler{
	"default":                 handleDefaultBalance,      // 默认处理器（尝试标准 OpenAI 格式）
	"api.openai.com":          handleOpenAIBalance,       // OpenAI（使用真实 host 匹配）
	"api.siliconflow.cn":      handleSiliconFlowBalance,  // 硅基流动（国内站）
	"api.siliconflow.com":     handleSiliconFlowBalance,  // 硅基流动（国际站）
	"api.chatanywhere.org":    handleChatAnywhereBalance, // ChatAnywhere（特殊处理）
	"api.chatanywhere.tech":   handleChatAnywhereBalance, // ChatAnywhere（tech 域名）
	"api.chatanywhere.com.cn": handleChatAnywhereBalance, // ChatAnywhere（国内站）
	"api.deepseek.com":        handleDeepSeekBalance,     // DeepSeek
	"api.moonshot.cn":         handleMoonshotBalance,     // 月之暗面
	"api.baichuan-ai.com":     handleUnsupportedBalance,  // 百川智能（不支持余额查询）
	"api.minimax.chat":        handleUnsupportedBalance,  // MiniMax（不支持余额查询）
	"api.sparkai.com":         handleSparkBalance,        // 讯飞星火
	"api.zhipuai.cn":          handleUnsupportedBalance,  // 智谱 AI（不支持余额查询）
	"dashscope.aliyuncs.com":  handleDashScopeBalance,    // 通义千问
	"api.volcengine.com":      handleVolcEngineBalance,   // 火山引擎
	"aihubmix.com":            handleAihubmixBalance,     // AIHubMix
	"api.aihubmix.com":        handleAihubmixBalance,     // AIHubMix（API 域名）
}

// QueryBalance 查询单个密钥的余额
func (s *BalanceService) QueryBalance(ctx context.Context, group *models.Group, apiKey *models.APIKey) (*BalanceInfo, error) {
	if apiKey == nil {
		return nil, fmt.Errorf("api key is nil")
	}

	// 获取所有上游 URL 并匹配正确的平台处理器
	upstreamURLs, err := getUpstreamURLsFromGroup(group.Upstreams)
	if err != nil {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: fmt.Sprintf("failed to get upstream URL from group: %v", err),
		}, nil
	}

	// 遍历所有上游，优先选择有专用平台处理器的 URL；若均无专用处理器则使用第一个有效 URL 走默认处理器
	var (
		selectedURL  string
		selectedHost string
	)
	for _, u := range upstreamURLs {
		parsedURL, parseErr := url.Parse(u)
		if parseErr != nil {
			continue
		}
		host := parsedURL.Hostname()
		if _, ok := platformHandlers[host]; ok && host != "default" {
			selectedURL = u
			selectedHost = host
			break
		}
		if selectedURL == "" {
			selectedURL = u
			selectedHost = host
		}
	}

	if selectedURL == "" {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "no valid upstream URL found",
		}, nil
	}

	// MiniMax 订阅余量查询：分组开启余量查询且上游为 MiniMax 时，走订阅余量接口
	if selectedHost == "api.minimaxi.com" && group.EnableRemainsQuery {
		return handleMiniMaxRemainsBalance(ctx, selectedURL, apiKey.KeyValue, group.BalanceQueryPath)
	}

	// Kimi（月之暗面）用量余量查询：使用分组配置的 Key 查询组织/订阅级用量（带短时缓存）
	// 企业版：api.moonshot.cn + sk-admin Key；个人版：api.kimi.com / api.kimi.ai + sk-kimi Key
	if isKimiUpstreamHost(selectedHost) && group.EnableRemainsQuery {
		if cached, ok := getKimiRemainsCache(group.ID); ok {
			return cached, nil
		}
		adminKey := group.KimiAdminKey
		if balanceEncryptionSvc != nil && adminKey != "" {
			decrypted, err := balanceEncryptionSvc.Decrypt(adminKey)
			if err != nil {
				return &BalanceInfo{
					Success:      false,
					ErrorMessage: "Kimi Key 解密失败，请在分组设置中重新填写",
				}, nil
			}
			adminKey = decrypted
		}
		// 版本按上游地址区分：优先取个人版上游（api.kimi.com / api.kimi.ai），否则使用已选中的上游
		kimiURL := selectedURL
		for _, u := range upstreamURLs {
			if isKimiCodingUpstreamURL(u) {
				kimiURL = u
				break
			}
		}
		info, err := handleKimiRemainsBalance(ctx, kimiURL, adminKey, group.KimiQuotaTotalTokens)
		if err == nil && info != nil {
			setKimiRemainsCache(group.ID, info)
		}
		return info, err
	}

	// 查找对应的处理器，未匹配到专用处理器时使用默认处理器
	handler, ok := platformHandlers[selectedHost]
	if !ok {
		handler = platformHandlers["default"]
	}

	// 使用对应的处理器查询余额
	customPath := group.BalanceQueryPath
	return handler(ctx, selectedURL, apiKey.KeyValue, customPath)
}

// upstreamDef 表示分组上游配置项
type upstreamDef struct {
	URL    string `json:"url"`
	Weight int    `json:"weight"`
}

// getUpstreamURLsFromGroup 返回所有有效的上游 URL（用于多上游场景）
func getUpstreamURLsFromGroup(upstreams datatypes.JSON) ([]string, error) {
	if len(upstreams) == 0 {
		return nil, fmt.Errorf("no upstreams configured")
	}

	var defs []upstreamDef
	if err := json.Unmarshal(upstreams, &defs); err != nil {
		return nil, fmt.Errorf("failed to unmarshal upstreams: %w", err)
	}

	var urls []string
	for _, def := range defs {
		if def.URL != "" {
			urls = append(urls, def.URL)
		}
	}

	if len(urls) == 0 {
		return nil, fmt.Errorf("no valid upstream URL found")
	}
	return urls, nil
}

// balanceRequest 描述一次余额查询的 HTTP 请求
type balanceRequest struct {
	Method  string
	URL     string
	Headers map[string]string
	// StatusMessages 为特定状态码指定专用的错误信息
	StatusMessages map[int]string
}

// balanceError 构造查询失败的 BalanceInfo
func balanceError(format string, args ...any) *BalanceInfo {
	return &BalanceInfo{
		Success:      false,
		ErrorMessage: fmt.Sprintf(format, args...),
	}
}

// balanceURL 拼接余额查询地址，customPath 为空时使用 defaultPath
func balanceURL(baseURL, customPath, defaultPath string) string {
	path := customPath
	if path == "" {
		path = defaultPath
	}
	return strings.TrimRight(baseURL, "/") + path
}

// bearerJSONHeaders 返回 Bearer 认证的 JSON 请求头
func bearerJSONHeaders(apiKey string) map[string]string {
	return map[string]string{
		"Authorization": "Bearer " + apiKey,
		"Content-Type":  "application/json",
	}
}

// fetchBalance 执行余额查询请求并将响应体解码到 out。
// 返回非 nil 的 *BalanceInfo 表示查询已失败，调用方应直接返回该结果。
func fetchBalance(ctx context.Context, spec balanceRequest, out any) *BalanceInfo {
	method := spec.Method
	if method == "" {
		method = http.MethodGet
	}

	req, err := http.NewRequestWithContext(ctx, method, spec.URL, nil)
	if err != nil {
		return balanceError("failed to create request: %v", err)
	}
	for name, value := range spec.Headers {
		req.Header.Set(name, value)
	}

	resp, err := serviceHTTPClient.Do(req)
	if err != nil {
		return balanceError("request failed: %v", err)
	}
	defer resp.Body.Close()

	if message, ok := spec.StatusMessages[resp.StatusCode]; ok {
		return &BalanceInfo{Success: false, ErrorMessage: message}
	}
	if resp.StatusCode != http.StatusOK {
		return balanceError("HTTP %d", resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return balanceError("failed to parse response: %v", err)
	}

	return nil
}

// handleDefaultBalance 默认余额查询处理器（尝试标准 OpenAI 格式）
func handleDefaultBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	var result map[string]interface{}
	if failure := fetchBalance(ctx, balanceRequest{
		// 如果指定了自定义路径，使用自定义路径
		URL:     balanceURL(baseURL, customPath, "/v1/dashboard/billing/credit_grants"),
		Headers: bearerJSONHeaders(apiKey),
	}, &result); failure != nil {
		return failure, nil
	}

	// 尝试解析标准 OpenAI 格式
	// 当同时存在 total_grants 和 total_used 时，BalanceTotal = total - used（剩余可用）
	var totalGrants, totalUsed float64
	hasTotalGrants := false
	hasTotalUsed := false

	if total, ok := result["total_grants"].(float64); ok {
		totalGrants = total
		hasTotalGrants = true
	}
	if used, ok := result["total_used"].(float64); ok {
		totalUsed = used
		hasTotalUsed = true
	}

	balanceTotal := "N/A"
	balanceUsed := "N/A"

	if hasTotalGrants && hasTotalUsed {
		// 用总额减去已用，得到剩余可用余额
		balanceTotal = fmt.Sprintf("%.2f", totalGrants-totalUsed)
		balanceUsed = fmt.Sprintf("%.2f", totalUsed)
	} else if hasTotalGrants {
		balanceTotal = fmt.Sprintf("%.2f", totalGrants)
	} else if hasTotalUsed {
		balanceUsed = fmt.Sprintf("%.2f", totalUsed)
	}

	// 如果没有 total_grants，但有 remaining 字段，作为剩余值
	if remaining, ok := result["remaining"].(float64); ok && !hasTotalGrants {
		balanceTotal = fmt.Sprintf("%.2f", remaining)
	}

	// 检查是否有 balance 字段（一些平台使用此格式）
	if balance, ok := result["balance"].(float64); ok && !hasTotalGrants {
		balanceTotal = fmt.Sprintf("%.2f", balance)
	}

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: balanceTotal,
		BalanceUsed:  balanceUsed,
		Currency:     "USD",
	}, nil
}

// handleOpenAIBalance OpenAI 余额查询
func handleOpenAIBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	var result struct {
		TotalGranted   float64 `json:"total_granted"`
		TotalUsed      float64 `json:"total_used"`
		TotalAvailable float64 `json:"total_available"`
	}
	if failure := fetchBalance(ctx, balanceRequest{
		URL:     balanceURL(baseURL, customPath, "/v1/dashboard/billing/credit_grants"),
		Headers: bearerJSONHeaders(apiKey),
	}, &result); failure != nil {
		return failure, nil
	}

	balanceTotal := fmt.Sprintf("%.2f", result.TotalGranted)
	balanceUsed := fmt.Sprintf("%.2f", result.TotalUsed)
	if result.TotalAvailable > 0 {
		balanceTotal = fmt.Sprintf("%.2f", result.TotalAvailable)
	}

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: balanceTotal,
		BalanceUsed:  balanceUsed,
		Currency:     "USD",
	}, nil
}

// handleSiliconFlowBalance 硅基流动余额查询
func handleSiliconFlowBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	// 解析响应，字段为字符串类型（硅基流动 API 将数据嵌套在 data 字段中）
	// 注意：API 可能不返回根级别的 success 字段，使用指针以区分"缺失"和"false"
	var result struct {
		Success *bool `json:"success"`
		Data    struct {
			Name          string `json:"name"`
			Email         string `json:"email"`
			Balance       string `json:"balance"`
			ChargeBalance string `json:"chargeBalance"`
			TotalBalance  string `json:"totalBalance"`
			Status        string `json:"status"`
		} `json:"data"`
	}
	if failure := fetchBalance(ctx, balanceRequest{
		URL:            balanceURL(baseURL, customPath, "/v1/user/info"),
		Headers:        bearerJSONHeaders(apiKey),
		StatusMessages: map[int]string{http.StatusUnauthorized: "Key 无效 (401)"},
	}, &result); failure != nil {
		return failure, nil
	}

	// 仅当 API 明确返回 success=false 时才报错，字段缺失时视为成功
	if result.Success != nil && !*result.Success {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "API 返回 success=false",
		}, nil
	}

	// 处理余额值，确保显示正确的格式
	balanceTotal := result.Data.TotalBalance
	if balanceTotal == "" {
		balanceTotal = "0"
	}

	// 状态默认值
	status := result.Data.Status
	if status == "" {
		status = "unknown"
	}

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: balanceTotal,
		BalanceUsed:  "N/A",
		Currency:     "CNY",
		Status:       status,
	}, nil
}

// handleChatAnywhereBalance ChatAnywhere 余额查询（特殊处理）
// baseURL 来自分组 Upstreams 配置，基于该 host 拼接余额查询地址。
func handleChatAnywhereBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	// 使用结构体解析，匹配 ChatAnywhere 余额查询 API 返回的字段
	var result struct {
		AdminKeyID   int     `json:"adminKeyId"`
		APIKey       string  `json:"apiKey"`
		BalanceTotal float64 `json:"balanceTotal"`
		BalanceUsed  float64 `json:"balanceUsed"`
		ID           int     `json:"id"`
		Status       int     `json:"status"`
	}
	// 余额查询统一使用 tech 域名（官方余额接口），与 Python 脚本保持一致
	if failure := fetchBalance(ctx, balanceRequest{
		Method: http.MethodPost,
		URL:    balanceURL("https://api.chatanywhere.tech", customPath, "/v1/query/balance"),
		// 参照 ChatAnywhere 官方余额查询脚本的请求头配置
		Headers: map[string]string{
			"Authorization":                apiKey,
			"accept":                       "application/json, text/plain, */*",
			"accept-language":              "zh-CN,zh;q=0.9,en;q=0.8",
			"access-control-allow-headers": "Authorization,Origin, X-Requested-With, Content-Type, Accept",
			"access-control-allow-methods": "GET,POST",
			"access-control-allow-origin":  "*",
			"cache-control":                "no-cache",
			"content-length":               "0",
			"origin":                       "https://api.chatanywhere.tech",
			"pragma":                       "no-cache",
			"referer":                      "https://api.chatanywhere.tech/",
			"user-agent":                   "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36",
		},
	}, &result); failure != nil {
		return failure, nil
	}

	// 格式化余额字段
	// balanceTotal 是总投放额度，balanceUsed 是已用额度
	// 可用余额 = 总额度 - 已用额度
	availableBalance := result.BalanceTotal - result.BalanceUsed
	if availableBalance < 0 {
		availableBalance = 0
	}
	balanceTotal := fmt.Sprintf("%.2f", availableBalance)
	balanceUsed := fmt.Sprintf("%.2f", result.BalanceUsed)
	status := fmt.Sprintf("%d", result.Status)
	adminKeyID := fmt.Sprintf("%d", result.AdminKeyID)
	id := fmt.Sprintf("%d", result.ID)

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: balanceTotal,
		BalanceUsed:  balanceUsed,
		Status:       status,
		ID:           id,
		AdminKeyID:   adminKeyID,
		Currency:     "USD",
	}, nil
}

// handleDeepSeekBalance DeepSeek 余额查询
func handleDeepSeekBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	// DeepSeek 余额查询 API 返回格式：
	// {
	//   "is_available": boolean,
	//   "balance_infos": [
	//     {
	//       "currency": "CNY" | "USD",
	//       "total_balance": "string",
	//       "granted_balance": "string",
	//       "topped_up_balance": "string"
	//     }
	//   ]
	// }
	var result struct {
		IsAvailable  bool `json:"is_available"`
		BalanceInfos []struct {
			Currency        string `json:"currency"`
			TotalBalance    string `json:"total_balance"`
			GrantedBalance  string `json:"granted_balance"`
			ToppedUpBalance string `json:"topped_up_balance"`
		} `json:"balance_infos"`
	}

	if failure := fetchBalance(ctx, balanceRequest{
		URL:     balanceURL(baseURL, customPath, "/user/balance"),
		Headers: bearerJSONHeaders(apiKey),
	}, &result); failure != nil {
		return failure, nil
	}

	// 如果没有余额信息，返回失败
	if len(result.BalanceInfos) == 0 {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "no balance info returned",
		}, nil
	}

	// 状态：根据 is_available 字段判断账户是否可用
	status := "available"
	if !result.IsAvailable {
		status = "unavailable"
	}

	// DeepSeek 可能返回多种货币（USD + CNY），将所有货币的余额相加
	// 不做货币换算，直接累加数值；货币字段拼接显示
	var totalBalance float64
	currencies := make([]string, 0, len(result.BalanceInfos))
	for _, info := range result.BalanceInfos {
		if total, err := parseBalance(info.TotalBalance); err == nil {
			totalBalance += total
		}
		if info.Currency != "" {
			currencies = append(currencies, info.Currency)
		}
	}

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: fmt.Sprintf("%.2f", totalBalance),
		BalanceUsed:  "N/A",
		Status:       status,
		Currency:     strings.Join(currencies, "+"),
	}, nil
}

// handleMoonshotBalance 月之暗面余额查询
func handleMoonshotBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	var result struct {
		Code int `json:"code"`
		Data struct {
			AvailableBalance float64 `json:"available_balance"`
			VoucherBalance   float64 `json:"voucher_balance"`
			CashBalance      float64 `json:"cash_balance"`
		} `json:"data"`
		SCode  string `json:"scode"`
		Status bool   `json:"status"`
	}

	if failure := fetchBalance(ctx, balanceRequest{
		URL:     balanceURL(baseURL, customPath, "/v1/users/me/balance"),
		Headers: bearerJSONHeaders(apiKey),
	}, &result); failure != nil {
		return failure, nil
	}

	if result.Code != 0 || !result.Status {
		errMsg := fmt.Sprintf("API returned code=%d, scode=%s, status=%t", result.Code, result.SCode, result.Status)
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: errMsg,
		}, nil
	}

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: fmt.Sprintf("%.5f", result.Data.AvailableBalance),
		BalanceUsed:  "N/A",
		Status:       result.SCode,
		Currency:     "CNY",
	}, nil
}

func handleUnsupportedBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	return &BalanceInfo{
		Success:      false,
		ErrorMessage: "当前渠道不支持余额查询",
	}, nil
}

// handleMiniMaxRemainsBalance MiniMax 订阅余量查询
// 当分组上游为 api.minimaxi.com 且开启余量查询时，调用订阅余量接口查询当前周期用量。
// 注意：查询接口固定为 api.minimax.cn 域名（官方后端接口），与分组上游地址无关。
func handleMiniMaxRemainsBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	// MiniMax 余量查询 API 返回格式：
	// {
	//   "model_remains": [
	//     {
	//       "model_name": "general",
	//       "current_interval_used_percent": "8%",
	//       "current_interval_total_percent": "100%",
	//       "current_interval_status": 1,
	//       "end_time": 1796731215319,
	//       "remains_time": 1553506,
	//       "current_weekly_used_percent": "19%",
	//       "current_weekly_total_percent": "100%",
	//       "current_weekly_status": 1,
	//       "weekly_end_time": 1797274352477,
	//       "weekly_remains_time": 544690664
	//     }
	//   ],
	//   "base_resp": { "status_code": 0, "status_msg": "success" }
	// }
	var result struct {
		ModelRemains []struct {
			ModelName                   string `json:"model_name"`
			CurrentIntervalUsedPercent  string `json:"current_interval_used_percent"`
			CurrentIntervalTotalPercent string `json:"current_interval_total_percent"`
			CurrentIntervalStatus       int    `json:"current_interval_status"`
			CurrentWeeklyUsedPercent    string `json:"current_weekly_used_percent"`
			CurrentWeeklyTotalPercent   string `json:"current_weekly_total_percent"`
			CurrentWeeklyStatus         int    `json:"current_weekly_status"`
		} `json:"model_remains"`
		BaseResp struct {
			StatusCode int    `json:"status_code"`
			StatusMsg  string `json:"status_msg"`
		} `json:"base_resp"`
	}

	if failure := fetchBalance(ctx, balanceRequest{
		// 订阅余量查询接口固定在 api.minimax.cn 域名
		URL:     minimaxRemainsURL,
		Headers: bearerJSONHeaders(apiKey),
		StatusMessages: map[int]string{
			http.StatusUnauthorized: "Key 无效或非订阅 Key (401)",
			http.StatusForbidden:    "Key 无订阅余量查询权限 (403)",
		},
	}, &result); failure != nil {
		return failure, nil
	}

	// base_resp 非 0 表示业务失败
	if result.BaseResp.StatusCode != 0 {
		errMsg := result.BaseResp.StatusMsg
		if errMsg == "" {
			errMsg = fmt.Sprintf("status_code=%d", result.BaseResp.StatusCode)
		}
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: fmt.Sprintf("余量查询失败：%s", errMsg),
		}, nil
	}

	if len(result.ModelRemains) == 0 {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "未查询到订阅余量信息（该 Key 可能不是订阅 Key）",
		}, nil
	}

	// 优先取 "general" 通用模型的余量，没有则取第一条
	entry := result.ModelRemains[0]
	for _, m := range result.ModelRemains {
		if m.ModelName == "general" {
			entry = m
			break
		}
	}

	// 5 小时窗口：余量 = 总额度 - 已用
	totalPercent, totalOK := parsePercent(entry.CurrentIntervalTotalPercent)
	usedPercent, usedOK := parsePercent(entry.CurrentIntervalUsedPercent)

	remainingPercent := 100.0
	if totalOK && usedOK {
		remainingPercent = totalPercent - usedPercent
	} else if totalOK {
		remainingPercent = totalPercent
	}
	if remainingPercent < 0 {
		remainingPercent = 0
	}

	balanceUsed := "N/A"
	if usedOK {
		balanceUsed = fmt.Sprintf("%g%%", usedPercent)
	}

	// 周窗口：余量 = 总额度 - 已用
	weeklyTotalPercent, weeklyTotalOK := parsePercent(entry.CurrentWeeklyTotalPercent)
	weeklyUsedPercent, weeklyUsedOK := parsePercent(entry.CurrentWeeklyUsedPercent)
	weeklyBalanceTotal := ""
	weeklyBalanceUsed := ""
	if weeklyTotalOK && weeklyUsedOK {
		weeklyRemaining := weeklyTotalPercent - weeklyUsedPercent
		if weeklyRemaining < 0 {
			weeklyRemaining = 0
		}
		weeklyBalanceTotal = fmt.Sprintf("%g%%", weeklyRemaining)
		weeklyBalanceUsed = fmt.Sprintf("%g%%", weeklyUsedPercent)
	} else if weeklyUsedOK {
		weeklyBalanceUsed = fmt.Sprintf("%g%%", weeklyUsedPercent)
	}

	// 状态：5 小时窗口状态（1 正常、2 已用尽、3 无此限制）
	status := intervalStatusText(entry.CurrentIntervalStatus)

	return &BalanceInfo{
		Success:            true,
		BalanceTotal:       fmt.Sprintf("%g%%", remainingPercent),
		BalanceUsed:        balanceUsed,
		Status:             status,
		WeeklyBalanceTotal: weeklyBalanceTotal,
		WeeklyBalanceUsed:  weeklyBalanceUsed,
	}, nil
}

// intervalStatusText 将 MiniMax 窗口状态码转为可读文本
// 1 正常、2 已用尽、3 无此限制，其他值原样返回
func intervalStatusText(status int) string {
	switch status {
	case 1:
		return "normal"
	case 2:
		return "exhausted"
	case 3:
		return "unlimited"
	default:
		return fmt.Sprintf("status_%d", status)
	}
}

// parsePercent 解析 "8%" 这样的百分比字符串为数字
func parsePercent(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "%")
	if s == "" {
		return 0, false
	}
	var v float64
	if _, err := fmt.Sscanf(s, "%f", &v); err != nil {
		return 0, false
	}
	return v, true
}

// kimiAdminUpstreamHost Kimi 企业版上游主机名（开放平台）
const kimiAdminUpstreamHost = "api.moonshot.cn"

// kimiCodingUpstreamHosts Kimi 个人版（Kimi Code 会员）上游主机名
var kimiCodingUpstreamHosts = []string{"api.kimi.com", "api.kimi.ai"}

// isKimiUpstreamHost 判断上游 host 是否为 Kimi
// 企业版 api.moonshot.cn；个人版 api.kimi.com / api.kimi.ai
func isKimiUpstreamHost(host string) bool {
	return host == kimiAdminUpstreamHost || isKimiCodingUpstreamHost(host)
}

// isKimiCodingUpstreamHost 判断上游 host 是否为 Kimi 个人版（Kimi Code 会员）
func isKimiCodingUpstreamHost(host string) bool {
	for _, h := range kimiCodingUpstreamHosts {
		if strings.EqualFold(host, h) {
			return true
		}
	}
	return false
}

// handleKimiRemainsBalance Kimi（月之暗面）用量余量查询
// 按上游地址区分版本：
//   - 个人版：上游为 api.kimi.com / api.kimi.ai，使用会员 Key 查询订阅额度（5 小时窗口 + 月额度）
//   - 企业版：上游为 api.moonshot.cn，使用 sk-admin-* Key 查询组织用量，结合月度 token 配额计算余量
//
// 文档参考（企业版）：https://platform.kimi.com/docs/admin-api/usage
func handleKimiRemainsBalance(ctx context.Context, baseURL string, key string, quotaTokens int64) (*BalanceInfo, error) {
	if key == "" {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "未配置 Kimi Key（企业版为 sk-admin-* Key，个人版为 Kimi Code 会员 Key）",
		}, nil
	}

	if isKimiCodingUpstreamURL(baseURL) {
		return handleKimiCodingUsage(ctx, key)
	}

	// 企业版：Admin API Key 固定以 sk-admin 开头，其他前缀（如普通推理 Key）提前报错
	if !strings.HasPrefix(key, "sk-admin") {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "企业版 Kimi Key 格式不正确，应以 sk-admin 开头",
		}, nil
	}
	if quotaTokens <= 0 {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "未配置 Kimi 月度总配额（token）",
		}, nil
	}
	return handleKimiAdminUsage(ctx, key, quotaTokens)
}

// isKimiCodingUpstreamURL 判断上游地址的主机名是否为 Kimi 个人版
func isKimiCodingUpstreamURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	return host != "" && isKimiCodingUpstreamHost(host)
}

// handleKimiAdminUsage 企业版：Admin API 用量聚合接口
func handleKimiAdminUsage(ctx context.Context, adminKey string, quotaTokens int64) (*BalanceInfo, error) {
	// 时间窗口：本自然月（Asia/Shanghai）1 号 00:00 至当前时间
	loc, locErr := time.LoadLocation("Asia/Shanghai")
	if locErr != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := time.Now().In(loc)
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)

	var usedTokens int64
	var cursor string
	// 游标分页，最多 20 页（每页 1000 行）防止翻页失控
	for page := 0; page < 20; page++ {
		q := url.Values{}
		q.Set("start", strconv.FormatInt(startOfMonth.UnixMilli(), 10))
		q.Set("end", strconv.FormatInt(now.UnixMilli(), 10))
		q.Set("granularity", "1d")
		q.Set("limit", "1000")
		if cursor != "" {
			q.Set("cursor", cursor)
		}

		var result struct {
			Data []struct {
				PromptTokens     int64 `json:"prompt_tokens"`
				CompletionTokens int64 `json:"completion_tokens"`
				RequestCount     int64 `json:"request_count"`
			} `json:"data"`
			HasMore bool   `json:"has_more"`
			Next    string `json:"next"`
		}
		if failure := fetchBalance(ctx, balanceRequest{
			// Admin API 固定在 api.moonshot.cn 域名
			URL:     kimiUsageURL + "?" + q.Encode(),
			Headers: map[string]string{"Authorization": "Bearer " + adminKey},
			StatusMessages: map[int]string{
				http.StatusUnauthorized:    "Kimi Admin Key 无效 (401)",
				http.StatusForbidden:       "Kimi Admin Key 缺少 billing:read 权限 (403)",
				http.StatusTooManyRequests: "Kimi Admin API 限流，请稍后重试 (429)",
			},
		}, &result); failure != nil {
			return failure, nil
		}

		for _, row := range result.Data {
			// 总 token 数 = 输入 + 输出（cached_tokens 是 prompt 的优惠子集，不再累加）
			usedTokens += row.PromptTokens + row.CompletionTokens
		}

		if !result.HasMore || result.Next == "" {
			break
		}
		cursor = result.Next
	}

	usedPercent := float64(usedTokens) / float64(quotaTokens) * 100
	remainsPercent := 100 - usedPercent
	if remainsPercent < 0 {
		remainsPercent = 0
	}

	status := "normal"
	if usedPercent >= 100 {
		status = "exhausted"
	}

	logrus.WithFields(logrus.Fields{
		"used_tokens": usedTokens,
		"quota":       quotaTokens,
	}).Debug("Kimi remains queried")

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: fmt.Sprintf("%.1f%%", remainsPercent),
		BalanceUsed:  fmt.Sprintf("%.1f%%", usedPercent),
		Status:       status,
	}, nil
}

// kimiCodingUsageURL 个人版 Kimi Code 订阅额度接口地址（测试时可覆盖）
var kimiCodingUsageURL = "https://api.kimi.com/coding/v1/usages"

// kimiRatio 订阅额度接口的已用比例，取值 0–1；接口可能以数字或字符串返回
type kimiRatio float64

// UnmarshalJSON 兼容数字与字符串两种写法
func (r *kimiRatio) UnmarshalJSON(data []byte) error {
	var f float64
	if err := json.Unmarshal(data, &f); err == nil {
		*r = kimiRatio(f)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return err
	}
	*r = kimiRatio(f)
	return nil
}

// kimiCodingUsageEntry 单个额度窗口的用量
type kimiCodingUsageEntry struct {
	UsedRatio *kimiRatio `json:"used_ratio"`
	ResetTime string     `json:"reset_time"`
}

// usedPercent 返回该窗口的已用百分比；比例缺失或不在 0–1 范围内时视为无效
func (e *kimiCodingUsageEntry) usedPercent() (float64, bool) {
	if e == nil || e.UsedRatio == nil {
		return 0, false
	}
	v := float64(*e.UsedRatio)
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return 0, false
	}
	return v * 100, true
}

// kimiCodingUsageResponse 个人版订阅额度接口响应
//
//	{
//	  "usages": {
//	    "limit_5h":          { "used_ratio": 0.3,  "reset_time": "2026-09-11T18:00:00Z" },
//	    "limit_7d":          { "used_ratio": 0.2,  "reset_time": "..." },  // 仅老套餐返回
//	    "limit_month_total": { "used_ratio": 0.4,  "reset_time": "..." },
//	    "limit_month_code":  { "used_ratio": 0.25, "reset_time": "..." }   // 月额度中编程功能占用的部分
//	  },
//	  "boosterWallet": null
//	}
//
// used_ratio 为 0–1 的已用比例。接口无公开文档，结构以官方客户端（MoonshotAI/kimi-code）的解析为准。
// 注意：旧结构（usage / limits[].detail）中的 limit/used/remaining 以「字符串」返回（百分比数值），
// 必须使用兼容数字/字符串的 kimiRatio 类型，否则整个响应解析会失败。
type kimiCodingUsageResponse struct {
	Usages struct {
		Limit5h         *kimiCodingUsageEntry `json:"limit_5h"`
		LimitMonthTotal *kimiCodingUsageEntry `json:"limit_month_total"`
		LimitMonthCode  *kimiCodingUsageEntry `json:"limit_month_code"`
	} `json:"usages"`
	// 旧结构：limits[].detail 以「上限 / 已用 / 剩余」百分比字符串表示 5 小时窗口
	Limits []struct {
		Detail *struct {
			Limit     *kimiRatio `json:"limit"`
			Used      *kimiRatio `json:"used"`
			Remaining *kimiRatio `json:"remaining"`
		} `json:"detail"`
	} `json:"limits"`
	// 旧结构：usage（单数）以「上限 / 已用 / 剩余」百分比字符串表示周（7 天）窗口
	Usage struct {
		Limit     *kimiRatio `json:"limit"`
		Used      *kimiRatio `json:"used"`
		Remaining *kimiRatio `json:"remaining"`
	} `json:"usage"`
}

// handleKimiCodingUsage 个人版：Kimi Code 订阅额度接口
// 月额度展示在余额/已用两列，5 小时窗口展示在周窗口两列；任一用尽时状态为 exhausted。
func handleKimiCodingUsage(ctx context.Context, apiKey string) (*BalanceInfo, error) {
	var raw json.RawMessage
	if failure := fetchBalance(ctx, balanceRequest{
		URL: kimiCodingUsageURL,
		Headers: map[string]string{
			"Authorization": "Bearer " + apiKey,
			"Accept":        "application/json",
		},
		StatusMessages: map[int]string{
			http.StatusUnauthorized:    "Kimi Key 无效 (401)",
			http.StatusForbidden:       "Kimi Key 无用量查询权限 (403)",
			http.StatusTooManyRequests: "Kimi 用量接口限流，请稍后重试 (429)",
		},
	}, &raw); failure != nil {
		return failure, nil
	}

	// 记录原始响应（接口无公开文档，便于核对实际结构）
	logrus.WithField("raw_response", truncateForLog(string(raw), 2000)).Debug("Kimi coding usage response")

	var result kimiCodingUsageResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: fmt.Sprintf("用量响应解析失败：%v。原始响应：%s", err, truncateForLog(string(raw), 300)),
		}, nil
	}

	// 月额度：优先月总额度，缺失时退回月度编程额度
	monthlyUsed, hasMonthly := result.Usages.LimitMonthTotal.usedPercent()
	if !hasMonthly {
		monthlyUsed, hasMonthly = result.Usages.LimitMonthCode.usedPercent()
	}

	// 5 小时窗口：优先 used_ratio，其次旧结构的「上限 / 剩余」（百分比字符串）
	fiveHourUsed, hasFiveHour := result.Usages.Limit5h.usedPercent()
	if !hasFiveHour {
		for _, item := range result.Limits {
			if item.Detail == nil || item.Detail.Limit == nil || item.Detail.Remaining == nil {
				continue
			}
			limit, remaining := float64(*item.Detail.Limit), float64(*item.Detail.Remaining)
			if limit <= 0 || remaining < 0 || remaining > limit {
				continue
			}
			fiveHourUsed, hasFiveHour = (limit-remaining)/limit*100, true
			break
		}
	}

	if !hasMonthly && !hasFiveHour {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "未在额度响应中找到可识别的额度窗口（usages.limit_5h / usages.limit_month_total）。原始响应：" + truncateForLog(string(raw), 500),
		}, nil
	}

	info := &BalanceInfo{Success: true, Status: "normal"}
	if hasMonthly {
		info.BalanceTotal = formatKimiPercent(100 - monthlyUsed)
		info.BalanceUsed = formatKimiPercent(monthlyUsed)
		if monthlyUsed >= 100 {
			info.Status = "exhausted"
		}
	} else {
		info.BalanceTotal = "N/A"
		info.BalanceUsed = "N/A"
	}
	if hasFiveHour {
		info.WeeklyBalanceTotal = formatKimiPercent(100 - fiveHourUsed)
		info.WeeklyBalanceUsed = formatKimiPercent(fiveHourUsed)
		if fiveHourUsed >= 100 {
			info.Status = "exhausted"
		}
	}
	return info, nil
}

// formatKimiPercent 将百分比格式化为一位小数的字符串
func formatKimiPercent(v float64) string {
	return fmt.Sprintf("%.1f%%", v)
}

// truncateForLog 截断过长的字符串用于日志/错误信息展示
func truncateForLog(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "...(truncated)"
}

// handleSparkBalance 讯飞星火余额查询
func handleSparkBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	// 讯飞使用不同的认证方式，这里使用默认处理器
	return handleDefaultBalance(ctx, baseURL, apiKey, customPath)
}

// handleDashScopeBalance 通义千问余额查询
func handleDashScopeBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	var result struct {
		Code string `json:"code"`
		Data struct {
			AvailableCredit string `json:"available_credit"`
			Currency        string `json:"currency"`
		} `json:"data"`
	}

	headers := bearerJSONHeaders(apiKey)
	headers["X-DashScope-SPL"] = "enable"
	if failure := fetchBalance(ctx, balanceRequest{
		URL:     balanceURL(baseURL, customPath, "/api/v1/account/balance"),
		Headers: headers,
	}, &result); failure != nil {
		return failure, nil
	}

	if result.Code != "Success" {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: result.Code,
		}, nil
	}

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: result.Data.AvailableCredit,
		BalanceUsed:  "N/A",
		Currency:     result.Data.Currency,
	}, nil
}

// handleVolcEngineBalance 火山引擎余额查询
func handleVolcEngineBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	// 火山引擎使用复杂的签名认证，使用默认处理器
	return handleDefaultBalance(ctx, baseURL, apiKey, customPath)
}

// handleAihubmixBalance AIHubMix 余额查询
// 使用 /api/user/self 接口查询用户信息和余额
// 文档参考：https://docs.aihubmix.com/llms.txt
func handleAihubmixBalance(ctx context.Context, baseURL string, apiKey string, customPath string) (*BalanceInfo, error) {
	var result struct {
		Success bool `json:"success"`
		Data    struct {
			Quota       int64  `json:"quota"`
			UsedQuota   int64  `json:"used_quota"`
			Username    string `json:"username"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
		Message string `json:"message"`
	}

	if failure := fetchBalance(ctx, balanceRequest{
		URL: balanceURL(baseURL, customPath, "/api/user/self"),
		Headers: map[string]string{
			// AIHubMix 使用 Manage Key 进行认证
			"Authorization": apiKey,
			"Content-Type":  "application/json",
		},
	}, &result); failure != nil {
		return failure, nil
	}

	if !result.Success {
		errMsg := result.Message
		if errMsg == "" {
			errMsg = "API returned success=false"
		}
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: errMsg,
		}, nil
	}

	// AIHubMix 余额公式：quota / 500000
	balanceTotal := fmt.Sprintf("%.4f", float64(result.Data.Quota)/500000.0)
	balanceUsed := fmt.Sprintf("%.4f", float64(result.Data.UsedQuota)/500000.0)

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: balanceTotal,
		BalanceUsed:  balanceUsed,
		Currency:     "USD",
	}, nil
}

// FormatBalanceInfo 将余额信息格式化为单行字符串，便于写入文件和日志
func FormatBalanceInfo(binfo *BalanceInfo) string {
	if binfo == nil || !binfo.Success {
		if binfo != nil {
			return fmt.Sprintf("余额查询失败：%s", binfo.ErrorMessage)
		}
		return "余额查询失败：unknown error"
	}

	parts := []string{
		fmt.Sprintf("余额总量：%s", binfo.BalanceTotal),
		fmt.Sprintf("已用：%s", binfo.BalanceUsed),
	}

	if binfo.Currency != "" {
		parts = append(parts, fmt.Sprintf("货币：%s", binfo.Currency))
	}
	if binfo.Status != "" {
		parts = append(parts, fmt.Sprintf("状态：%s", binfo.Status))
	}
	if binfo.ID != "" {
		parts = append(parts, fmt.Sprintf("ID: %s", binfo.ID))
	}
	if binfo.AdminKeyID != "" {
		parts = append(parts, fmt.Sprintf("AdminKeyID: %s", binfo.AdminKeyID))
	}

	return strings.Join(parts, " | ")
}

// AggregateBalanceInfo 聚合多个余额信息，计算总额
func AggregateBalanceInfo(balanceInfos []*BalanceInfo) *BalanceInfo {
	if len(balanceInfos) == 0 {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: "no balance info to aggregate",
		}
	}

	var totalBalance float64
	var totalUsed float64
	var currency string
	successCount := 0
	failCount := 0
	var errors []string

	for _, binfo := range balanceInfos {
		if binfo == nil || !binfo.Success {
			failCount++
			if binfo != nil && binfo.ErrorMessage != "" {
				errors = append(errors, binfo.ErrorMessage)
			}
			continue
		}

		successCount++
		if currency == "" {
			currency = binfo.Currency
		}

		// 解析余额数值
		if total, err := parseBalance(binfo.BalanceTotal); err == nil {
			if total < 0 {
				total = 0
			}
			totalBalance += total
		}
		if used, err := parseBalance(binfo.BalanceUsed); err == nil {
			if used < 0 {
				used = 0
			}
			totalUsed += used
		}
	}

	if successCount == 0 {
		return &BalanceInfo{
			Success:      false,
			ErrorMessage: fmt.Sprintf("all queries failed: %s", strings.Join(errors, "; ")),
		}
	}

	return &BalanceInfo{
		Success:      true,
		BalanceTotal: fmt.Sprintf("%.2f", totalBalance),
		BalanceUsed:  fmt.Sprintf("%.2f", totalUsed),
		Currency:     currency,
	}
}

// parseBalance 解析余额字符串为浮点数
func parseBalance(s string) (float64, error) {
	if s == "" || s == "N/A" {
		return 0, fmt.Errorf("invalid balance string")
	}
	var result float64
	_, err := fmt.Sscanf(s, "%f", &result)
	return result, err
}

// LogBalanceQueryResult 记录余额查询结果
func LogBalanceQueryResult(apiKey *models.APIKey, balanceInfo *BalanceInfo, groupName string) {
	if balanceInfo == nil {
		return
	}

	fields := logrus.Fields{
		"group":   groupName,
		"key_id":  apiKey.ID,
		"success": balanceInfo.Success,
	}

	if balanceInfo.Success {
		fields["balance_total"] = balanceInfo.BalanceTotal
		fields["balance_used"] = balanceInfo.BalanceUsed
		fields["currency"] = balanceInfo.Currency
		logrus.WithFields(fields).Info("Balance query successful")
	} else {
		fields["error"] = balanceInfo.ErrorMessage
		logrus.WithFields(fields).Warn("Balance query failed")
	}
}
