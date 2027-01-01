package repo

import (
	"context"

	"github.com/go-orz/orz"
	"github.com/pika-monitor/pika/internal/models"
	"gorm.io/gorm"
)

type PasskeyRepo struct {
	orz.Repository[models.PasskeyCredential, string]
}

func NewPasskeyRepo(db *gorm.DB) *PasskeyRepo {
	return &PasskeyRepo{
		Repository: orz.NewRepository[models.PasskeyCredential, string](db),
	}
}

// ListByUsername 列出用户的所有 Passkey
func (r *PasskeyRepo) ListByUsername(ctx context.Context, username string) ([]models.PasskeyCredential, error) {
	var list []models.PasskeyCredential
	err := r.GetDB(ctx).WithContext(ctx).
		Where("username = ?", username).
		Order("created_at DESC").
		Find(&list).Error
	return list, err
}

// FindByCredentialID 根据 Base64URL 编码的 CredentialID 查找凭据
func (r *PasskeyRepo) FindByCredentialID(ctx context.Context, credentialID string) (*models.PasskeyCredential, error) {
	var item models.PasskeyCredential
	err := r.GetDB(ctx).WithContext(ctx).
		Where("credential_id = ?", credentialID).
		First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindByIDAndUsername 根据记录 ID 和用户名查找凭据
func (r *PasskeyRepo) FindByIDAndUsername(ctx context.Context, id, username string) (*models.PasskeyCredential, error) {
	var item models.PasskeyCredential
	err := r.GetDB(ctx).WithContext(ctx).
		Where("id = ? AND username = ?", id, username).
		First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// UpdateName 更新 Passkey 名称
func (r *PasskeyRepo) UpdateName(ctx context.Context, id, username, name string) (int64, error) {
	res := r.GetDB(ctx).WithContext(ctx).
		Model(&models.PasskeyCredential{}).
		Where("id = ? AND username = ?", id, username).
		Update("name", name)
	return res.RowsAffected, res.Error
}

// UpdateCredentialAfterLogin 登录后更新凭据序列化数据、备份状态和最后使用时间
func (r *PasskeyRepo) UpdateCredentialAfterLogin(ctx context.Context, id, credentialJSON string, backupEligible, backupState bool, lastUsedAt int64) error {
	return r.GetDB(ctx).WithContext(ctx).
		Model(&models.PasskeyCredential{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"credential_json": credentialJSON,
			"backup_eligible": backupEligible,
			"backup_state":    backupState,
			"last_used_at":    lastUsedAt,
		}).Error
}

// DeleteByIDAndUsername 删除用户的指定 Passkey
func (r *PasskeyRepo) DeleteByIDAndUsername(ctx context.Context, id, username string) (int64, error) {
	res := r.GetDB(ctx).WithContext(ctx).
		Where("id = ? AND username = ?", id, username).
		Delete(&models.PasskeyCredential{})
	return res.RowsAffected, res.Error
}

// CountAll 统计已注册 Passkey 总数
func (r *PasskeyRepo) CountAll(ctx context.Context) (int64, error) {
	var total int64
	err := r.GetDB(ctx).WithContext(ctx).
		Model(&models.PasskeyCredential{}).
		Count(&total).Error
	return total, err
}
