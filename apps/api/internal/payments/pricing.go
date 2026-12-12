package payments

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/ronas/api/internal/pricing"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	domain "github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const pricingConfigKey = pricing.ConfigKey

// PricingConfig is stored in system_settings as JSON for tier overrides.
type PricingConfig struct {
	ListSessionPriceCents int64            `json:"listSessionPriceCents"`
	Currency              string           `json:"currency"`
	PlatformFeeBps        int64            `json:"platformFeeBps"`
	TierDiscounts         map[string]int64 `json:"tierDiscounts"`
	TierMaxPrices         map[string]int64 `json:"tierMaxPrices"`
}

func defaultPricingConfig() PricingConfig {
	return PricingConfig{
		ListSessionPriceCents: domain.ListSessionPriceCents,
		Currency:              "USD",
		PlatformFeeBps:        domain.PlatformFeeBps,
		TierDiscounts: map[string]int64{
			domain.TierStandard: 0,
			domain.TierReduced:  2000,
			domain.TierSliding:  4000,
		},
		TierMaxPrices: map[string]int64{
			domain.TierStandard: 5000,
			domain.TierReduced:  4000,
			domain.TierSliding:  3000,
		},
	}
}

// PublicPlan is what public visitors and clients see.
type PublicPlan struct {
	ID              string  `json:"id"`
	Key             string  `json:"key"`
	Type            string  `json:"type"`
	Name            string  `json:"name"`
	NameFa          string  `json:"nameFa"`
	Description     string  `json:"description"`
	DescriptionFa   string  `json:"descriptionFa"`
	PriceCents      int32   `json:"priceCents"`
	Currency        string  `json:"currency"`
	Interval        *string `json:"interval"`
	SessionsCount   int32   `json:"sessionsCount"`
	DiscountBps     int32   `json:"discountBps"`
	ValidityDays    int32   `json:"validityDays"`
	StripePriceID   *string `json:"stripePriceId,omitempty"`
	StripeProductID *string `json:"stripeProductId,omitempty"`
}

// PublicPricing is returned by GET /api/v1/pricing.
type PublicPricing struct {
	Plans             []PublicPlan     `json:"plans"`
	Packages          []PublicPlan     `json:"packages"`
	SessionPriceCents int64            `json:"sessionPriceCents"`
	Currency          string           `json:"currency"`
	TierDiscounts     map[string]int64 `json:"tierDiscounts"`
	TierMaxPrices     map[string]int64 `json:"tierMaxPrices"`
}

// AdminPlanView is what administrators see with management and sync info.
type AdminPlanView struct {
	ID              string     `json:"id"`
	Key             string     `json:"key"`
	Type            string     `json:"type"`
	Name            string     `json:"name"`
	NameFa          string     `json:"nameFa"`
	Description     string     `json:"description"`
	DescriptionFa   string     `json:"descriptionFa"`
	PriceCents      int32      `json:"priceCents"`
	Currency        string     `json:"currency"`
	Interval        *string    `json:"interval"`
	SessionsCount   int32      `json:"sessionsCount"`
	DiscountBps     int32      `json:"discountBps"`
	ValidityDays    int32      `json:"validityDays"`
	Active          bool       `json:"active"`
	StripeProductID *string    `json:"stripeProductId"`
	StripePriceID   *string    `json:"stripePriceId"`
	StripeSyncedAt  *time.Time `json:"stripeSyncedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// AdminPricingView is returned by GET /api/v1/admin/pricing.
type AdminPricingView struct {
	Plans             []AdminPlanView  `json:"plans"`
	Packages          []AdminPlanView  `json:"packages"`
	Rates             []AdminPlanView  `json:"rates"`
	SessionPriceCents int64            `json:"sessionPriceCents"`
	Currency          string           `json:"currency"`
	PlatformFeeBps    int64            `json:"platformFeeBps"`
	TierDiscounts     map[string]int64 `json:"tierDiscounts"`
	TierMaxPrices     map[string]int64 `json:"tierMaxPrices"`
	StripeConfigured  bool             `json:"stripeConfigured"`
}

// UpdatePlanPatch is the partial body for PUT /api/v1/admin/pricing/plans/:id.
type UpdatePlanPatch struct {
	Name          *string `json:"name"`
	NameFa        *string `json:"nameFa"`
	Description   *string `json:"description"`
	DescriptionFa *string `json:"descriptionFa"`
	PriceCents    *int32  `json:"priceCents"`
	DiscountBps   *int32  `json:"discountBps"`
	SessionsCount *int32  `json:"sessionsCount"`
	ValidityDays  *int32  `json:"validityDays"`
	Active        *bool   `json:"active"`
}

// TierConfigPatch is the body for PUT /api/v1/admin/pricing/tiers.
type TierConfigPatch struct {
	SessionPriceCents *int64           `json:"sessionPriceCents"`
	PlatformFeeBps    *int64           `json:"platformFeeBps"`
	TierDiscounts     map[string]int64 `json:"tierDiscounts"`
	TierMaxPrices     map[string]int64 `json:"tierMaxPrices"`
}

// LoadPricingConfig reads the current pricing config or returns defaults.
func (s *Service) LoadPricingConfig(ctx context.Context) PricingConfig {
	cfg := defaultPricingConfig()
	var row model.SystemSetting
	err := s.db.WithContext(ctx).Where("key = ?", pricingConfigKey).Take(&row).Error
	if err == nil && len(row.ValueJSON) > 0 {
		var stored PricingConfig
		if json.Unmarshal(row.ValueJSON, &stored) == nil {
			if stored.ListSessionPriceCents > 0 {
				cfg.ListSessionPriceCents = stored.ListSessionPriceCents
			}
			if stored.Currency != "" {
				cfg.Currency = stored.Currency
			}
			// The same validation the charges use (pricing.Tiers), so what is
			// shown is what is charged.
			tiers := domain.DefaultTiers().With(stored.TierDiscounts, stored.TierMaxPrices)
			cfg.TierDiscounts = tiers.DiscountBps
			cfg.TierMaxPrices = tiers.MaxPriceCents
		}
	}
	return cfg
}

func toPublicPlan(p model.PricingPlan) PublicPlan {
	return PublicPlan{
		ID:              p.ID.String(),
		Key:             p.Key,
		Type:            p.Type,
		Name:            p.Name,
		NameFa:          p.NameFa,
		Description:     p.Description,
		DescriptionFa:   p.DescriptionFa,
		PriceCents:      p.PriceCents,
		Currency:        p.Currency,
		Interval:        p.Interval,
		SessionsCount:   p.SessionsCount,
		DiscountBps:     p.DiscountBps,
		ValidityDays:    p.ValidityDays,
		StripePriceID:   p.StripePriceID,
		StripeProductID: p.StripeProductID,
	}
}

func toAdminPlanView(p model.PricingPlan) AdminPlanView {
	return AdminPlanView{
		ID:              p.ID.String(),
		Key:             p.Key,
		Type:            p.Type,
		Name:            p.Name,
		NameFa:          p.NameFa,
		Description:     p.Description,
		DescriptionFa:   p.DescriptionFa,
		PriceCents:      p.PriceCents,
		Currency:        p.Currency,
		Interval:        p.Interval,
		SessionsCount:   p.SessionsCount,
		DiscountBps:     p.DiscountBps,
		ValidityDays:    p.ValidityDays,
		Active:          p.Active,
		StripeProductID: p.StripeProductID,
		StripePriceID:   p.StripePriceID,
		StripeSyncedAt:  p.StripeSyncedAt,
		CreatedAt:       p.CreatedAt,
		UpdatedAt:       p.UpdatedAt,
	}
}

// GetPricing returns the public catalog of plans, packages, and tier rules.
func (s *Service) GetPricing(ctx context.Context) (PublicPricing, error) {
	var rows []model.PricingPlan
	if err := s.db.WithContext(ctx).Where("active = ?", true).Order("type, key").Find(&rows).Error; err != nil {
		return PublicPricing{}, s.store("pricing_list", err)
	}

	cfg := s.LoadPricingConfig(ctx)
	res := PublicPricing{
		Plans:             []PublicPlan{},
		Packages:          []PublicPlan{},
		SessionPriceCents: cfg.ListSessionPriceCents,
		Currency:          cfg.Currency,
		TierDiscounts:     cfg.TierDiscounts,
		TierMaxPrices:     cfg.TierMaxPrices,
	}

	for _, p := range rows {
		pub := toPublicPlan(p)
		switch p.Type {
		case "plan":
			res.Plans = append(res.Plans, pub)
		case "package":
			res.Packages = append(res.Packages, pub)
		case "session":
			res.SessionPriceCents = int64(p.PriceCents)
		}
	}

	if res.SessionPriceCents <= 0 {
		res.SessionPriceCents = cfg.ListSessionPriceCents
	}
	if res.SessionPriceCents <= 0 {
		res.SessionPriceCents = domain.ListSessionPriceCents
	}

	if res.TierMaxPrices == nil {
		res.TierMaxPrices = make(map[string]int64)
	}
	if res.TierMaxPrices[domain.TierStandard] <= 0 {
		res.TierMaxPrices[domain.TierStandard] = res.SessionPriceCents
	}
	if res.TierMaxPrices[domain.TierReduced] <= 0 {
		disc := res.TierDiscounts[domain.TierReduced]
		if disc <= 0 {
			disc = 2000
		}
		res.TierMaxPrices[domain.TierReduced] = res.SessionPriceCents - ((res.SessionPriceCents*disc + 9999) / 10000)
	}
	if res.TierMaxPrices[domain.TierSliding] <= 0 {
		disc := res.TierDiscounts[domain.TierSliding]
		if disc <= 0 {
			disc = 4000
		}
		res.TierMaxPrices[domain.TierSliding] = res.SessionPriceCents - ((res.SessionPriceCents*disc + 9999) / 10000)
	}
	return res, nil
}

// GetAdminPricing returns all plans, packages, and rate rules for admin management.
func (s *Service) GetAdminPricing(ctx context.Context) (AdminPricingView, error) {
	var rows []model.PricingPlan
	if err := s.db.WithContext(ctx).Order("type, key").Find(&rows).Error; err != nil {
		return AdminPricingView{}, s.store("admin_pricing_list", err)
	}

	cfg := s.LoadPricingConfig(ctx)
	stripeConfigured := false
	if gw, err := s.registry.Resolve(ctx, billing.GatewayStripe); err == nil && gw != nil {
		stripeConfigured = gw.Enabled(ctx)
	}

	res := AdminPricingView{
		Plans:             []AdminPlanView{},
		Packages:          []AdminPlanView{},
		Rates:             []AdminPlanView{},
		SessionPriceCents: cfg.ListSessionPriceCents,
		Currency:          cfg.Currency,
		PlatformFeeBps:    cfg.PlatformFeeBps,
		TierDiscounts:     cfg.TierDiscounts,
		TierMaxPrices:     cfg.TierMaxPrices,
		StripeConfigured:  stripeConfigured,
	}

	for _, p := range rows {
		adm := toAdminPlanView(p)
		switch p.Type {
		case "plan":
			res.Plans = append(res.Plans, adm)
		case "package":
			res.Packages = append(res.Packages, adm)
		default:
			res.Rates = append(res.Rates, adm)
		}
	}
	return res, nil
}

// UpdatePricingPlan applies an administrative patch to a plan or package.
func (s *Service) UpdatePricingPlan(ctx context.Context, id uuid.UUID, patch UpdatePlanPatch) (*AdminPlanView, error) {
	var p model.PricingPlan
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, s.store("plan_find", err)
	}

	updates := map[string]any{"updated_at": s.now()}
	if patch.Name != nil && strings.TrimSpace(*patch.Name) != "" {
		updates["name"] = strings.TrimSpace(*patch.Name)
		p.Name = strings.TrimSpace(*patch.Name)
	}
	if patch.NameFa != nil {
		updates["name_fa"] = strings.TrimSpace(*patch.NameFa)
		p.NameFa = strings.TrimSpace(*patch.NameFa)
	}
	if patch.Description != nil {
		updates["description"] = strings.TrimSpace(*patch.Description)
		p.Description = strings.TrimSpace(*patch.Description)
	}
	if patch.DescriptionFa != nil {
		updates["description_fa"] = strings.TrimSpace(*patch.DescriptionFa)
		p.DescriptionFa = strings.TrimSpace(*patch.DescriptionFa)
	}
	if patch.PriceCents != nil && *patch.PriceCents >= 0 {
		updates["price_cents"] = *patch.PriceCents
		p.PriceCents = *patch.PriceCents
	}
	if patch.DiscountBps != nil && *patch.DiscountBps >= 0 && *patch.DiscountBps <= 10000 {
		updates["discount_bps"] = *patch.DiscountBps
		p.DiscountBps = *patch.DiscountBps
	}
	if patch.SessionsCount != nil && *patch.SessionsCount > 0 {
		updates["sessions_count"] = *patch.SessionsCount
		p.SessionsCount = *patch.SessionsCount
	}
	if patch.ValidityDays != nil && *patch.ValidityDays >= 0 {
		updates["validity_days"] = *patch.ValidityDays
		p.ValidityDays = *patch.ValidityDays
	}
	if patch.Active != nil {
		updates["active"] = *patch.Active
		p.Active = *patch.Active
	}
	// A synced Stripe Price fixes the amount Stripe charges. When what the plan
	// costs changes, that Price no longer matches, so it is dropped until the
	// next sync and checkout uses the plan's own amount (the price shown is
	// the price charged).
	_, priceChanged := updates["price_cents"]
	_, countChanged := updates["sessions_count"]
	_, discountChanged := updates["discount_bps"]
	if p.StripePriceID != nil && (priceChanged || countChanged || discountChanged) {
		updates["stripe_price_id"] = nil
		p.StripePriceID = nil
	}

	if err := s.db.WithContext(ctx).Model(&p).Updates(updates).Error; err != nil {
		return nil, s.store("plan_update", err)
	}

	if p.Type == "session" && patch.PriceCents != nil && *patch.PriceCents > 0 {
		cfg := s.LoadPricingConfig(ctx)
		cfg.ListSessionPriceCents = int64(*patch.PriceCents)
		if raw, err := json.Marshal(cfg); err == nil {
			_ = s.db.WithContext(ctx).Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value_json", "updated_at"}),
			}).Create(&model.SystemSetting{
				Key:       pricingConfigKey,
				ValueJSON: datatypes.JSON(raw),
				UpdatedAt: s.now(),
			}).Error
		}
	}

	view := toAdminPlanView(p)
	return &view, nil
}

// SyncPricingPlan syncs a single plan or package to Stripe.
func (s *Service) SyncPricingPlan(ctx context.Context, id uuid.UUID) (*AdminPlanView, error) {
	var p model.PricingPlan
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, s.store("plan_find", err)
	}

	gw, err := s.registry.Resolve(ctx, billing.GatewayStripe)
	if err != nil {
		return nil, billing.ErrGatewayUnavailable
	}
	syncer, ok := gw.(billing.PlanSyncer)
	if !ok {
		return nil, billing.ErrNotConfigured
	}

	existingProd := ""
	if p.StripeProductID != nil {
		existingProd = *p.StripeProductID
	}
	existingPrice := ""
	if p.StripePriceID != nil {
		existingPrice = *p.StripePriceID
	}

	isRecurring := p.Type == "plan" && p.Interval != nil && *p.Interval != ""
	interval := "month"
	if p.Interval != nil && *p.Interval != "" {
		interval = *p.Interval
	}

	res, err := syncer.SyncPlan(ctx, billing.PlanSyncItem{
		Key:               p.Key,
		Type:              p.Type,
		Name:              p.Name,
		Description:       p.Description,
		AmountCents:       int64(p.PriceCents),
		Currency:          p.Currency,
		Recurring:         isRecurring,
		Interval:          interval,
		ExistingProductID: existingProd,
		ExistingPriceID:   existingPrice,
		Metadata: map[string]string{
			"plan_id": p.ID.String(),
		},
	})
	if err != nil {
		return nil, err
	}

	now := s.now()
	p.StripeProductID = &res.ProductID
	p.StripePriceID = &res.PriceID
	p.StripeSyncedAt = &now
	p.UpdatedAt = now

	if err := s.db.WithContext(ctx).Model(&p).Updates(map[string]any{
		"stripe_product_id": res.ProductID,
		"stripe_price_id":   res.PriceID,
		"stripe_synced_at":  now,
		"updated_at":        now,
	}).Error; err != nil {
		return nil, s.store("plan_save_stripe", err)
	}

	view := toAdminPlanView(p)
	return &view, nil
}

// SyncAllPricingPlans syncs every active plan and package to Stripe.
func (s *Service) SyncAllPricingPlans(ctx context.Context) ([]AdminPlanView, error) {
	var rows []model.PricingPlan
	if err := s.db.WithContext(ctx).Where("active = ?", true).Order("type, key").Find(&rows).Error; err != nil {
		return nil, s.store("plans_find", err)
	}

	out := make([]AdminPlanView, 0, len(rows))
	for _, p := range rows {
		view, err := s.SyncPricingPlan(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

// UpdateTierConfig saves changes to budget tier discounts, match caps, and platform fees.
func (s *Service) UpdateTierConfig(ctx context.Context, patch TierConfigPatch) error {
	cfg := s.LoadPricingConfig(ctx)
	if patch.SessionPriceCents != nil && *patch.SessionPriceCents > 0 {
		cfg.ListSessionPriceCents = *patch.SessionPriceCents
		_ = s.db.WithContext(ctx).Model(&model.PricingPlan{}).
			Where("type = ? AND active = ?", "session", true).
			Updates(map[string]any{
				"price_cents": int32(*patch.SessionPriceCents),
				"updated_at":  s.now(),
			}).Error
	}
	// The platform fee is fixed in code (every split uses domain.PlatformFeeBps);
	// a different value is refused rather than stored and never charged.
	if patch.PlatformFeeBps != nil && *patch.PlatformFeeBps != domain.PlatformFeeBps {
		return ErrInvalid
	}
	// Every override must be one the charges will apply.
	for k, v := range patch.TierDiscounts {
		if _, known := domain.TierDiscountBps[k]; !known || v < 0 || v > 10_000 {
			return ErrInvalid
		}
	}
	for k, v := range patch.TierMaxPrices {
		if _, known := domain.TierDiscountBps[k]; !known || v <= 0 || v > domain.MaxTierPriceCents {
			return ErrInvalid
		}
	}
	tiers := domain.DefaultTiers().With(cfg.TierDiscounts, cfg.TierMaxPrices).With(patch.TierDiscounts, patch.TierMaxPrices)
	cfg.TierDiscounts = tiers.DiscountBps
	cfg.TierMaxPrices = tiers.MaxPriceCents
	cfg.PlatformFeeBps = domain.PlatformFeeBps

	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}

	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value_json", "updated_at"}),
	}).Create(&model.SystemSetting{
		Key:       pricingConfigKey,
		ValueJSON: datatypes.JSON(raw),
		UpdatedAt: s.now(),
	}).Error
}

// ActiveCarePlan returns the active subscription plan, or falls back to the domain default.
func (s *Service) ActiveCarePlan(ctx context.Context) model.PricingPlan {
	var p model.PricingPlan
	if err := s.db.WithContext(ctx).Where("key = ? AND active = ?", "care_monthly", true).Take(&p).Error; err == nil {
		return p
	}
	month := "month"
	return model.PricingPlan{
		Key:           domain.CarePlan.ID,
		Type:          "plan",
		Name:          "RONAS Care Monthly",
		PriceCents:    int32(domain.CarePlan.PriceCents),
		Currency:      domain.CarePlan.Currency,
		Interval:      &month,
		SessionsCount: int32(domain.CarePlan.SessionsPerPeriod),
		Active:        true,
	}
}

// ActivePackage returns the active 4-session package, or falls back to the domain default.
func (s *Service) ActivePackage(ctx context.Context) model.PricingPlan {
	var p model.PricingPlan
	if err := s.db.WithContext(ctx).Where("key = ? AND active = ?", "package_4", true).Take(&p).Error; err == nil {
		return p
	}
	return model.PricingPlan{
		Key:           "package_4",
		Type:          "package",
		Name:          "4-Session Package",
		PriceCents:    18000,
		Currency:      "USD",
		SessionsCount: domain.PackageSessions,
		DiscountBps:   domain.PackageDiscountBps,
		ValidityDays:  domain.PackageValidityDays,
		Active:        true,
	}
}

// ActiveSingleSession returns the active single session plan, or falls back to the domain default.
func (s *Service) ActiveSingleSession(ctx context.Context) model.PricingPlan {
	var p model.PricingPlan
	if err := s.db.WithContext(ctx).Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&p).Error; err == nil && p.PriceCents > 0 {
		return p
	}
	cfg := s.LoadPricingConfig(ctx)
	price := cfg.ListSessionPriceCents
	if price <= 0 {
		price = domain.ListSessionPriceCents
	}
	return model.PricingPlan{
		Key:           "single_session",
		Type:          "session",
		Name:          "Single Session",
		PriceCents:    int32(price),
		Currency:      cfg.Currency,
		SessionsCount: 1,
		DiscountBps:   0,
		Active:        true,
	}
}
