package repository

import (
	"video-service/internal/model"
	"video-service/pkg/infrastructure/database"
)

// UserMessageRepository 用户站内信数据访问接口
type UserMessageRepository interface {
	Create(msg *model.UserMessage) error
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
