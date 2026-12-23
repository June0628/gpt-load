package types

// ConfigManager 定义配置管理接口
type ConfigManager interface {
	IsMaster() bool
	GetAuthConfig() AuthConfig
	GetCORSConfig() CORSConfig
	GetPerformanceConfig() PerformanceConfig
	GetLogConfig() LogConfig
	GetDatabaseConfig() DatabaseConfig
	GetEncryptionKey() string
	GetEffectiveServerConfig() ServerConfig
	GetRedisDSN() string
	Validate() error
	DisplayServerConfig()
	ReloadConfig() error
}

// SystemSettings 定义所有系统配置项
type SystemSettings struct {
	// 基础参数
	AppUrl                         string `json:"app_url" default:"http://localhost:3001" name:"config.app_url" category:"config.category.basic" desc:"config.app_url_desc" validate:"required"`
	ProxyKeys                      string `json:"proxy_keys" name:"config.proxy_keys" category:"config.category.basic" desc:"config.proxy_keys_desc" validate:"required"`
	RequestLogRetentionDays        int    `json:"request_log_retention_days" default:"7" name:"config.log_retention_days" category:"config.category.basic" desc:"config.log_retention_days_desc" validate:"required,min=0"`
	RequestLogWriteIntervalMinutes int    `json:"request_log_write_interval_minutes" default:"1" name:"config.log_write_interval" category:"config.category.basic" desc:"config.log_write_interval_desc" validate:"required,min=0"`
	EnableRequestBodyLogging       bool   `json:"enable_request_body_logging" default:"false" name:"config.enable_request_body_logging" category:"config.category.basic" desc:"config.enable_request_body_logging_desc"`
	FeishuWebhookURL               string `json:"feishu_webhook_url" name:"config.feishu_webhook_url" category:"config.category.basic" desc:"config.feishu_webhook_url_desc"`

	// 数据库大小监控配置
	DBSizeMonitorEnabled       bool `json:"db_size_monitor_enabled" default:"false" name:"config.db_size_monitor_enabled" category:"config.category.basic" desc:"config.db_size_monitor_enabled_desc"`
	DBSizeMonitorThresholdGB   int  `json:"db_size_monitor_threshold_gb" default:"10" name:"config.db_size_monitor_threshold_gb" category:"config.category.basic" desc:"config.db_size_monitor_threshold_gb_desc" validate:"min=0"`
	DBSizeMonitorIntervalHours int  `json:"db_size_monitor_interval_hours" default:"6" name:"config.db_size_monitor_interval_hours" category:"config.category.basic" desc:"config.db_size_monitor_interval_hours_desc" validate:"required,min=1"`

	// 日志上传配置
	LogUploadEnabled           bool   `json:"log_upload_enabled" default:"false" name:"config.log_upload_enabled" category:"config.category.log_upload" desc:"config.log_upload_enabled_desc"`
	LogUploadBeforeDelete      bool   `json:"log_upload_before_delete" default:"true" name:"config.log_upload_before_delete" category:"config.category.log_upload" desc:"config.log_upload_before_delete_desc"`
	LogUploadDirectory         string `json:"log_upload_directory" default:"logs" name:"config.log_upload_directory" category:"config.category.log_upload" desc:"config.log_upload_directory_desc"`
	LogUploadFilenamePrefix    string `json:"log_upload_filename_prefix" default:"gpt-load-logs" name:"config.log_upload_filename_prefix" category:"config.category.log_upload" desc:"config.log_upload_filename_prefix_desc"`
	LogUploadProvider          string `json:"log_upload_provider" default:"tencent" name:"config.log_upload_provider" category:"config.category.log_upload" desc:"config.log_upload_provider_desc" validate:"required"`
	LogUploadTencentSecretID   string `json:"log_upload_tencent_secret_id" name:"config.log_upload_tencent_secret_id" category:"config.category.log_upload" desc:"config.log_upload_tencent_secret_id_desc"`
	LogUploadTencentSecretKey  string `json:"log_upload_tencent_secret_key" name:"config.log_upload_tencent_secret_key" category:"config.category.log_upload" desc:"config.log_upload_tencent_secret_key_desc"`
	LogUploadTencentBucket     string `json:"log_upload_tencent_bucket" name:"config.log_upload_tencent_bucket" category:"config.category.log_upload" desc:"config.log_upload_tencent_bucket_desc"`
	LogUploadTencentRegion     string `json:"log_upload_tencent_region" default:"ap-guangzhou" name:"config.log_upload_tencent_region" category:"config.category.log_upload" desc:"config.log_upload_tencent_region_desc"`
	LogUploadWebDAVURL         string `json:"log_upload_webdav_url" name:"config.log_upload_webdav_url" category:"config.category.log_upload" desc:"config.log_upload_webdav_url_desc"`
	LogUploadWebDAVUsername    string `json:"log_upload_webdav_username" name:"config.log_upload_webdav_username" category:"config.category.log_upload" desc:"config.log_upload_webdav_username_desc"`
	LogUploadWebDAVPassword    string `json:"log_upload_webdav_password" name:"config.log_upload_webdav_password" category:"config.category.log_upload" desc:"config.log_upload_webdav_password_desc"`
	LogUploadDeleteAfterManual bool   `json:"log_upload_delete_after_manual" default:"false" name:"config.log_upload_delete_after_manual" category:"config.category.log_upload" desc:"config.log_upload_delete_after_manual_desc"`

	// 请求设置
	RequestTimeout        int    `json:"request_timeout" default:"600" name:"config.request_timeout" category:"config.category.request" desc:"config.request_timeout_desc" validate:"required,min=1"`
	ConnectTimeout        int    `json:"connect_timeout" default:"15" name:"config.connect_timeout" category:"config.category.request" desc:"config.connect_timeout_desc" validate:"required,min=1"`
	IdleConnTimeout       int    `json:"idle_conn_timeout" default:"120" name:"config.idle_conn_timeout" category:"config.category.request" desc:"config.idle_conn_timeout_desc" validate:"required,min=1"`
	ResponseHeaderTimeout int    `json:"response_header_timeout" default:"600" name:"config.response_header_timeout" category:"config.category.request" desc:"config.response_header_timeout_desc" validate:"required,min=1"`
	MaxIdleConns          int    `json:"max_idle_conns" default:"100" name:"config.max_idle_conns" category:"config.category.request" desc:"config.max_idle_conns_desc" validate:"required,min=1"`
	MaxIdleConnsPerHost   int    `json:"max_idle_conns_per_host" default:"50" name:"config.max_idle_conns_per_host" category:"config.category.request" desc:"config.max_idle_conns_per_host_desc" validate:"required,min=1"`
	ProxyURL              string `json:"proxy_url" name:"config.proxy_url" category:"config.category.request" desc:"config.proxy_url_desc"`

	// 密钥配置
	MaxRetries                   int    `json:"max_retries" default:"3" name:"config.max_retries" category:"config.category.key" desc:"config.max_retries_desc" validate:"required,min=0"`
	BlacklistThreshold           int    `json:"blacklist_threshold" default:"3" name:"config.blacklist_threshold" category:"config.category.key" desc:"config.blacklist_threshold_desc" validate:"required,min=0"`
	FailoverStatusCodes          string `json:"failover_status_codes" default:"400-403,405-999" name:"config.failover_status_codes" category:"config.category.key" desc:"config.failover_status_codes_desc"`
	KeyValidationIntervalMinutes int    `json:"key_validation_interval_minutes" default:"60" name:"config.key_validation_interval" category:"config.category.key" desc:"config.key_validation_interval_desc" validate:"required,min=1"`
	KeyValidationConcurrency     int    `json:"key_validation_concurrency" default:"10" name:"config.key_validation_concurrency" category:"config.category.key" desc:"config.key_validation_concurrency_desc" validate:"required,min=1"`
	KeyValidationTimeoutSeconds  int    `json:"key_validation_timeout_seconds" default:"20" name:"config.key_validation_timeout" category:"config.category.key" desc:"config.key_validation_timeout_desc" validate:"required,min=1"`
	// 余额查询独立间隔配置
	BalanceQueryIntervalMinutes int `json:"balance_query_interval_minutes" default:"60" name:"config.balance_query_interval" category:"config.category.key" desc:"config.balance_query_interval_desc" validate:"required,min=1"`
	// 余量查询独立间隔配置（MiniMax 订阅）
	RemainsQueryIntervalMinutes int `json:"remains_query_interval_minutes" default:"60" name:"config.remains_query_interval" category:"config.category.key" desc:"config.remains_query_interval_desc" validate:"required,min=1"`

	// 通知配置
	InvalidKeyCountThreshold int `json:"invalid_key_count_threshold" default:"0" name:"config.invalid_key_count_threshold" category:"config.category.key" desc:"config.invalid_key_count_threshold_desc" validate:"min=0"`

	// 用于缓存
	ProxyKeysMap map[string]struct{} `json:"-"`
}

// ServerConfig 表示服务器配置
type ServerConfig struct {
	Port                    int    `json:"port"`
	Host                    string `json:"host"`
	IsMaster                bool   `json:"is_master"`
	ReadTimeout             int    `json:"read_timeout"`
	WriteTimeout            int    `json:"write_timeout"`
	IdleTimeout             int    `json:"idle_timeout"`
	GracefulShutdownTimeout int    `json:"graceful_shutdown_timeout"`
}

// AuthConfig 表示认证配置
type AuthConfig struct {
	Key string `json:"key"`
}

// CORSConfig 表示 CORS 配置
type CORSConfig struct {
	Enabled          bool     `json:"enabled"`
	AllowedOrigins   []string `json:"allowed_origins"`
	AllowedMethods   []string `json:"allowed_methods"`
	AllowedHeaders   []string `json:"allowed_headers"`
	AllowCredentials bool     `json:"allow_credentials"`
}

// PerformanceConfig 表示性能配置
type PerformanceConfig struct {
	MaxConcurrentRequests int `json:"max_concurrent_requests"`
}

// LogConfig 表示日志配置
type LogConfig struct {
	Level      string `json:"level"`
	Format     string `json:"format"`
	EnableFile bool   `json:"enable_file"`
	FilePath   string `json:"file_path"`
}

// LogUploadConfig 表示外部存储的日志上传配置
type LogUploadConfig struct {
	// 通用设置
	EnableAutoUpload     bool   `json:"enable_auto_upload"`
	UploadBeforeDelete   bool   `json:"upload_before_delete"`
	UploadDirectory      string `json:"upload_directory"`
	UploadFilenamePrefix string `json:"upload_filename_prefix"`

	// 腾讯 COS 设置
	TencentSecretID  string `json:"tencent_secret_id"`
	TencentSecretKey string `json:"tencent_secret_key"`
	TencentCOSBucket string `json:"tencent_cos_bucket"`
	TencentCOSRegion string `json:"tencent_cos_region"`

	// WebDAV 设置
	WebDAVURL      string `json:"webdav_url"`
	WebDAVUsername string `json:"webdav_username"`
	WebDAVPassword string `json:"webdav_password"`
}

// DatabaseConfig 表示数据库配置
type DatabaseConfig struct {
	DSN string `json:"dsn"`
}

type RetryError struct {
	StatusCode         int    `json:"status_code"`
	ErrorMessage       string `json:"error_message"`
	ParsedErrorMessage string `json:"-"`
	KeyValue           string `json:"key_value"`
	Attempt            int    `json:"attempt"`
	UpstreamAddr       string `json:"-"`
}
