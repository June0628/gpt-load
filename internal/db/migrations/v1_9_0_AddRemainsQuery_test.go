package db

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// TestV1_9_0_AddRemainsQuery 验证 v1.9.0 迁移能为旧表补充订阅余量查询相关列
func TestV1_9_0_AddRemainsQuery(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}

	// 创建不含余量查询相关列的旧版表
	creates := []string{
		`CREATE TABLE groups (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			upstreams TEXT NOT NULL,
			channel_type TEXT NOT NULL,
			enable_balance_query TINYINT(1) DEFAULT 0,
			aggregate_balance TINYINT(1) DEFAULT 0,
			balance_query_path TEXT DEFAULT '',
			sort INTEGER DEFAULT 0,
			test_model TEXT NOT NULL,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE api_keys (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			key_value TEXT NOT NULL,
			group_id INTEGER NOT NULL,
			balance_total TEXT DEFAULT '',
			balance_used TEXT DEFAULT '',
			balance_status TEXT DEFAULT ''
		)`,
		`CREATE TABLE balance_histories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			group_id INTEGER NOT NULL,
			key_id INTEGER NOT NULL,
			balance_total TEXT,
			balance_used TEXT,
			queried_at DATETIME
		)`,
	}
	for _, stmt := range creates {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("failed to create table: %v", err)
		}
	}

	if err := V1_9_0_AddRemainsQuery(db); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	expected := []struct {
		table  string
		column string
	}{
		{"groups", "enable_remains_query"},
		{"groups", "kimi_admin_key"},
		{"groups", "kimi_quota_total_tokens"},
		{"api_keys", "balance_weekly_total"},
		{"api_keys", "balance_weekly_used"},
		{"balance_histories", "balance_weekly_total"},
		{"balance_histories", "balance_weekly_used"},
	}
	for _, e := range expected {
		if !columnExists(db, db.Dialector.Name(), e.table, e.column) {
			t.Errorf("column %s.%s was not added", e.table, e.column)
		}
	}

	// 重复执行迁移不应报错（幂等）
	if err := V1_9_0_AddRemainsQuery(db); err != nil {
		t.Fatalf("re-running migration failed: %v", err)
	}
}
