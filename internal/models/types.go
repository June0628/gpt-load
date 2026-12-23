package models

import (
	"encoding/json"
	"gpt-load/internal/failover"
	"gpt-load/internal/types"
	"net/url"
	"strings"
	"time"

	"gorm.io/datatypes"
)

// BalanceInfo 存储 API 密钥的余额信息
type BalanceInfo struct {
	Success      bool   `json:"success"`
	BalanceTotal string `json:"balance_total,omitempty"` // 余额总量（MiniMax 订阅为 5 小时窗口余量，如 "92%"）
	BalanceUsed  string `json:"balance_used,omitempty"`  // 已用余额（MiniMax 订阅为 5 小时窗口已用，如 "8%"）
	Currency     string `json:"currency,omitempty"`      // 货币单位
	Status       string `json:"status,omitempty"`        // 账户状态
	ID           string `json:"id,omitempty"`            // 账户/密钥 ID
	AdminKeyID   string `json:"admin_key_id,omitempty"`  // 管理密钥 ID（特定平台）
	ErrorMessage string `json:"error_message,omitempty"` // 错误信息
	RawData      string `json:"raw_data,omitempty"`      // 原始响应数据（用于调试）
	// 周窗口余量（仅 MiniMax 订阅）
	WeeklyBalanceTotal string `json:"weekly_balance_total,omitempty"` // 周窗口余量，如 "81%"
	WeeklyBalanceUsed  string `json:"weekly_balance_used,omitempty"`  // 周窗口已用，如 "19%"
}

// BalanceQueryResult 存储单个密钥的余额查询结果
type BalanceQueryResult struct {
	APIKey      *APIKey      `json:"api_key"`
	BalanceInfo *BalanceInfo `json:"balance_info"`
}

// Key 状态常量
const (
	KeyStatusActive  = "active"
	KeyStatusInvalid = "invalid"
)

// SystemSetting 对应 system_settings 表
type SystemSetting struct {
	ID           uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	SettingKey   string    `gorm:"type:varchar(255);not null;unique" json:"setting_key"`
	SettingValue string    `gorm:"type:text;not null" json:"setting_value"`
	Description  string    `gorm:"type:varchar(512)" json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// GroupConfig 存储特定于分组的配置
type GroupConfig struct {
	RequestTimeout               *int    `json:"request_timeout,omitempty"`
	IdleConnTimeout              *int    `json:"idle_conn_timeout,omitempty"`
	ConnectTimeout               *int    `json:"connect_timeout,omitempty"`
	MaxIdleConns                 *int    `json:"max_idle_conns,omitempty"`
	MaxIdleConnsPerHost          *int    `json:"max_idle_conns_per_host,omitempty"`
	ResponseHeaderTimeout        *int    `json:"response_header_timeout,omitempty"`
	ProxyURL                     *string `json:"proxy_url,omitempty"`
	MaxRetries                   *int    `json:"max_retries,omitempty"`
	BlacklistThreshold           *int    `json:"blacklist_threshold,omitempty"`
	FailoverStatusCodes          *string `json:"failover_status_codes,omitempty"`
	KeyValidationIntervalMinutes *int    `json:"key_validation_interval_minutes,omitempty"` // 密钥验证和余额查询的间隔时间（分钟）
	KeyValidationConcurrency     *int    `json:"key_validation_concurrency,omitempty"`
	KeyValidationTimeoutSeconds  *int    `json:"key_validation_timeout_seconds,omitempty"`
	EnableRequestBodyLogging     *bool   `json:"enable_request_body_logging,omitempty"`
	// 通知配置
	InvalidKeyCountThreshold *int `json:"invalid_key_count_threshold,omitempty"` // 无效密钥数量阈值，超过此数量时发送通知
	// 余额查询配置
	EnableBalanceQuery          *bool `json:"enable_balance_query,omitempty"`           // 是否启用余额查询
	BalanceQueryIntervalMinutes *int  `json:"balance_query_interval_minutes,omitempty"` // 余额查询间隔（分钟），覆盖全局配置
	// 余量查询配置（MiniMax 订阅）
	RemainsQueryIntervalMinutes *int `json:"remains_query_interval_minutes,omitempty"` // 余量查询间隔（分钟），覆盖全局配置
}

// HeaderRule 定义头部操作的单条规则
type HeaderRule struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Action string `json:"action"` // "set" 或 "remove"
}

// GroupSubGroup 聚合分组和子分组的关联表
type GroupSubGroup struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	GroupID    uint      `gorm:"not null;uniqueIndex:idx_group_sub" json:"group_id"`
	SubGroupID uint      `gorm:"not null;uniqueIndex:idx_group_sub" json:"sub_group_id"`
	Weight     int       `gorm:"default:0" json:"weight"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	// 轻量级关联 - 仅存储必要信息以提高性能
	SubGroupName string `gorm:"-" json:"sub_group_name,omitempty"`
}

// SubGroupInfo 用于 API 响应的子分组信息
type SubGroupInfo struct {
	Group       Group `json:"group"`
	Weight      int   `json:"weight"`
	TotalKeys   int64 `json:"total_keys"`
	ActiveKeys  int64 `json:"active_keys"`
	InvalidKeys int64 `json:"invalid_keys"`
}

// ParentAggregateGroupInfo 用于 API 响应的父聚合分组信息
type ParentAggregateGroupInfo struct {
	GroupID     uint   `json:"group_id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Weight      int    `json:"weight"`
}

// Group 对应 groups 表
type Group struct {
	ID                 uint                 `gorm:"primaryKey;autoIncrement" json:"id"`
	EffectiveConfig    types.SystemSettings `gorm:"-" json:"effective_config,omitempty"`
	Name               string               `gorm:"type:varchar(255);not null;unique" json:"name"`
	Endpoint           string               `gorm:"-" json:"endpoint"`
	DisplayName        string               `gorm:"type:varchar(255)" json:"display_name"`
	ProxyKeys          string               `gorm:"type:text" json:"proxy_keys"`
	Description        string               `gorm:"type:varchar(512)" json:"description"`
	GroupType          string               `gorm:"type:varchar(50);default:'standard'" json:"group_type"`
	Upstreams          datatypes.JSON       `gorm:"type:json;not null" json:"upstreams"`
	ValidationEndpoint string               `gorm:"type:varchar(255)" json:"validation_endpoint"`
	ChannelType        string               `gorm:"type:varchar(50);not null" json:"channel_type"`
	EnableBalanceQuery bool                 `gorm:"default:false" json:"enable_balance_query"`
	EnableRemainsQuery bool                 `gorm:"default:false" json:"enable_remains_query"`
	// Kimi（月之暗面）用量余量查询配置（Admin Key 加密存储，不直接返回）
	KimiAdminKey         string            `gorm:"type:text" json:"-"`
	KimiQuotaTotalTokens int64             `gorm:"default:0" json:"kimi_quota_total_tokens"` // 月度总配额（token），余量 = 配额 - 已用
	AggregateBalance     bool              `gorm:"default:false" json:"aggregate_balance"`
	BalanceQueryPath     string            `gorm:"type:varchar(500)" json:"balance_query_path"`
	Sort                 int               `gorm:"default:0" json:"sort"`
	TestModel            string            `gorm:"type:varchar(255);not null" json:"test_model"`
	ParamOverrides       datatypes.JSONMap `gorm:"type:json" json:"param_overrides"`
	Config               datatypes.JSONMap `gorm:"type:json" json:"config"`
	HeaderRules          datatypes.JSON    `gorm:"type:json" json:"header_rules"`
	ModelRedirectRules   datatypes.JSONMap `gorm:"type:json" json:"model_redirect_rules"`
	ModelRedirectStrict  bool              `gorm:"default:false" json:"model_redirect_strict"`
	KeyNeverExpires      bool              `gorm:"default:false" json:"key_never_expires"`
	DailyRequestLimit    int               `gorm:"default:0" json:"daily_request_limit"`
	APIKeys              []APIKey          `gorm:"foreignKey:GroupID" json:"api_keys"`
	SubGroups            []GroupSubGroup   `gorm:"-" json:"sub_groups,omitempty"`
	LastValidatedAt      *time.Time        `gorm:"column:last_validated_at" json:"last_validated_at"`
	LastBalanceQueriedAt *time.Time        `gorm:"column:last_balance_queried_at" json:"last_balance_queried_at"`
	CreatedAt            time.Time         `gorm:"column:created_at" json:"created_at"`
	UpdatedAt            time.Time         `gorm:"column:updated_at" json:"updated_at"`

	// 用于缓存
	ProxyKeysMap              map[string]struct{}        `gorm:"-" json:"-"`
	HeaderRuleList            []HeaderRule               `gorm:"-" json:"-"`
	ModelRedirectMap          map[string]string          `gorm:"-" json:"-"`
	FailoverStatusCodeMatcher failover.StatusCodeMatcher `gorm:"-" json:"-"`
}

// ShouldQueryBalance 判断是否应该查询余额
// 同时检查上游 URL 是否有效
func (g *Group) ShouldQueryBalance() bool {
	if !g.EnableBalanceQuery {
		return false
	}
	// 检查是否有有效的上游 URL
	if len(g.Upstreams) == 0 {
		return false
	}
	var defs []struct {
		URL    string `json:"url"`
		Weight int    `json:"weight"`
	}
	if err := json.Unmarshal(g.Upstreams, &defs); err != nil {
		return false
	}
	for _, def := range defs {
		if def.URL != "" {
			return true
		}
	}
	return false
}

// miniMaxUpstreamHost MiniMax 上游主机名
const miniMaxUpstreamHost = "api.minimaxi.com"

// isMiniMaxUpstreamURL 判断上游地址的主机名是否为 MiniMax（api.minimaxi.com）
// 仅做主机名精确匹配，避免路径中包含同样字符串的其他域名被误判
func isMiniMaxUpstreamURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	return host != "" && strings.EqualFold(host, miniMaxUpstreamHost)
}

// HasMiniMaxUpstream 判断分组上游是否包含 MiniMax（api.minimaxi.com）
func (g *Group) HasMiniMaxUpstream() bool {
	if len(g.Upstreams) == 0 {
		return false
	}
	var defs []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(g.Upstreams, &defs); err != nil {
		return false
	}
	for _, def := range defs {
		if def.URL == "" {
			continue
		}
		if isMiniMaxUpstreamURL(def.URL) {
			return true
		}
	}
	return false
}

// Kimi 上游主机名：企业版 api.moonshot.cn，个人版 api.kimi.com / api.kimi.ai
var kimiUpstreamHosts = []string{"api.moonshot.cn", "api.kimi.com", "api.kimi.ai"}

// isKimiUpstreamURL 判断上游地址的主机名是否为 Kimi（仅做主机名精确匹配）
func isKimiUpstreamURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	if host == "" {
		return false
	}
	for _, h := range kimiUpstreamHosts {
		if strings.EqualFold(host, h) {
			return true
		}
	}
	return false
}

// HasKimiUpstream 判断分组上游是否包含 Kimi/月之暗面
// 企业版：api.moonshot.cn（sk-admin Key）；个人版：api.kimi.com / api.kimi.ai（会员 Key）
func (g *Group) HasKimiUpstream() bool {
	if len(g.Upstreams) == 0 {
		return false
	}
	var defs []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(g.Upstreams, &defs); err != nil {
		return false
	}
	for _, def := range defs {
		if def.URL != "" && isKimiUpstreamURL(def.URL) {
			return true
		}
	}
	return false
}

// ShouldQueryRemains 判断是否应该查询订阅余量
// 仅对启用余量查询且上游为 MiniMax（api.minimaxi.com）或 Kimi 的分组生效
func (g *Group) ShouldQueryRemains() bool {
	if !g.EnableRemainsQuery {
		return false
	}
	return g.HasMiniMaxUpstream() || g.HasKimiUpstream()
}

// APIKey 对应 api_keys 表
type APIKey struct {
	ID           uint       `gorm:"primaryKey;autoIncrement;index:idx_api_keys_group_last_used_id,priority:3" json:"id"`
	KeyValue     string     `gorm:"type:text;not null" json:"key_value"`
	KeyHash      string     `gorm:"type:varchar(128);index" json:"key_hash"`
	GroupID      uint       `gorm:"not null;index;index:idx_api_keys_group_last_used_id,priority:1" json:"group_id"`
	Status       string     `gorm:"type:varchar(50);not null;default:'active';index" json:"status"`
	Notes        string     `gorm:"type:varchar(255);default:''" json:"notes"`
	RequestCount int64      `gorm:"not null;default:0" json:"request_count"`
	FailureCount int64      `gorm:"not null;default:0" json:"failure_count"`
	LastUsedAt   *time.Time `gorm:"index:idx_api_keys_group_last_used_id,priority:2" json:"last_used_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	// 余额信息字段
	BalanceTotal  string `gorm:"type:varchar(100);default:''" json:"balance_total"`
	BalanceUsed   string `gorm:"type:varchar(100);default:''" json:"balance_used"`
	BalanceStatus string `gorm:"type:varchar(100);default:''" json:"balance_status"`
	// 周窗口余量字段（仅 MiniMax 订阅余量查询使用）
	BalanceWeeklyTotal string `gorm:"type:varchar(100);default:''" json:"balance_weekly_total"` // 周窗口余量，如 "81%"
	BalanceWeeklyUsed  string `gorm:"type:varchar(100);default:''" json:"balance_weekly_used"`  // 周窗口已用，如 "19%"
}

// 请求类型常量
const (
	RequestTypeRetry = "retry"
	RequestTypeFinal = "final"
)

// RequestLog 对应 request_logs 表
type RequestLog struct {
	ID              string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	Timestamp       time.Time `gorm:"not null;index" json:"timestamp"`
	GroupID         uint      `gorm:"not null;index" json:"group_id"`
	GroupName       string    `gorm:"type:varchar(255);index" json:"group_name"`
	ParentGroupID   uint      `gorm:"index" json:"parent_group_id"`
	ParentGroupName string    `gorm:"type:varchar(255);index" json:"parent_group_name"`
	KeyValue        string    `gorm:"type:text" json:"key_value"`
	KeyHash         string    `gorm:"type:varchar(128);index" json:"key_hash"`
	Model           string    `gorm:"type:varchar(255);index" json:"model"`
	IsSuccess       bool      `gorm:"not null" json:"is_success"`
	SourceIP        string    `gorm:"type:varchar(64)" json:"source_ip"`
	StatusCode      int       `gorm:"not null" json:"status_code"`
	RequestPath     string    `gorm:"type:varchar(500)" json:"request_path"`
	Duration        int64     `gorm:"column:duration_ms;not null" json:"duration_ms"`
	ErrorMessage    string    `gorm:"type:text" json:"error_message"`
	UserAgent       string    `gorm:"type:varchar(512)" json:"user_agent"`
	RequestType     string    `gorm:"type:varchar(20);not null;default:'final';index" json:"request_type"`
	UpstreamAddr    string    `gorm:"type:varchar(500)" json:"upstream_addr"`
	IsStream        bool      `gorm:"not null" json:"is_stream"`
	RequestBody     string    `gorm:"type:mediumtext" json:"request_body"`
	AgentFiles      string    `gorm:"type:longtext" json:"-"`
	ToolCalls       string    `gorm:"type:longtext" json:"-"`
	ResponseBody    string    `gorm:"type:longtext" json:"-"`
}

// StatCard 用于仪表盘的单个统计卡片数据
type StatCard struct {
	Value         float64 `json:"value"`
	SubValue      int64   `json:"sub_value,omitempty"`
	SubValueTip   string  `json:"sub_value_tip,omitempty"`
	Trend         float64 `json:"trend"`
	TrendIsGrowth bool    `json:"trend_is_growth"`
}

// SecurityWarning 用于安全警告信息
type SecurityWarning struct {
	Type       string `json:"type"`       // 警告类型：auth_key, encryption_key 等
	Message    string `json:"message"`    // 警告信息
	Severity   string `json:"severity"`   // 严重程度：low, medium, high
	Suggestion string `json:"suggestion"` // 建议解决方案
}

// DashboardStatsResponse 用于仪表盘基础统计的 API 响应
type DashboardStatsResponse struct {
	KeyCount         StatCard          `json:"key_count"`
	RPM              StatCard          `json:"rpm"`
	RequestCount     StatCard          `json:"request_count"`
	ErrorRate        StatCard          `json:"error_rate"`
	SecurityWarnings []SecurityWarning `json:"security_warnings"`
}

// ChartDataset 用于图表的数据集
type ChartDataset struct {
	Label string  `json:"label"`
	Data  []int64 `json:"data"`
	Color string  `json:"color"`
}

// ChartData 用于图表的 API 响应
type ChartData struct {
	Labels   []string       `json:"labels"`
	Datasets []ChartDataset `json:"datasets"`
}

// GroupHourlyStat 对应 group_hourly_stats 表，用于存储每个分组每小时的请求统计
type GroupHourlyStat struct {
	ID           uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Time         time.Time `gorm:"not null;uniqueIndex:idx_group_time" json:"time"` // 整点时间
	GroupID      uint      `gorm:"not null;uniqueIndex:idx_group_time" json:"group_id"`
	SuccessCount int64     `gorm:"not null;default:0" json:"success_count"`
	FailureCount int64     `gorm:"not null;default:0" json:"failure_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// KeyDailyRequest 对应 key_daily_requests 表，用于存储密钥每日请求计数
type KeyDailyRequest struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	KeyID     uint      `gorm:"not null;uniqueIndex:idx_key_daily_date" json:"key_id"`
	Date      time.Time `gorm:"type:date;not null;uniqueIndex:idx_key_daily_date" json:"date"` // 日期（不含时间）
	Count     int64     `gorm:"not null;default:0" json:"count"`                               // 当日请求次数
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BalanceHistory 对应 balance_histories 表，记录每次余额查询的历史快照
type BalanceHistory struct {
	ID           uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	GroupID      uint   `gorm:"not null;index:idx_balance_history_group_id" json:"group_id"`
	GroupName    string `gorm:"type:varchar(255);index:idx_balance_history_group_name" json:"group_name"`
	KeyID        uint   `gorm:"not null;index:idx_balance_history_key_id" json:"key_id"`
	KeyHash      string `gorm:"type:varchar(128);index" json:"key_hash"`
	BalanceTotal string `gorm:"type:varchar(100)" json:"balance_total"`
	BalanceUsed  string `gorm:"type:varchar(100)" json:"balance_used"`
	Currency     string `gorm:"type:varchar(20)" json:"currency"`
	Status       string `gorm:"type:varchar(100)" json:"status"`
	// 周窗口余量（仅 MiniMax 订阅）
	BalanceWeeklyTotal string    `gorm:"type:varchar(100);default:''" json:"balance_weekly_total"`
	BalanceWeeklyUsed  string    `gorm:"type:varchar(100);default:''" json:"balance_weekly_used"`
	QueriedAt          time.Time `gorm:"not null;index:idx_balance_history_queried_at" json:"queried_at"`
	CreatedAt          time.Time `json:"created_at"`
}
