package db

import (
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// V1_9_0_AddRemainsQuery 添加订阅/用量余量查询（MiniMax + Kimi）相关字段
// 1. groups.enable_remains_query：余量查询开关
// 2. groups.kimi_admin_key / kimi_quota_total_tokens：Kimi Admin Key（加密）与月度 token 配额
// 3. api_keys.balance_weekly_total / balance_weekly_used：MiniMax 订阅周窗口余量
// 4. balance_histories.balance_weekly_total / balance_weekly_used：历史快照的周窗口余量
func V1_9_0_AddRemainsQuery(db *gorm.DB) error {
	dialect := db.Dialector.Name()

	// groups 表：余量查询开关
	if !columnExists(db, dialect, "groups", "enable_remains_query") {
		if err := db.Exec("ALTER TABLE groups ADD COLUMN enable_remains_query TINYINT(1) DEFAULT 0").Error; err != nil {
			return err
		}
		logrus.Info("Added column: groups.enable_remains_query")
	} else {
		logrus.Info("Column groups.enable_remains_query already exists, skipping")
	}

	// groups 表：Kimi（月之暗面）用量余量查询字段
	if !columnExists(db, dialect, "groups", "kimi_admin_key") {
		if err := db.Exec("ALTER TABLE groups ADD COLUMN kimi_admin_key TEXT DEFAULT ''").Error; err != nil {
			return err
		}
		logrus.Info("Added column: groups.kimi_admin_key")
	} else {
		logrus.Info("Column groups.kimi_admin_key already exists, skipping")
	}

	if !columnExists(db, dialect, "groups", "kimi_quota_total_tokens") {
		columnType := "BIGINT DEFAULT 0"
		if dialect != "mysql" {
			columnType = "INTEGER DEFAULT 0"
		}
		if err := db.Exec("ALTER TABLE groups ADD COLUMN kimi_quota_total_tokens " + columnType).Error; err != nil {
			return err
		}
		logrus.Info("Added column: groups.kimi_quota_total_tokens")
	} else {
		logrus.Info("Column groups.kimi_quota_total_tokens already exists, skipping")
	}

	// api_keys / balance_histories 表：周窗口余量字段
	for _, tableName := range []string{"api_keys", "balance_histories"} {
		for _, column := range []string{"balance_weekly_total", "balance_weekly_used"} {
			if !columnExists(db, dialect, tableName, column) {
				columnType := "TEXT DEFAULT ''"
				if dialect == "mysql" {
					columnType = "VARCHAR(100) DEFAULT ''"
				}
				if err := db.Exec("ALTER TABLE " + tableName + " ADD COLUMN " + column + " " + columnType).Error; err != nil {
					return err
				}
				logrus.Infof("Added column %s.%s", tableName, column)
			} else {
				logrus.Infof("Column %s.%s already exists, skipping", tableName, column)
			}
		}
	}

	logrus.Info("Migration v1.9.0 completed: Remains query columns added")
	return nil
}
