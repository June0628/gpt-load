package keypool

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"gpt-load/internal/models"
	"gpt-load/internal/store"
)

// newFailureTestProvider 构造使用内存 SQLite + MemoryStore 的 KeyProvider，并创建一个活跃密钥
func newFailureTestProvider(t *testing.T, dbFailureCount int64) (*KeyProvider, *models.APIKey) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.APIKey{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	key := &models.APIKey{
		KeyValue:     "test-key",
		KeyHash:      "test-hash",
		GroupID:      1,
		Status:       models.KeyStatusActive,
		FailureCount: dbFailureCount,
	}
	if err := db.Create(key).Error; err != nil {
		t.Fatalf("failed to create key: %v", err)
	}
	return NewProvider(db, store.NewMemoryStore(), nil, nil), key
}

// seedStoreFailureCount 写入密钥缓存，storeFailureCount 为 Store 中当前的失败计数
func seedStoreFailureCount(t *testing.T, p *KeyProvider, keyHashKey string, key *models.APIKey, storeFailureCount int64) {
	t.Helper()
	if err := p.store.HSet(keyHashKey, map[string]any{
		"id":            key.ID,
		"status":        models.KeyStatusActive,
		"failure_count": storeFailureCount,
	}); err != nil {
		t.Fatalf("failed to seed store: %v", err)
	}
}

func TestHandleFailure_CountsInSync(t *testing.T) {
	p, key := newFailureTestProvider(t, 0)
	keyHashKey := "key:test-hash"
	activeKeysListKey := "group:1:active_keys"
	seedStoreFailureCount(t, p, keyHashKey, key, 0)

	group := &models.Group{ID: 1}
	threshold := 3
	group.EffectiveConfig.BlacklistThreshold = threshold

	if err := p.handleFailure(key, group, keyHashKey, activeKeysListKey); err != nil {
		t.Fatalf("handleFailure failed: %v", err)
	}

	var got models.APIKey
	if err := p.db.First(&got, key.ID).Error; err != nil {
		t.Fatalf("failed to read key: %v", err)
	}
	if got.FailureCount != 1 {
		t.Errorf("failure_count = %d, want 1", got.FailureCount)
	}
	if got.Status != models.KeyStatusActive {
		t.Errorf("status = %s, want active", got.Status)
	}
}

// Store 计数丢失（如重启）时，应以 DB 计数为准继续累计并触发拉黑
func TestHandleFailure_UsesDBCountWhenStoreCountLost(t *testing.T) {
	p, key := newFailureTestProvider(t, 2)
	keyHashKey := "key:test-hash"
	activeKeysListKey := "group:1:active_keys"
	seedStoreFailureCount(t, p, keyHashKey, key, 0)
	if err := p.store.LPush(activeKeysListKey, key.ID); err != nil {
		t.Fatalf("failed to push active key: %v", err)
	}

	group := &models.Group{ID: 1}
	group.EffectiveConfig.BlacklistThreshold = 3

	if err := p.handleFailure(key, group, keyHashKey, activeKeysListKey); err != nil {
		t.Fatalf("handleFailure failed: %v", err)
	}

	var got models.APIKey
	if err := p.db.First(&got, key.ID).Error; err != nil {
		t.Fatalf("failed to read key: %v", err)
	}
	if got.FailureCount != 3 {
		t.Errorf("failure_count = %d, want 3", got.FailureCount)
	}
	if got.Status != models.KeyStatusInvalid {
		t.Errorf("status = %s, want invalid", got.Status)
	}
	if len, err := p.store.LLen(activeKeysListKey); err != nil || len != 0 {
		t.Errorf("active list length = %d (err %v), want 0", len, err)
	}
	details, err := p.store.HGetAll(keyHashKey)
	if err != nil {
		t.Fatalf("failed to read store: %v", err)
	}
	if details["failure_count"] != "3" {
		t.Errorf("store failure_count = %q, want \"3\"", details["failure_count"])
	}
}

func TestHandleFailure_KeyNeverExpiresSkipsBlacklist(t *testing.T) {
	p, key := newFailureTestProvider(t, 2)
	keyHashKey := "key:test-hash"
	activeKeysListKey := "group:1:active_keys"
	seedStoreFailureCount(t, p, keyHashKey, key, 0)

	group := &models.Group{ID: 1, KeyNeverExpires: true}
	group.EffectiveConfig.BlacklistThreshold = 3

	if err := p.handleFailure(key, group, keyHashKey, activeKeysListKey); err != nil {
		t.Fatalf("handleFailure failed: %v", err)
	}

	var got models.APIKey
	if err := p.db.First(&got, key.ID).Error; err != nil {
		t.Fatalf("failed to read key: %v", err)
	}
	if got.FailureCount != 3 {
		t.Errorf("failure_count = %d, want 3", got.FailureCount)
	}
	if got.Status != models.KeyStatusActive {
		t.Errorf("status = %s, want active", got.Status)
	}
}
