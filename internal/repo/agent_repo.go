package repo

import (
	"context"
	"fmt"

	"github.com/go-orz/orz"
	"github.com/pika-monitor/pika/internal/models"
	"gorm.io/gorm"
)

type AgentRepo struct {
	orz.Repository[models.Agent, string]
}

func NewAgentRepo(db *gorm.DB) *AgentRepo {
	return &AgentRepo{
		Repository: orz.NewRepository[models.Agent, string](db),
	}
}

// UpdateStatus 更新探针状态
func (r *AgentRepo) UpdateStatus(ctx context.Context, agentID string, status int, lastSeenAt int64) error {
	m := map[string]interface{}{
		"status": status,
	}
	if lastSeenAt > 0 {
		m["last_seen_at"] = lastSeenAt
	}

	return r.GetDB(ctx).WithContext(ctx).
		Model(&models.Agent{}).
		Where("id = ? AND enabled = ?", agentID, true).
		Updates(m).Error
}

// IsEnabled 查询探针是否允许接收并处理数据。
func (r *AgentRepo) IsEnabled(ctx context.Context, agentID string) (bool, error) {
	var agent models.Agent
	if err := r.GetDB(ctx).WithContext(ctx).
		Select("id", "enabled").
		Where("id = ?", agentID).
		First(&agent).Error; err != nil {
		return false, err
	}
	return agent.Enabled, nil
}

// FindOnlineAgents 查找所有在线探针
func (r *AgentRepo) FindOnlineAgents(ctx context.Context) ([]models.Agent, error) {
	var agents []models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("status = ? AND enabled = ?", 1, true).
		Find(&agents).Error
	return agents, err
}

// FindEnabledAgents 查找所有启用的探针。
func (r *AgentRepo) FindEnabledAgents(ctx context.Context) ([]models.Agent, error) {
	var agents []models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("enabled = ?", true).
		Find(&agents).Error
	return agents, err
}

// FindByIP 根据公网IP查找探针
func (r *AgentRepo) FindByIP(ctx context.Context, ip string) (*models.Agent, error) {
	var agent models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("ip = ? or ipv4 = ? OR ipv6 = ?", ip, ip, ip).
		First(&agent).Error
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// FindByHostname 根据主机名查找探针
func (r *AgentRepo) FindByHostname(ctx context.Context, hostname string) (*models.Agent, error) {
	var agent models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("hostname = ?", hostname).
		First(&agent).Error
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// FindByHostnameAndIP 根据主机名和公网IP查找探针
func (r *AgentRepo) FindByHostnameAndIP(ctx context.Context, hostname, ip string) (*models.Agent, error) {
	var agent models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("hostname = ? AND (ipv4 = ? OR ipv6 = ?)", hostname, ip, ip).
		First(&agent).Error
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// SaveAuditResult 保存审计结果
func (r *AgentRepo) SaveAuditResult(ctx context.Context, audit *models.AuditResult) error {
	return r.GetDB(ctx).WithContext(ctx).Create(audit).Error
}

// GetLatestAuditResult 获取最新的审计结果
func (r *AgentRepo) GetLatestAuditResult(ctx context.Context, agentID string) (*models.AuditResult, error) {
	var audit models.AuditResult
	err := r.GetDB(ctx).WithContext(ctx).
		Where("agent_id = ?", agentID).
		Order("created_at DESC").
		First(&audit).Error
	if err != nil {
		return nil, err
	}
	return &audit, nil
}

// GetLatestAuditResultByType 根据类型获取最新的审计结果
func (r *AgentRepo) GetLatestAuditResultByType(ctx context.Context, agentID string, resultType string) (*models.AuditResult, error) {
	var audit models.AuditResult
	err := r.GetDB(ctx).WithContext(ctx).
		Where("agent_id = ? AND type = ?", agentID, resultType).
		Order("created_at DESC").
		First(&audit).Error
	if err != nil {
		return nil, err
	}
	return &audit, nil
}

// ListAuditResults 获取审计结果列表
func (r *AgentRepo) ListAuditResults(ctx context.Context, agentID string) ([]models.AuditResult, error) {
	var audits []models.AuditResult
	err := r.GetDB(ctx).WithContext(ctx).
		Where("agent_id = ?", agentID).
		Order("created_at DESC").
		Limit(50).
		Find(&audits).Error
	return audits, err
}

// GetStatistics 获取探针统计数据
func (r *AgentRepo) GetStatistics(ctx context.Context) (total int64, online int64, err error) {
	// 获取总数
	err = r.GetDB(ctx).WithContext(ctx).
		Model(&models.Agent{}).
		Count(&total).Error
	if err != nil {
		return 0, 0, err
	}

	// 获取在线数量
	err = r.GetDB(ctx).WithContext(ctx).
		Model(&models.Agent{}).
		Where("status = ? AND enabled = ?", 1, true).
		Count(&online).Error

	return total, online, err
}

// ListByIDs 根据ID列表获取探针
func (r *AgentRepo) ListByIDs(ctx context.Context, ids []string) ([]models.Agent, error) {
	var agents []models.Agent
	if len(ids) == 0 {
		return agents, nil
	}
	err := r.GetDB(ctx).WithContext(ctx).
		Where("id IN ?", ids).
		Find(&agents).Error
	return agents, err
}

// DeleteAuditResults 删除探针的所有审计结果
func (r *AgentRepo) DeleteAuditResults(ctx context.Context, agentID string) error {
	return r.GetDB(ctx).WithContext(ctx).
		Where("agent_id = ?", agentID).
		Delete(&models.AuditResult{}).Error
}

// FindPublicAgents 查找所有公开可见的探针
func (r *AgentRepo) FindPublicAgents(ctx context.Context) ([]models.Agent, error) {
	var agents []models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("visibility = ? AND enabled = ?", "public", true).
		Find(&agents).Error
	return agents, err
}

// FindPublicAgentByID 查找指定ID的公开可见探针
func (r *AgentRepo) FindPublicAgentByID(ctx context.Context, id string) (*models.Agent, error) {
	var agent models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("id = ? AND visibility = ? AND enabled = ?", id, "public", true).
		First(&agent).Error
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// FindByShortID 通过ID前缀查找探针（短ID匹配）
func (r *AgentRepo) FindByShortID(ctx context.Context, shortID string) (models.Agent, error) {
	var agents []models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("id LIKE ?", shortID+"-%").
		Limit(2).
		Find(&agents).Error
	if err != nil {
		return models.Agent{}, err
	}
	if len(agents) == 0 {
		return models.Agent{}, gorm.ErrRecordNotFound
	}
	if len(agents) > 1 {
		return models.Agent{}, fmt.Errorf("短ID匹配到多个探针，请使用完整ID")
	}
	return agents[0], nil
}

// FindPublicAgentByShortID 通过ID前缀查找公开可见探针（短ID匹配）
func (r *AgentRepo) FindPublicAgentByShortID(ctx context.Context, shortID string) (*models.Agent, error) {
	var agents []models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Where("id LIKE ? AND visibility = ? AND enabled = ?", shortID+"-%", "public", true).
		Limit(2).
		Find(&agents).Error
	if err != nil {
		return nil, err
	}
	if len(agents) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if len(agents) > 1 {
		return nil, fmt.Errorf("短ID匹配到多个探针，请使用完整ID")
	}
	return &agents[0], nil
}

// GetAllTags 获取所有探针的标签（去重）
func (r *AgentRepo) GetAllTags(ctx context.Context) ([]string, error) {
	var agents []models.Agent
	err := r.GetDB(ctx).WithContext(ctx).
		Select("tags").
		Find(&agents).Error
	if err != nil {
		return nil, err
	}

	// 使用map去重
	tagMap := make(map[string]bool)
	for _, agent := range agents {
		if agent.Tags != nil {
			for _, tag := range agent.Tags {
				if tag != "" {
					tagMap[tag] = true
				}
			}
		}
	}

	// 转换为切片
	tags := make([]string, 0, len(tagMap))
	for tag := range tagMap {
		tags = append(tags, tag)
	}

	return tags, nil
}

// FindIDsByTags 查询拥有任意一个指定标签的探针 ID 列表（在应用层过滤，标签存储为 JSON 列）
func (r *AgentRepo) FindIDsByTags(ctx context.Context, tags []string) ([]string, error) {
	if len(tags) == 0 {
		return nil, nil
	}

	var agents []models.Agent
	if err := r.GetDB(ctx).WithContext(ctx).
		Select("id", "tags").
		Find(&agents).Error; err != nil {
		return nil, err
	}

	tagSet := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		if tag != "" {
			tagSet[tag] = struct{}{}
		}
	}

	ids := make([]string, 0)
	for _, agent := range agents {
		for _, tag := range agent.Tags {
			if _, ok := tagSet[tag]; ok {
				ids = append(ids, agent.ID)
				break
			}
		}
	}
	return ids, nil
}

// FindAgentsWithTrafficReset 查询配置了流量自动重置的探针
func (r *AgentRepo) FindAgentsWithTrafficReset(ctx context.Context) ([]models.Agent, error) {
	var allAgents []models.Agent
	err := r.GetDB(ctx).WithContext(ctx).Find(&allAgents).Error
	if err != nil {
		return nil, err
	}

	// 在应用层过滤配置了流量重置的探针
	var agents []models.Agent
	for _, agent := range allAgents {
		stats := agent.TrafficStats.Data()
		if stats.ResetDay > 0 {
			agents = append(agents, agent)
		}
	}
	return agents, nil
}
