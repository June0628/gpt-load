// 通用 API 响应结构
export interface ApiResponse<T> {
  code: number;
  message: string;
  data: T;
}

// 密钥状态
export type KeyStatus = "active" | "invalid" | undefined;

// 分组类型
export type GroupType = "standard" | "aggregate";

// 渠道类型
export type ChannelType = "openai" | "openai-response" | "gemini" | "anthropic";

// 数据模型定义
export interface APIKey {
  id: number;
  group_id: number;
  key_value: string;
  notes?: string;
  status: KeyStatus;
  request_count: number;
  failure_count: number;
  last_used_at?: string;
  created_at: string;
  updated_at: string;
}

export interface UpstreamInfo {
  url: string;
  weight: number;
}

export interface HeaderRule {
  key: string;
  value: string;
  action: "set" | "remove";
}

// 子分组配置（创建/更新时使用）
export interface SubGroupConfig {
  group_id: number;
  weight: number;
}

// 子分组信息（展示时使用）
export interface SubGroupInfo {
  group: Group;
  weight: number;
  total_keys: number;
  active_keys: number;
  invalid_keys: number;
}

// 父聚合分组信息（展示时使用）
export interface ParentAggregateGroup {
  group_id: number;
  name: string;
  display_name: string;
  weight: number;
}

// 余额查询配置
export interface BalanceQueryConfig {
  enabled: boolean;
  aggregate_balance: boolean; // 是否汇总所有密钥的余额
}

// 订阅余量查询配置（仅 MiniMax 上游可用）
export interface RemainsQueryConfig {
  enabled: boolean;
}

// 单个密钥的余额信息
export interface KeyBalanceInfo {
  key_id: number;
  key_value_masked: string;
  balance_total: string;
  balance_used: string;
  currency: string;
  status: string;
  id: string;
  admin_key_id: string;
  success: boolean;
  error_message: string;
}

// 分组余额汇总信息
export interface GroupBalanceInfo {
  total_keys: number;
  success_count: number;
  fail_count: number;
  total_balance: string;
  total_used: string;
  currency: string;
  last_updated_at?: string;
  key_details?: KeyBalanceInfo[];
  // 周窗口平均余量（仅 MiniMax 余量分组）
  weekly_total?: string;
  weekly_used?: string;
}

// 余额查询历史记录
export interface BalanceHistory {
  id: number;
  group_id: number;
  group_name: string;
  key_id: number;
  key_hash: string;
  balance_total: string;
  balance_used: string;
  currency: string;
  status: string;
  // 周窗口余量（仅 MiniMax 订阅）
  balance_weekly_total?: string;
  balance_weekly_used?: string;
  queried_at: string;
  created_at: string;
}

export interface Group {
  id?: number;
  name: string;
  display_name: string;
  description: string;
  sort: number;
  test_model: string;
  channel_type: ChannelType;
  upstreams: UpstreamInfo[];
  validation_endpoint: string;
  config: Record<string, unknown>;
  api_keys?: APIKey[];
  endpoint?: string;
  param_overrides: Record<string, unknown>;
  model_redirect_rules: Record<string, string>;
  model_redirect_strict: boolean;
  header_rules?: HeaderRule[];
  proxy_keys: string;
  group_type?: GroupType;
  sub_groups?: SubGroupInfo[]; // 子分组列表（仅聚合分组）
  sub_group_ids?: number[]; // 子分组 ID 列表
  balance_query_config?: BalanceQueryConfig; // 余额查询配置
  remains_query_config?: RemainsQueryConfig; // 订阅余量查询配置（仅 MiniMax 上游）
  // Kimi（月之暗面）用量余量查询配置
  kimi_admin_key_set?: boolean; // 是否已配置 Kimi Admin Key
  kimi_admin_key_masked?: string; // 脱敏后的 Kimi Admin Key
  kimi_quota_total_tokens?: number; // Kimi 月度总配额（token）
  balance_info?: GroupBalanceInfo; // 余额汇总信息
  key_never_expires?: boolean; // 密钥永不失效
  daily_request_limit?: number; // 每日请求限制（按次计算）
  created_at?: string;
  updated_at?: string;
}

export interface GroupConfigOption {
  key: string;
  name: string;
  description: string;
  default_value: string | number;
}

// GroupStatsResponse defines the complete statistics for a group.
export interface GroupStatsResponse {
  key_stats: KeyStats;
  stats_24_hour: RequestStats;
  stats_7_day: RequestStats;
  stats_30_day: RequestStats;
}

// KeyStats defines the statistics for API keys in a group.
export interface KeyStats {
  total_keys: number;
  active_keys: number;
  invalid_keys: number;
}

// RequestStats defines the statistics for requests over a period.
export interface RequestStats {
  total_requests: number;
  failed_requests: number;
  failure_rate: number;
}

export type TaskType = "KEY_VALIDATION" | "KEY_IMPORT" | "KEY_DELETE";

export interface KeyValidationResult {
  invalid_keys: number;
  total_keys: number;
  valid_keys: number;
}

export interface KeyImportResult {
  added_count: number;
  ignored_count: number;
}

export interface KeyDeleteResult {
  deleted_count: number;
  ignored_count: number;
}

export interface TaskInfo {
  task_type: TaskType;
  is_running: boolean;
  group_name?: string;
  processed?: number;
  total?: number;
  started_at?: string;
  finished_at?: string;
  result?: KeyValidationResult | KeyImportResult | KeyDeleteResult;
  error?: string;
}

// Based on backend response
export interface RequestLog {
  id: string;
  timestamp: string;
  group_id: number;
  key_id: number;
  is_success: boolean;
  source_ip: string;
  status_code: number;
  request_path: string;
  duration_ms: number;
  error_message: string;
  user_agent: string;
  request_type: "retry" | "final";
  group_name?: string;
  parent_group_name?: string;
  key_value?: string;
  model: string;
  upstream_addr: string;
  is_stream: boolean;
  request_body?: string;
}

export interface Pagination {
  page: number;
  page_size: number;
  total_items: number;
  total_pages: number;
}

export interface LogsResponse {
  items: RequestLog[];
  pagination: Pagination;
}

export interface LogFilter {
  page?: number;
  page_size?: number;
  group_name?: string;
  parent_group_name?: string;
  key_value?: string;
  model?: string;
  is_success?: boolean | null;
  status_code?: number | null;
  source_ip?: string;
  error_contains?: string;
  start_time?: string | null;
  end_time?: string | null;
  request_type?: "retry" | "final";
}

export interface DashboardStats {
  total_requests: number;
  success_requests: number;
  success_rate: number;
  group_stats: GroupRequestStat[];
}

export interface GroupRequestStat {
  display_name: string;
  request_count: number;
}

// 仪表盘统计卡片数据
export interface StatCard {
  value: number;
  sub_value?: number;
  sub_value_tip?: string;
  trend: number;
  trend_is_growth: boolean;
}

// 安全警告信息
export interface SecurityWarning {
  type: string; // 警告类型：auth_key, encryption_key 等
  message: string; // 警告信息
  severity: string; // 严重程度：low, medium, high
  suggestion: string; // 建议解决方案
}

// 仪表盘基础统计响应
export interface DashboardStatsResponse {
  key_count: StatCard;
  rpm: StatCard;
  request_count: StatCard;
  error_rate: StatCard;
  security_warnings: SecurityWarning[];
}

// 图表数据集
export interface ChartDataset {
  label: string;
  data: number[];
  color: string;
}

// 图表数据
export interface ChartData {
  labels: string[];
  datasets: ChartDataset[];
}
