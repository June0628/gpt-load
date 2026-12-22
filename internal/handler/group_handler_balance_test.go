package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"gpt-load/internal/models"
)

func newAggregateTestContext(t *testing.T) *gin.Context {
	t.Helper()
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("GET", "/groups", nil)
	return ctx
}

func TestAggregateGroupBalance_RemainsAverages(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.APIKey{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	keys := []models.APIKey{
		{KeyValue: "k1", KeyHash: "h1", GroupID: 1, Status: models.KeyStatusActive, BalanceTotal: "90%", BalanceUsed: "10%", BalanceWeeklyTotal: "80%", BalanceWeeklyUsed: "20%"},
		{KeyValue: "k2", KeyHash: "h2", GroupID: 1, Status: models.KeyStatusActive, BalanceTotal: "70%", BalanceUsed: "30%", BalanceWeeklyTotal: "60%", BalanceWeeklyUsed: "40%"},
		// 未查询出结果的密钥计入失败数
		{KeyValue: "k3", KeyHash: "h3", GroupID: 1, Status: models.KeyStatusActive},
		// 非活跃密钥不参与聚合
		{KeyValue: "k4", KeyHash: "h4", GroupID: 1, Status: models.KeyStatusInvalid, BalanceTotal: "10%", BalanceUsed: "90%"},
	}
	if err := db.Create(&keys).Error; err != nil {
		t.Fatalf("failed to create keys: %v", err)
	}

	s := &Server{DB: db}
	group := &models.Group{
		ID:                 1,
		GroupType:          "standard",
		EnableRemainsQuery: true,
		Upstreams:          datatypes.JSON([]byte(`[{"url":"https://api.minimaxi.com/v1","weight":1}]`)),
	}

	info := s.aggregateGroupBalance(newAggregateTestContext(t), group)
	if info == nil {
		t.Fatal("expected balance info, got nil")
	}
	if info.TotalKeys != 3 || info.SuccessCount != 2 || info.FailCount != 1 {
		t.Errorf("counts = %d/%d/%d, want 3/2/1", info.TotalKeys, info.SuccessCount, info.FailCount)
	}
	if info.TotalBalance != "80.0%" {
		t.Errorf("total_balance = %s, want 80.0%%", info.TotalBalance)
	}
	if info.TotalUsed != "20.0%" {
		t.Errorf("total_used = %s, want 20.0%%", info.TotalUsed)
	}
	if info.WeeklyTotal != "70.0%" {
		t.Errorf("weekly_total = %s, want 70.0%%", info.WeeklyTotal)
	}
	if info.WeeklyUsed != "30.0%" {
		t.Errorf("weekly_used = %s, want 30.0%%", info.WeeklyUsed)
	}
}

// 周余量与周已用的有效样本数不同时，应分别按各自样本数求平均
func TestAggregateGroupBalance_WeeklyAveragesUseOwnCounts(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.APIKey{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	keys := []models.APIKey{
		{KeyValue: "k1", KeyHash: "h1", GroupID: 1, Status: models.KeyStatusActive, BalanceTotal: "90%", BalanceUsed: "10%", BalanceWeeklyTotal: "80%", BalanceWeeklyUsed: "20%"},
		{KeyValue: "k2", KeyHash: "h2", GroupID: 1, Status: models.KeyStatusActive, BalanceTotal: "70%", BalanceUsed: "30%", BalanceWeeklyTotal: "60%"},
	}
	if err := db.Create(&keys).Error; err != nil {
		t.Fatalf("failed to create keys: %v", err)
	}

	s := &Server{DB: db}
	group := &models.Group{
		ID:                 1,
		GroupType:          "standard",
		EnableRemainsQuery: true,
		Upstreams:          datatypes.JSON([]byte(`[{"url":"https://api.minimaxi.com/v1","weight":1}]`)),
	}

	info := s.aggregateGroupBalance(newAggregateTestContext(t), group)
	if info == nil {
		t.Fatal("expected balance info, got nil")
	}
	if info.WeeklyTotal != "70.0%" {
		t.Errorf("weekly_total = %s, want 70.0%%", info.WeeklyTotal)
	}
	if info.WeeklyUsed != "20.0%" {
		t.Errorf("weekly_used = %s, want 20.0%%", info.WeeklyUsed)
	}
}

func TestAggregateGroupBalance_StandardGroupSums(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.APIKey{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	keys := []models.APIKey{
		{KeyValue: "k1", KeyHash: "h1", GroupID: 1, Status: models.KeyStatusActive, BalanceTotal: "10.5", BalanceUsed: "1.5"},
		{KeyValue: "k2", KeyHash: "h2", GroupID: 1, Status: models.KeyStatusActive, BalanceTotal: "20", BalanceUsed: "4"},
	}
	if err := db.Create(&keys).Error; err != nil {
		t.Fatalf("failed to create keys: %v", err)
	}

	s := &Server{DB: db}
	group := &models.Group{
		ID:                 1,
		GroupType:          "standard",
		EnableBalanceQuery: true,
		Upstreams:          datatypes.JSON([]byte(`[{"url":"https://api.openai.com","weight":1}]`)),
	}

	info := s.aggregateGroupBalance(newAggregateTestContext(t), group)
	if info == nil {
		t.Fatal("expected balance info, got nil")
	}
	if info.TotalBalance != "30.50" {
		t.Errorf("total_balance = %s, want 30.50", info.TotalBalance)
	}
	if info.TotalUsed != "5.50" {
		t.Errorf("total_used = %s, want 5.50", info.TotalUsed)
	}
	if info.WeeklyTotal != "" || info.WeeklyUsed != "" {
		t.Errorf("weekly values should be empty for standard group, got %q / %q", info.WeeklyTotal, info.WeeklyUsed)
	}
}
