package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"video-service/internal/model"
	"video-service/internal/repository"
	"video-service/pkg/infrastructure/cache"

	"go.uber.org/zap"
)

const userMsgUnreadCacheKeyPrefix = "user_msg:unread:"

// NotifyFeedbackHandledRequest 反馈处理通知请求
type NotifyFeedbackHandledRequest struct {
	UserID        int64
	FeedbackID    int64
	Source        string
	Status        string
	VideoTitle    string
	SearchKeyword string
	ProblemType   string
	AdminRemark   string
}

// UserMessageService 用户站内信服务（管理端写入）
type UserMessageService interface {
	NotifyFeedbackHandled(req NotifyFeedbackHandledRequest) error
}

type userMessageService struct {
	repo repository.UserMessageRepository
}

// NewUserMessageService 创建用户站内信服务
func NewUserMessageService() UserMessageService {
	return &userMessageService{
		repo: repository.NewUserMessageRepository(),
	}
}

// NotifyFeedbackHandled 反馈处理完成后写入站内信，并清除未读缓存
func (s *userMessageService) NotifyFeedbackHandled(req NotifyFeedbackHandledRequest) error {
	if req.UserID <= 0 || req.FeedbackID <= 0 {
		return nil
	}
	if !model.IsFeedbackTerminalStatus(req.Status) {
		return nil
	}

	title, content := buildFeedbackHandledMessage(req)
	feedbackID := req.FeedbackID
	msg := &model.UserMessage{
		UserID:        req.UserID,
		Title:         title,
		Content:       content,
		Type:          model.UserMessageTypeFeedbackHandled,
		RefFeedbackID: &feedbackID,
		IsRead:        false,
	}
	if err := s.repo.Create(msg); err != nil {
		zap.L().Error("写入站内信失败",
			zap.Int64("user_id", req.UserID),
			zap.Int64("feedback_id", req.FeedbackID),
			zap.Error(err),
		)
		return err
	}
	invalidateUnreadCache(req.UserID)
	return nil
}

func buildFeedbackHandledMessage(req NotifyFeedbackHandledRequest) (string, string) {
	statusLabel := model.ValidFeedbackStatuses[req.Status]
	if statusLabel == "" {
		statusLabel = req.Status
	}

	subject := strings.TrimSpace(req.VideoTitle)
	if subject == "" {
		subject = strings.TrimSpace(req.SearchKeyword)
	}
	if subject == "" {
		subject = "相关内容"
	}

	var title string
	var lead string
	switch req.Source {
	case model.FeedbackSourceSearch:
		title = "您搜索的内容已有处理结果"
		lead = fmt.Sprintf("您此前搜索「%s」未找到结果，现已处理：%s。", subject, statusLabel)
	case model.FeedbackSourceSearchFuzzy:
		title = "您搜索的内容已有处理结果"
		lead = fmt.Sprintf("您此前搜索「%s」经模糊匹配命中相关内容，现已处理：%s。", subject, statusLabel)
	default:
		title = "您的反馈已有处理结果"
		problemLabel := model.ValidFeedbackTypes[req.ProblemType]
		if problemLabel != "" {
			lead = fmt.Sprintf("您关于「%s」的反馈（%s）已处理：%s。", subject, problemLabel, statusLabel)
		} else {
			lead = fmt.Sprintf("您关于「%s」的反馈已处理：%s。", subject, statusLabel)
		}
	}

	content := lead
	remark := strings.TrimSpace(req.AdminRemark)
	if remark != "" {
		content = content + "\n处理说明：" + remark
	}
	return title, content
}

func invalidateUnreadCache(userID int64) {
	if cache.Rdb == nil || userID <= 0 {
		return
	}
	key := userMsgUnreadCacheKeyPrefix + strconv.FormatInt(userID, 10)
	if err := cache.Rdb.Del(context.Background(), key).Err(); err != nil {
		zap.L().Warn("清除站内信未读缓存失败", zap.Int64("user_id", userID), zap.Error(err))
	}
}
