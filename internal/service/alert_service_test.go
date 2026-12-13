package service

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/go-orz/orz"
	"github.com/pika-monitor/pika/internal/models"
	"github.com/pika-monitor/pika/internal/repo"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestAlertClearSingleConnection(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	service := &AlertService{
		Service:         orz.NewService(db),
		AlertRecordRepo: repo.NewAlertRecordRepo(db),
		AlertStateRepo:  repo.NewAlertStateRepo(db),
		logger:          zap.NewNop(),
	}
	checkCount := func(model any, want int64) {
		t.Helper()
		var got int64
		if err := db.Model(model).Count(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%T: got %d rows, want %d", model, got, want)
		}
	}
	if err := db.AutoMigrate(&models.AlertRecord{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AlertRecord{AgentID: "agent"}).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// 暂不创建状态表，让第二次删除失败，验证第一步回滚。
	if err := service.Clear(ctx, ""); err == nil || ctx.Err() != nil {
		t.Fatalf("expected missing state table error, got %v", err)
	}
	checkCount(&models.AlertRecord{}, 1)
	if err := db.AutoMigrate(&models.AlertState{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AlertState{ID: "agent:global:cpu", AgentID: "agent"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AlertRecord{AgentID: "other"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AlertState{ID: "other:global:cpu", AgentID: "other"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.Clear(ctx, "agent"); err != nil {
		t.Fatal(err)
	}
	for _, model := range []any{&models.AlertRecord{}, &models.AlertState{}} {
		checkCount(model, 1)
		if err := db.Where("agent_id = ?", "other").First(model).Error; err != nil {
			t.Fatalf("unrelated %T was removed: %v", model, err)
		}
	}
	if err := service.Clear(ctx, ""); err != nil {
		t.Fatal(err)
	}
	checkCount(&models.AlertRecord{}, 0)
	checkCount(&models.AlertState{}, 0)
}
