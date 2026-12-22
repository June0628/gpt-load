package db

import (
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// V1_9_0_AddRemainsQuery 添加订阅余量查询（MiniMax）相关字段
// 1. groups.enable_remains_query：余量查询开关
// 2. api_keys.balance_weekly_total / balance_weekly_used：MiniMax 订阅周窗口余量
// 3. balance_histories.balance_weekly_total / balance_weekly_used：历史快照的周窗口余量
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
