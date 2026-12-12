package repo

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/go-orz/orz"
	"github.com/pika-monitor/pika/internal/models"
	"gorm.io/gorm"
)

func TestDeleteAuditResultsUsesTransaction(t *testing.T) {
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
	if err := db.AutoMigrate(&models.AuditResult{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AuditResult{AgentID: "agent"}).Error; err != nil {
		t.Fatal(err)
	}

	repo := NewAgentRepo(db)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rollback := errors.New("force rollback")
	err = orz.NewService(db).Transaction(ctx, func(ctx context.Context) error {
		if err := repo.DeleteAuditResults(ctx, "agent"); err != nil {
			return err
		}
		var count int64
		if err := repo.GetDB(ctx).Model(&models.AuditResult{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			t.Fatalf("expected no audit results in transaction, got %d", count)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("expected forced rollback, got %v", err)
	}
	var count int64
	if err := db.Model(&models.AuditResult{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected one audit result after rollback, got %d", count)
	}
}
