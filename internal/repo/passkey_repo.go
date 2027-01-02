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

// ListByUser 列出指定认证来源和用户名的所有 Passkey
func (r *PasskeyRepo) ListByUser(ctx context.Context, authSource, username string) ([]models.PasskeyCredential, error) {
	var list []models.PasskeyCredential
	err := r.GetDB(ctx).WithContext(ctx).
		Where("auth_source = ? AND username = ?", authSource, username).
		Order("created_at DESC").
		Find(&list).Error
	return list, err
}

// ListByUserHandle 按稳定的内部 UserHandle 列出所有 Passkey
func (r *PasskeyRepo) ListByUserHandle(ctx context.Context, userHandle string) ([]models.PasskeyCredential, error) {
	var list []models.PasskeyCredential
	err := r.GetDB(ctx).WithContext(ctx).
		Where("user_handle = ?", userHandle).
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

// UpdateName 更新指定用户的 Passkey 名称
func (r *PasskeyRepo) UpdateName(ctx context.Context, id, authSource, username, name string) (int64, error) {
	res := r.GetDB(ctx).WithContext(ctx).
		Model(&models.PasskeyCredential{}).
		Where("id = ? AND auth_source = ? AND username = ?", id, authSource, username).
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

// DeleteByIDAndUser 删除指定用户的 Passkey
func (r *PasskeyRepo) DeleteByIDAndUser(ctx context.Context, id, authSource, username string) (int64, error) {
	res := r.GetDB(ctx).WithContext(ctx).
		Where("id = ? AND auth_source = ? AND username = ?", id, authSource, username).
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
