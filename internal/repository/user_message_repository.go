package repository

import (
	"video-service/internal/model"
	"video-service/pkg/infrastructure/database"
)

// UserMessageRepository 用户站内信数据访问接口
type UserMessageRepository interface {
	Create(msg *model.UserMessage) error
	// ExistsByFeedbackIDs 批量查询哪些反馈已发送过站内信
	ExistsByFeedbackIDs(feedbackIDs []int64) (map[int64]bool, error)
}

type userMessageRepository struct{}

// NewUserMessageRepository 创建用户站内信数据访问对象
func NewUserMessageRepository() UserMessageRepository {
	return &userMessageRepository{}
}

// Create 创建站内信
func (r *userMessageRepository) Create(msg *model.UserMessage) error {
	return database.DB.Create(msg).Error
}

// ExistsByFeedbackIDs 返回已关联站内信的反馈 ID 集合
func (r *userMessageRepository) ExistsByFeedbackIDs(feedbackIDs []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(feedbackIDs))
	if len(feedbackIDs) == 0 {
		return out, nil
	}
	var ids []int64
	err := database.DB.Model(&model.UserMessage{}).
		Select("DISTINCT ref_feedback_id").
		Where("ref_feedback_id IN ? AND ref_feedback_id IS NOT NULL", feedbackIDs).
		Pluck("ref_feedback_id", &ids).Error
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}
