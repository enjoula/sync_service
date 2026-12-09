package syssetting

import (
	"sync"
	"time"
	"video-service/internal/model"
	"video-service/pkg/infrastructure/database"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	membershipMu       sync.RWMutex
	membershipEnabled  = true
	membershipCachedAt time.Time
	membershipCacheTTL = 5 * time.Second
)

// MembershipEnabled 会员功能是否开启。默认开启。
func MembershipEnabled() bool {
	membershipMu.RLock()
	if time.Since(membershipCachedAt) < membershipCacheTTL {
		on := membershipEnabled
		membershipMu.RUnlock()
		return on
	}
	membershipMu.RUnlock()

	on := loadMembershipEnabled()
	membershipMu.Lock()
	membershipEnabled = on
	membershipCachedAt = time.Now()
	membershipMu.Unlock()
	return on
}

func loadMembershipEnabled() bool {
	if database.DB == nil {
		return true
	}
	var row model.SystemSetting
	err := database.DB.Where("setting_key = ?", model.SettingKeyMembershipEnabled).First(&row).Error
	if err != nil {
		return true
	}
	return row.Value != "0" && row.Value != "false" && row.Value != "off"
}

// SetMembershipEnabled 写入会员总开关并刷新本地缓存。
func SetMembershipEnabled(on bool) error {
	if database.DB == nil {
		return gorm.ErrInvalidDB
	}
	val := "0"
	if on {
		val = "1"
	}
	row := model.SystemSetting{
		Key:   model.SettingKeyMembershipEnabled,
		Value: val,
	}
	err := database.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "setting_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"setting_value", "updated_at"}),
	}).Create(&row).Error
	if err != nil {
		return err
	}
	membershipMu.Lock()
	membershipEnabled = on
	membershipCachedAt = time.Now()
	membershipMu.Unlock()
	return nil
}
