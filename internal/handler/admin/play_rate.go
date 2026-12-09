package admin

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"video-service/internal/model"
	"video-service/internal/pkg/oplog"
	"video-service/internal/pkg/response"
	"video-service/internal/repository"
	"video-service/pkg/infrastructure/database"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// PlayRateHandler 播放封控管理
type PlayRateHandler struct {
	repo repository.PlayRateRepository
}

// NewPlayRateHandler 创建封控管理处理器
func NewPlayRateHandler() *PlayRateHandler {
	return &PlayRateHandler{repo: repository.NewPlayRateRepository()}
}

type playRateListRequest struct {
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
	Kind     string `form:"kind"`
	IP       string `form:"ip"`
	UserID   string `form:"user_id"`
}

type playRateUpdateRequest struct {
	TTLSeconds *int64 `json:"ttl_seconds"`
	Count      *int64 `json:"count"`
}

type playRateDeleteRequest struct {
	// 删除 IP 封禁时，是否同时清理该 IP 窗口与相关连续违规记录（默认 true）
	ResetRelated *bool `json:"reset_related"`
}

// List 分页列出封控 Redis 记录
func (h *PlayRateHandler) List(c *gin.Context) {
	var req playRateListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}

	var userID int64
	if strings.TrimSpace(req.UserID) != "" {
		id, err := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
		if err != nil || id <= 0 {
			response.Error(c, http.StatusBadRequest, "用户ID格式错误")
			return
		}
		userID = id
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	list, total, err := h.repo.List(ctx, repository.PlayRateListFilter{
		Kind:   repository.PlayRateKindBan, // 列表仅展示封禁 IP
		IP:     strings.TrimSpace(req.IP),
		UserID: userID,
		Page:   req.Page,
		Size:   req.PageSize,
	})
	if err != nil {
		zap.L().Error("查询封控记录失败", zap.Error(err))
		response.Error(c, http.StatusInternalServerError, "查询封控记录失败")
		return
	}

	enrichPlayRateUsers(list)

	response.Success(c, gin.H{
		"list":      list,
		"total":     total,
		"page":      req.Page,
		"page_size": req.PageSize,
	})
}

func enrichPlayRateUsers(list []repository.PlayRateRecord) {
	if len(list) == 0 || database.DB == nil {
		return
	}
	ids := make([]int64, 0, len(list))
	seen := map[int64]struct{}{}
	for _, item := range list {
		if item.UserID <= 0 {
			continue
		}
		if _, ok := seen[item.UserID]; ok {
			continue
		}
		seen[item.UserID] = struct{}{}
		ids = append(ids, item.UserID)
	}
	if len(ids) == 0 {
		return
	}

	var users []model.User
	if err := database.DB.Select("id", "username", "nickname").Where("id IN ?", ids).Find(&users).Error; err != nil {
		zap.L().Warn("填充封控用户信息失败", zap.Error(err))
		return
	}
	byID := make(map[int64]model.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	for i := range list {
		if u, ok := byID[list[i].UserID]; ok {
			list[i].Username = u.Username
			list[i].Nickname = u.Nickname
		}
	}
}

// Get 获取单条封控记录
func (h *PlayRateHandler) Get(c *gin.Context) {
	key := strings.TrimSpace(c.Query("key"))
	if key == "" {
		response.Error(c, http.StatusBadRequest, "key 不能为空")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	rec, err := h.repo.Get(ctx, key)
	if err == redis.Nil || rec == nil {
		response.Error(c, http.StatusBadRequest, "记录不存在或已过期")
		return
	}
	if err != nil {
		zap.L().Error("获取封控记录失败", zap.String("key", key), zap.Error(err))
		response.Error(c, http.StatusInternalServerError, "获取封控记录失败")
		return
	}
	response.Success(c, rec)
}

// Update 编辑封控记录（封禁时长 / 违规次数 / 窗口 TTL）
func (h *PlayRateHandler) Update(c *gin.Context) {
	key := strings.TrimSpace(c.Query("key"))
	if key == "" {
		response.Error(c, http.StatusBadRequest, "key 不能为空")
		return
	}

	var req playRateUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	if req.TTLSeconds == nil && req.Count == nil {
		response.Error(c, http.StatusBadRequest, "请至少提供 ttl_seconds 或 count")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	before, _ := h.repo.Get(ctx, key)
	after, err := h.repo.Update(ctx, key, req.TTLSeconds, req.Count)
	if err == redis.Nil {
		oplog.Record(c, oplog.Entry{
			Action:     oplog.ActionUpdate,
			ObjectType: oplog.ObjectPlayRate,
			ObjectID:   key,
			ObjectName: key,
			Before:     before,
			Success:    false,
			ErrorMsg:   "记录不存在或已过期",
		})
		response.Error(c, http.StatusBadRequest, "记录不存在或已过期")
		return
	}
	if err != nil {
		oplog.Record(c, oplog.Entry{
			Action:     oplog.ActionUpdate,
			ObjectType: oplog.ObjectPlayRate,
			ObjectID:   key,
			ObjectName: key,
			Before:     before,
			Success:    false,
			ErrorMsg:   err.Error(),
		})
		zap.L().Error("更新封控记录失败", zap.String("key", key), zap.Error(err))
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	oplog.Record(c, oplog.Entry{
		Action:     oplog.ActionUpdate,
		ObjectType: oplog.ObjectPlayRate,
		ObjectID:   key,
		ObjectName: key,
		Before:     before,
		After:      after,
		Success:    true,
	})
	response.Success(c, after)
}

// Delete 删除封控记录；删除封禁时可同步清理关联窗口
func (h *PlayRateHandler) Delete(c *gin.Context) {
	key := strings.TrimSpace(c.Query("key"))
	if key == "" {
		response.Error(c, http.StatusBadRequest, "key 不能为空")
		return
	}

	var req playRateDeleteRequest
	_ = c.ShouldBindJSON(&req)
	resetRelated := true
	if req.ResetRelated != nil {
		resetRelated = *req.ResetRelated
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	before, _ := h.repo.Get(ctx, key)
	deleted, err := h.repo.Delete(ctx, key, resetRelated)
	if err != nil {
		oplog.Record(c, oplog.Entry{
			Action:     oplog.ActionDelete,
			ObjectType: oplog.ObjectPlayRate,
			ObjectID:   key,
			ObjectName: key,
			Before:     before,
			Success:    false,
			ErrorMsg:   err.Error(),
		})
		zap.L().Error("删除封控记录失败", zap.String("key", key), zap.Error(err))
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	oplog.Record(c, oplog.Entry{
		Action:     oplog.ActionDelete,
		ObjectType: oplog.ObjectPlayRate,
		ObjectID:   key,
		ObjectName: key,
		Before:     before,
		After:      gin.H{"deleted": deleted, "reset_related": resetRelated},
		Success:    true,
	})
	response.Success(c, gin.H{
		"deleted":       deleted,
		"reset_related": resetRelated,
		"message":       "删除成功",
	})
}
