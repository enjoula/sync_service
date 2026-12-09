package admin

import (
	"net/http"

	"video-service/internal/pkg/oplog"
	"video-service/internal/pkg/response"
	"video-service/internal/pkg/syssetting"

	"github.com/gin-gonic/gin"
)

// MembershipSettingsHandler 会员功能开关
type MembershipSettingsHandler struct{}

func NewMembershipSettingsHandler() *MembershipSettingsHandler {
	return &MembershipSettingsHandler{}
}

// Get 获取会员总开关
// GET /api/admin/membership/settings
func (h *MembershipSettingsHandler) Get(c *gin.Context) {
	response.Success(c, gin.H{
		"enabled": syssetting.MembershipEnabled(),
	})
}

// Update 更新会员总开关
// PUT /api/admin/membership/settings
func (h *MembershipSettingsHandler) Update(c *gin.Context) {
	var req struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		response.Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}

	before := syssetting.MembershipEnabled()
	if err := syssetting.SetMembershipEnabled(*req.Enabled); err != nil {
		oplog.Record(c, oplog.Entry{
			Action:     oplog.ActionUpdate,
			ObjectType: "membership_settings",
			ObjectName: "membership_enabled",
			Before:     gin.H{"enabled": before},
			After:      gin.H{"enabled": *req.Enabled},
			Success:    false,
			ErrorMsg:   "更新会员开关失败",
		})
		response.Error(c, http.StatusInternalServerError, "更新会员开关失败")
		return
	}

	oplog.Record(c, oplog.Entry{
		Action:     oplog.ActionUpdate,
		ObjectType: "membership_settings",
		ObjectName: "membership_enabled",
		Before:     gin.H{"enabled": before},
		After:      gin.H{"enabled": *req.Enabled},
		Success:    true,
	})
	response.Success(c, gin.H{"enabled": *req.Enabled})
}
