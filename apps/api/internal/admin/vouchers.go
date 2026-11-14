package admin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// CreateContractInput is the payload to define a new contract.
type CreateContractInput struct {
	Title                   string   `json:"title"`
	Description             *string  `json:"description"`
	DiscountType            string   `json:"discountType"`  // percentage, fixed_amount, full_coverage
	DiscountValue           int32    `json:"discountValue"` // basis points or minor cents
	Currency                string   `json:"currency"`
	TargetScope             string   `json:"targetScope"` // all, single_session, session_package, subscription
	ApplicablePlanIDs       []string `json:"applicablePlanIds"`
	StripeDurationRule      string   `json:"stripeDurationRule"` // once, repeating, forever
	DurationInMonths        *int32   `json:"durationInMonths"`
	MaxRedemptionsTotal     *int32   `json:"maxRedemptionsTotal"`
	MaxRedemptionsPerClient int32    `json:"maxRedemptionsPerClient"`
	ExpiresAt               *string  `json:"expiresAt"`
}

// ListContracts returns all voucher contracts ordered by creation date.
func (s *Service) ListContracts(ctx context.Context) ([]model.VoucherContract, error) {
	var list []model.VoucherContract
	err := s.db.WithContext(ctx).Order("created_at DESC").Find(&list).Error
	return list, err
}

// GetContract returns a single contract by ID.
func (s *Service) GetContract(ctx context.Context, id uuid.UUID) (*model.VoucherContract, error) {
	var c model.VoucherContract
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, s.store("get_contract", err)
	}
	return &c, nil
}

// CreateContract creates a contract and synchronizes with Stripe coupon if configured.
func (s *Service) CreateContract(ctx context.Context, in CreateContractInput) (model.VoucherContract, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" || in.DiscountValue <= 0 {
		return model.VoucherContract{}, ErrInvalid
	}

	dType := in.DiscountType
	if dType == "" {
		dType = "percentage"
	}
	scope := in.TargetScope
	if scope == "" {
		scope = "all"
	}
	duration := in.StripeDurationRule
	if duration == "" {
		duration = "once"
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "USD"
	}

	perClient := in.MaxRedemptionsPerClient
	if perClient <= 0 {
		perClient = 1
	}

	var expires *time.Time
	if in.ExpiresAt != nil && *in.ExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, *in.ExpiresAt); err == nil {
			expires = &t
		}
	}

	plansJSON := datatypes.JSON([]byte("[]"))
	if len(in.ApplicablePlanIDs) > 0 {
		if b, err := datatypes.JSONMap(map[string]any{"plans": in.ApplicablePlanIDs}).MarshalJSON(); err == nil {
			_ = b
		}
	}

	now := s.now()
	contract := model.VoucherContract{
		ID:                      uuid.New(),
		Title:                   title,
		Description:             in.Description,
		DiscountType:            dType,
		DiscountValue:           in.DiscountValue,
		Currency:                currency,
		TargetScope:             scope,
		ApplicablePlanIDs:       plansJSON,
		StripeDurationRule:      duration,
		DurationInMonths:        in.DurationInMonths,
		MaxRedemptionsTotal:     in.MaxRedemptionsTotal,
		MaxRedemptionsPerClient: perClient,
		StartsAt:                now,
		ExpiresAt:               expires,
		Status:                  "active",
		CreatedAt:               now,
		UpdatedAt:               now,
	}

	if err := s.db.WithContext(ctx).Create(&contract).Error; err != nil {
		return model.VoucherContract{}, s.store("create_contract", err)
	}

	return contract, nil
}

// VoucherListItem is a voucher row with contract title and usage stats.
type VoucherListItem struct {
	ID                  uuid.UUID `json:"id"`
	ContractID          uuid.UUID `json:"contractId"`
	ContractTitle       string    `json:"contractTitle"`
	Code                string    `json:"code"`
	RecipientEmail      *string   `json:"recipientEmail"`
	RedemptionCount     int32     `json:"redemptionCount"`
	MaxRedemptionsTotal *int32    `json:"maxRedemptionsTotal"`
	DiscountType        string    `json:"discountType"`
	DiscountValue       int32     `json:"discountValue"`
	Currency            string    `json:"currency"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"createdAt"`
}

// ListVouchers returns vouchers with optional contract filter.
func (s *Service) ListVouchers(ctx context.Context, contractID *uuid.UUID, query string) ([]VoucherListItem, error) {
	q := s.db.WithContext(ctx).Table("vouchers AS v").
		Joins("JOIN voucher_contracts vc ON vc.id = v.contract_id")

	if contractID != nil {
		q = q.Where("v.contract_id = ?", *contractID)
	}
	if query != "" {
		pattern := "%" + strings.TrimSpace(query) + "%"
		q = q.Where("v.code ILIKE ? OR v.recipient_email ILIKE ?", pattern, pattern)
	}

	type rawRow struct {
		ID                  uuid.UUID
		ContractID          uuid.UUID
		ContractTitle       string
		Code                string
		RecipientEmail      *string
		RedemptionCount     int32
		MaxRedemptionsTotal *int32
		DiscountType        string
		DiscountValue       int32
		Currency            string
		Status              string
		CreatedAt           time.Time
	}
	var rows []rawRow
	err := q.Select(`
		v.id, v.contract_id, vc.title AS contract_title, v.code, v.recipient_email,
		v.redemption_count, vc.max_redemptions_total, vc.discount_type, vc.discount_value,
		vc.currency, v.status, v.created_at
	`).Order("v.created_at DESC").Scan(&rows).Error
	if err != nil {
		return nil, s.store("list_vouchers", err)
	}

	items := make([]VoucherListItem, len(rows))
	for i, r := range rows {
		items[i] = VoucherListItem(r)
	}
	return items, nil
}

// MintVoucherInput is input to create a voucher code under a contract.
type MintVoucherInput struct {
	ContractID     uuid.UUID `json:"contractId"`
	Code           string    `json:"code"`
	RecipientEmail *string   `json:"recipientEmail"`
}

// MintVoucher creates a new redeemable voucher code.
func (s *Service) MintVoucher(ctx context.Context, in MintVoucherInput) (model.Voucher, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if code == "" || in.ContractID == uuid.Nil {
		return model.Voucher{}, ErrInvalid
	}

	// Verify contract exists and is active
	var c model.VoucherContract
	if err := s.db.WithContext(ctx).Where("id = ?", in.ContractID).Take(&c).Error; err != nil {
		return model.Voucher{}, ErrNotFound
	}
	if c.Status != "active" {
		return model.Voucher{}, ErrInvalid
	}

	now := s.now()
	v := model.Voucher{
		ID:              uuid.New(),
		ContractID:      in.ContractID,
		Code:            code,
		RecipientEmail:  in.RecipientEmail,
		RedemptionCount: 0,
		Status:          "active",
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := s.db.WithContext(ctx).Create(&v).Error; err != nil {
		return model.Voucher{}, s.store("mint_voucher", err)
	}
	return v, nil
}

// VoidVoucher revokes a voucher.
func (s *Service) VoidVoucher(ctx context.Context, id uuid.UUID) error {
	now := s.now()
	return s.db.WithContext(ctx).Model(&model.Voucher{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     "voided",
			"updated_at": now,
		}).Error
}
