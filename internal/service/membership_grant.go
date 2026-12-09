package service

import (
	"errors"
	"time"
	"video-service/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MembershipGrantResult 发放结果
type MembershipGrantResult struct {
	StartTime time.Time
	EndTime   time.Time
}

// GrantMembershipTx 在事务内发放/顺延会员（与 video_service 规则一致）
func GrantMembershipTx(tx *gorm.DB, userID, planID int64, planCode string, durationDays int, at time.Time) (*MembershipGrantResult, error) {
	if durationDays <= 0 {
		return nil, errors.New("会员天数无效")
	}
	if at.IsZero() {
		at = time.Now()
	}

	var membership model.UserMembership
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND is_active = ? AND end_time > ?", userID, true, at).
		Order("end_time DESC").
		First(&membership).Error

	if err == nil {
		startTime := membership.StartTime
		endTime := membership.EndTime.AddDate(0, 0, durationDays)
		if err := tx.Model(&membership).Updates(map[string]interface{}{
			"plan_id":   planID,
			"plan_code": planCode,
			"end_time":  endTime,
		}).Error; err != nil {
			return nil, err
		}
		return &MembershipGrantResult{StartTime: startTime, EndTime: endTime}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	endTime := at.AddDate(0, 0, durationDays)
	var latest model.UserMembership
	latestErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		First(&latest).Error
	if latestErr == nil {
		if err := tx.Model(&latest).Updates(map[string]interface{}{
			"plan_id":    planID,
			"plan_code":  planCode,
			"start_time": at,
			"end_time":   endTime,
			"is_active":  true,
			"auto_renew": false,
		}).Error; err != nil {
			return nil, err
		}
		return &MembershipGrantResult{StartTime: at, EndTime: endTime}, nil
	}
	if !errors.Is(latestErr, gorm.ErrRecordNotFound) {
		return nil, latestErr
	}

	row := &model.UserMembership{
		UserID:    userID,
		PlanID:    planID,
		PlanCode:  planCode,
		StartTime: at,
		EndTime:   endTime,
		IsActive:  true,
		AutoRenew: false,
	}
	if err := tx.Create(row).Error; err != nil {
		return nil, err
	}
	return &MembershipGrantResult{StartTime: at, EndTime: endTime}, nil
}
