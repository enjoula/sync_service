package repository

import (
	"time"
	"video-service/internal/model"
	"video-service/pkg/infrastructure/database"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RedeemCodeListFilter 兑换码列表筛选
type RedeemCodeListFilter struct {
	PlanCode string
	Channel  string
	Status   string
	IsBound  *bool
	AdminID  int64
	Code     string
	Limit    int
	Offset   int
}

// MembershipRedeemCodeRepository 会员兑换码数据访问
type MembershipRedeemCodeRepository interface {
	CreateBatch(codes []model.MembershipRedeemCode) error
	List(filter RedeemCodeListFilter) ([]model.MembershipRedeemCode, int64, error)
	RevokeByIDs(ids []int64) (int64, error)
	FindPlanByCode(code string) (*model.MembershipPlan, error)
	FindByCodeForUpdate(tx *gorm.DB, code string) (*model.MembershipRedeemCode, error)
	Save(tx *gorm.DB, row *model.MembershipRedeemCode) error
}

type membershipRedeemCodeRepository struct{}

func NewMembershipRedeemCodeRepository() MembershipRedeemCodeRepository {
	return &membershipRedeemCodeRepository{}
}

func (r *membershipRedeemCodeRepository) CreateBatch(codes []model.MembershipRedeemCode) error {
	if len(codes) == 0 {
		return nil
	}
	return database.DB.Create(&codes).Error
}

func (r *membershipRedeemCodeRepository) FindPlanByCode(code string) (*model.MembershipPlan, error) {
	var plan model.MembershipPlan
	if err := database.DB.Where("code = ? AND is_active = ?", code, true).First(&plan).Error; err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *membershipRedeemCodeRepository) List(filter RedeemCodeListFilter) ([]model.MembershipRedeemCode, int64, error) {
	query := database.DB.Model(&model.MembershipRedeemCode{})
	if filter.PlanCode != "" {
		query = query.Where("plan_code = ?", filter.PlanCode)
	}
	if filter.Channel != "" {
		query = query.Where("channel = ?", filter.Channel)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.IsBound != nil {
		query = query.Where("is_bound = ?", *filter.IsBound)
	}
	if filter.AdminID > 0 {
		query = query.Where("issued_by_admin_id = ?", filter.AdminID)
	}
	if filter.Code != "" {
		query = query.Where("code = ?", filter.Code)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	var rows []model.MembershipRedeemCode
	err := query.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, total, err
}

func (r *membershipRedeemCodeRepository) RevokeByIDs(ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := database.DB.Model(&model.MembershipRedeemCode{}).
		Where("id IN ? AND is_bound = ? AND status = ?", ids, false, model.RedeemCodeStatusActive).
		Updates(map[string]interface{}{
			"status":     model.RedeemCodeStatusRevoked,
			"updated_at": time.Now(),
		})
	return res.RowsAffected, res.Error
}

func (r *membershipRedeemCodeRepository) FindByCodeForUpdate(tx *gorm.DB, code string) (*model.MembershipRedeemCode, error) {
	if tx == nil {
		tx = database.DB
	}
	var row model.MembershipRedeemCode
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", code).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *membershipRedeemCodeRepository) Save(tx *gorm.DB, row *model.MembershipRedeemCode) error {
	if tx == nil {
		tx = database.DB
	}
	return tx.Save(row).Error
}
