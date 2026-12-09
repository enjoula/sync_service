package admin

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"video-service/internal/middleware"
	"video-service/internal/model"
	"video-service/internal/pkg/oplog"
	"video-service/internal/pkg/response"
	"video-service/internal/pkg/syssetting"
	"video-service/internal/repository"
	"video-service/internal/service"
	"video-service/pkg/infrastructure/database"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RedeemHandler 会员兑换码管理
type RedeemHandler struct {
	repo repository.MembershipRedeemCodeRepository
}

func NewRedeemHandler() *RedeemHandler {
	return &RedeemHandler{repo: repository.NewMembershipRedeemCodeRepository()}
}

type generateRedeemRequest struct {
	PlanCode       string `json:"plan_code" binding:"required"`
	Count          int    `json:"count" binding:"required"`
	RedeemDeadline string `json:"redeem_deadline" binding:"required"` // 2006-01-02 15:04:05 或 2006-01-02
	Channel        string `json:"channel"`
	Remark         string `json:"remark"`
	DurationDays   int    `json:"duration_days"` // 可选；默认取套餐天数
}

func generateRedeemCode() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(buf)), nil
}

func parseDeadline(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local); err == nil {
		return t, nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return time.Time{}, err
	}
	// 仅日期时截止到当天结束
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local), nil
}

// ListPlans 管理端套餐列表（生成兑换码用）
// GET /api/admin/membership/plans
func (h *RedeemHandler) ListPlans(c *gin.Context) {
	var plans []model.MembershipPlan
	if err := database.DB.Where("is_active = ?", true).Order("sort_order ASC, id ASC").Find(&plans).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "查询套餐失败")
		return
	}
	list := make([]gin.H, 0, len(plans))
	for _, p := range plans {
		list = append(list, gin.H{
			"id":            p.ID,
			"name":          p.Name,
			"code":          p.Code,
			"price":         p.Price,
			"duration_days": p.DurationDays,
			"description":   p.Description,
		})
	}
	response.Success(c, gin.H{"list": list})
}

// Generate 批量生成兑换码
// POST /api/admin/membership/redeem-codes
func (h *RedeemHandler) Generate(c *gin.Context) {
	var req generateRedeemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	if req.Count <= 0 || req.Count > 500 {
		response.Error(c, http.StatusBadRequest, "生成数量需在 1-500")
		return
	}
	deadline, err := parseDeadline(req.RedeemDeadline)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "兑换截止时间格式无效")
		return
	}
	if !deadline.After(time.Now()) {
		response.Error(c, http.StatusBadRequest, "兑换截止时间必须晚于当前时间")
		return
	}

	plan, err := h.repo.FindPlanByCode(strings.TrimSpace(req.PlanCode))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "套餐不存在或已停用")
		return
	}
	durationDays := req.DurationDays
	if durationDays <= 0 {
		durationDays = plan.DurationDays
	}

	adminID, _ := middleware.CurrentAdminID(c)
	adminNameStr, _ := middleware.CurrentAdminUsername(c)
	if adminNameStr == "" {
		adminNameStr = "unknown"
	}

	codes := make([]model.MembershipRedeemCode, 0, req.Count)
	seen := make(map[string]struct{}, req.Count)
	for len(codes) < req.Count {
		code, err := generateRedeemCode()
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "生成兑换码失败")
			return
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		codes = append(codes, model.MembershipRedeemCode{
			Code:              code,
			PlanID:            plan.ID,
			PlanCode:          plan.Code,
			DurationDays:      durationDays,
			RedeemDeadline:    deadline,
			IssuedByAdminID:   adminID,
			IssuedByAdminName: adminNameStr,
			IsBound:           false,
			Status:            model.RedeemCodeStatusActive,
			Channel:           strings.TrimSpace(req.Channel),
			Remark:            strings.TrimSpace(req.Remark),
		})
	}

	if err := h.repo.CreateBatch(codes); err != nil {
		oplog.Record(c, oplog.Entry{
			Action:     oplog.ActionCreate,
			ObjectType: "membership_redeem_code",
			ObjectName: plan.Code,
			After:      gin.H{"count": req.Count, "plan_code": plan.Code},
			Success:    false,
			ErrorMsg:   "批量生成兑换码失败",
		})
		response.Error(c, http.StatusInternalServerError, "批量生成兑换码失败")
		return
	}

	oplog.Record(c, oplog.Entry{
		Action:     oplog.ActionCreate,
		ObjectType: "membership_redeem_code",
		ObjectName: plan.Code,
		After: gin.H{
			"count":           req.Count,
			"plan_code":       plan.Code,
			"duration_days":   durationDays,
			"redeem_deadline": deadline.Format("2006-01-02 15:04:05"),
			"channel":         req.Channel,
		},
		Success: true,
	})

	list := make([]gin.H, 0, len(codes))
	for _, row := range codes {
		list = append(list, gin.H{
			"id":                  row.ID,
			"code":                row.Code,
			"plan_code":           row.PlanCode,
			"duration_days":       row.DurationDays,
			"redeem_deadline":     row.RedeemDeadline.Format("2006-01-02 15:04:05"),
			"issued_by_admin_id":  row.IssuedByAdminID,
			"issued_by_admin_name": row.IssuedByAdminName,
			"channel":             row.Channel,
			"remark":              row.Remark,
			"status":              row.Status,
			"is_bound":            row.IsBound,
		})
	}
	response.Success(c, gin.H{"list": list, "total": len(list)})
}

// List 查询兑换码
// GET /api/admin/membership/redeem-codes
func (h *RedeemHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	var isBound *bool
	if raw := c.Query("is_bound"); raw != "" {
		v := raw == "1" || raw == "true"
		isBound = &v
	}
	adminID, _ := strconv.ParseInt(c.Query("issued_by_admin_id"), 10, 64)

	rows, total, err := h.repo.List(repository.RedeemCodeListFilter{
		PlanCode: c.Query("plan_code"),
		Channel:  c.Query("channel"),
		Status:   c.Query("status"),
		IsBound:  isBound,
		AdminID:  adminID,
		Code:     c.Query("code"),
		Limit:    pageSize,
		Offset:   (page - 1) * pageSize,
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "查询兑换码失败")
		return
	}

	list := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		item := gin.H{
			"id":                   row.ID,
			"code":                 row.Code,
			"plan_id":              row.PlanID,
			"plan_code":            row.PlanCode,
			"duration_days":        row.DurationDays,
			"redeem_deadline":      row.RedeemDeadline.Format("2006-01-02 15:04:05"),
			"issued_by_admin_id":   row.IssuedByAdminID,
			"issued_by_admin_name": row.IssuedByAdminName,
			"bound_user_id":        row.BoundUserID,
			"is_bound":             row.IsBound,
			"status":               row.Status,
			"channel":              row.Channel,
			"remark":               row.Remark,
			"created_at":           row.CreatedAt.Format("2006-01-02 15:04:05"),
		}
		if row.BoundAt != nil {
			item["bound_at"] = row.BoundAt.Format("2006-01-02 15:04:05")
		}
		if row.MembershipStartTime != nil {
			item["membership_start_time"] = row.MembershipStartTime.Format("2006-01-02 15:04:05")
		}
		if row.MembershipEndTime != nil {
			item["membership_end_time"] = row.MembershipEndTime.Format("2006-01-02 15:04:05")
		}
		list = append(list, item)
	}
	response.Success(c, gin.H{"list": list, "total": total, "page": page, "page_size": pageSize})
}

// RedeemForUser 管理员代用户兑换兑换码（仅支持用户ID）
// POST /api/admin/membership/redeem-codes/redeem
func (h *RedeemHandler) RedeemForUser(c *gin.Context) {
	var req struct {
		Code   string `json:"code" binding:"required"`
		UserID int64  `json:"user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	if !syssetting.MembershipEnabled() {
		response.Error(c, http.StatusBadRequest, "会员功能已关闭")
		return
	}

	code := strings.TrimSpace(req.Code)
	if code == "" {
		response.Error(c, http.StatusBadRequest, "兑换码不能为空")
		return
	}
	if req.UserID <= 0 {
		response.Error(c, http.StatusBadRequest, "请填写有效的用户ID")
		return
	}

	userID := req.UserID
	var user model.User
	if err := database.DB.Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusBadRequest, "用户不存在")
			return
		}
		response.Error(c, http.StatusInternalServerError, "查询用户失败")
		return
	}

	var boundStart, boundEnd time.Time
	var planCode string
	var durationDays int
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		row, err := h.repo.FindByCodeForUpdate(tx, code)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("兑换码不存在")
			}
			return err
		}
		if row.Status == model.RedeemCodeStatusRevoked {
			return errors.New("兑换码已作废")
		}
		if row.IsBound {
			return errors.New("兑换码已使用")
		}
		now := time.Now()
		if !row.RedeemDeadline.After(now) {
			return errors.New("兑换码已过期")
		}

		grant, err := service.GrantMembershipTx(tx, userID, row.PlanID, row.PlanCode, row.DurationDays, now)
		if err != nil {
			return errors.New("发放会员失败")
		}

		row.IsBound = true
		row.BoundUserID = &userID
		row.BoundAt = &now
		row.MembershipStartTime = &grant.StartTime
		row.MembershipEndTime = &grant.EndTime
		if err := h.repo.Save(tx, row); err != nil {
			return errors.New("更新兑换码失败")
		}

		boundStart = grant.StartTime
		boundEnd = grant.EndTime
		planCode = row.PlanCode
		durationDays = row.DurationDays
		return nil
	})
	if err != nil {
		oplog.Record(c, oplog.Entry{
			Action:     oplog.ActionUpdate,
			ObjectType: "membership_redeem_code",
			ObjectName: code,
			After:      gin.H{"user_id": userID, "username": user.Username, "code": code},
			Success:    false,
			ErrorMsg:   err.Error(),
		})
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	oplog.Record(c, oplog.Entry{
		Action:     oplog.ActionUpdate,
		ObjectType: "membership_redeem_code",
		ObjectID:   code,
		ObjectName: code,
		After: gin.H{
			"user_id":        userID,
			"username":       user.Username,
			"code":           code,
			"plan_code":      planCode,
			"duration_days":  durationDays,
			"membership_end": boundEnd.Format("2006-01-02 15:04:05"),
			"by_admin":       true,
		},
		Success: true,
	})
	response.Success(c, gin.H{
		"user_id":                userID,
		"username":               user.Username,
		"nickname":               user.Nickname,
		"code":                   code,
		"plan_code":              planCode,
		"duration_days":          durationDays,
		"membership_start_time":  boundStart.Format("2006-01-02 15:04:05"),
		"membership_end_time":    boundEnd.Format("2006-01-02 15:04:05"),
	})
}

// Revoke 作废未使用兑换码
// POST /api/admin/membership/redeem-codes/revoke
func (h *RedeemHandler) Revoke(c *gin.Context) {
	var req struct {
		IDs []int64 `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		response.Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	affected, err := h.repo.RevokeByIDs(req.IDs)
	if err != nil {
		oplog.Record(c, oplog.Entry{
			Action:     oplog.ActionUpdate,
			ObjectType: "membership_redeem_code",
			After:      gin.H{"ids": req.IDs},
			Success:    false,
			ErrorMsg:   "作废兑换码失败",
		})
		response.Error(c, http.StatusInternalServerError, "作废兑换码失败")
		return
	}
	oplog.Record(c, oplog.Entry{
		Action:     oplog.ActionUpdate,
		ObjectType: "membership_redeem_code",
		After:      gin.H{"ids": req.IDs, "revoked": affected},
		Success:    true,
	})
	response.Success(c, gin.H{"revoked": affected})
}
