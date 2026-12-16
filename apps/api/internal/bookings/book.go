package bookings

import (
	"context"
	"errors"
	"fmt"
	"github.com/ronas/api/internal/pricing"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	domain "github.com/ronas/api/internal/domain/booking"
	"github.com/ronas/api/internal/domain/onboarding"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/validate"
	"gorm.io/gorm"
)

var (
	formats  = []string{"video", "audio", "chat"}
	payWiths = []string{"single", "package"}
	gateways = []string{billing.GatewayStripe, billing.GatewayPayPal, billing.GatewayManual}
)

// BookRequest is POST /bookings. Optional fields are pointers so an absent
// value takes its default and an empty or unknown one is invalid, as in the zod schema.
type BookRequest struct {
	TherapistID string
	StartsAtMs  int64
	Format      *string
	PayWith     *string
	AutoRenew   bool
	GiftCode    *string
	Gateway     *string
	// Locale is fa or en, already resolved by the handler.
	Locale string
}

// BookResult is the success body. CheckoutURL is set only when a checkout was
// started. GiftCreditCents is set only when a gift covered the whole session.
type BookResult struct {
	BookingID       uuid.UUID
	GiftCreditCents *int64
	CheckoutURL     string
	Gateway         string
}

type bookInput struct {
	therapistID uuid.UUID
	startsAtMs  int64
	format      string
	payWith     string
	autoRenew   bool
	giftCode    string
	gateway     string
	locale      string
}

func parseBook(req BookRequest) (bookInput, bool) {
	id, err := uuid.Parse(req.TherapistID)
	if err != nil || req.StartsAtMs <= 0 {
		return bookInput{}, false
	}
	in := bookInput{therapistID: id, startsAtMs: req.StartsAtMs, format: "video", payWith: "single", autoRenew: req.AutoRenew, locale: req.Locale}
	if req.Format != nil {
		if !validate.OneOf(*req.Format, formats) {
			return bookInput{}, false
		}
		in.format = *req.Format
	}
	if req.PayWith != nil {
		if !validate.OneOf(*req.PayWith, payWiths) {
			return bookInput{}, false
		}
		in.payWith = *req.PayWith
	}
	if req.GiftCode != nil {
		code := validate.Trim(*req.GiftCode)
		if !validate.Len(code, 0, 32) {
			return bookInput{}, false
		}
		in.giftCode = code
	}
	if req.Gateway != nil {
		if !validate.OneOf(*req.Gateway, gateways) {
			return bookInput{}, false
		}
		in.gateway = *req.Gateway
	}
	if in.locale != "en" {
		in.locale = "fa"
	}
	return in, true
}

// payPlan is everything a charge needs, worked out before any row is written.
// err is held back until the transaction knows the session is not covered by a
// prepaid credit: a client with credit never sees a gateway or gift error.
type payPlan struct {
	gw         billing.Gateway
	priceCents int64
	split      payments.PayoutSplit
	gift       *billing.GiftQuote
	err        error
}

func (s *Service) preparePayment(ctx context.Context, in bookInput, client model.ClientProfile, therapist model.TherapistProfile, email string) payPlan {
	var plan payPlan
	var err error
	rate := int64(therapist.SessionPriceCents)
	var singlePlan model.PricingPlan
	if err := s.db.WithContext(ctx).Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&singlePlan).Error; err == nil && singlePlan.PriceCents > 0 {
		rate = int64(singlePlan.PriceCents)
	} else if rate <= 0 {
		rate = payments.ListSessionPriceCents
	}
	// The admin pricing settings, the same ones the public pricing shows.
	tiers := pricing.Tiers(ctx, s.db)
	if in.payWith == "package" {
		packageBps := int64(payments.PackageDiscountBps)
		var pkgPlan model.PricingPlan
		if err := s.db.WithContext(ctx).Where("key = ? AND active = ?", "package_4", true).Take(&pkgPlan).Error; err == nil {
			packageBps = int64(pkgPlan.DiscountBps)
		}
		plan.priceCents, err = tiers.PackageSessionPrice(rate, client.BudgetTier, packageBps)
	} else {
		plan.priceCents, err = tiers.Apply(rate, client.BudgetTier)
	}
	if err == nil {
		plan.split, err = payments.ComputePayoutSplit(plan.priceCents, payments.PlatformFeeBps)
	}
	if err != nil {
		plan.err = s.store("price", err)
		return plan
	}

	gw, err := s.registry.Resolve(ctx, in.gateway)
	switch {
	case errors.Is(err, billing.ErrGatewayUnavailable):
		plan.err = billing.ErrGatewayUnavailable
		return plan
	case err != nil:
		plan.err = s.store("gateway_resolve", err)
		return plan
	}
	plan.gw = gw

	// A gift is credit someone bought for this client. The no-charge path
	// settles by transfer, so it returns before this and leaves the balance alone.
	if billing.ChargesNothing(gw.ID()) || in.giftCode == "" {
		return plan
	}
	// Not offered with a package: settling one credit instrument with another
	// would make a later refund ambiguous.
	if in.payWith == "package" {
		plan.err = &GiftRejectedError{Reason: "unavailable"}
		return plan
	}
	quoted, err := s.ledger.Quote(ctx, billing.GiftQuoteRequest{
		Code: in.giftCode, PriceCents: plan.priceCents, Currency: therapist.Currency, Email: email,
	})
	if err != nil {
		plan.err = s.store("gift_quote", err)
		return plan
	}
	if !quoted.OK {
		plan.err = &GiftRejectedError{Reason: quoted.Reason}
		return plan
	}
	quote := quoted.Quote
	plan.gift = &quote
	return plan
}

// credit is the prepaid credit a booking draws on. Subscription credit is
// spent before package credit.
type credit struct {
	subscriptionID *uuid.UUID
	packageID      *uuid.UUID
	priceCents     int64
}

// creditConsumed is true for a booking that has used its credit. A late client
// cancellation keeps it spent because the therapist is still paid.
const creditConsumed = `(status IN ('pending', 'confirmed', 'completed') OR (status = 'cancelled_by_client' AND late_cancelled))`

func (s *Service) pickCredit(tx *gorm.DB, client model.ClientProfile, therapist model.TherapistProfile, now time.Time) (*credit, error) {
	var sub model.Subscription
	err := tx.Where("client_id = ? AND status = ?", client.ID, "active").Take(&sub).Error
	switch {
	case err == nil:
		var used int64
		if err := tx.Model(&model.Booking{}).
			Where("subscription_id = ? AND "+creditConsumed+" AND created_at >= ?", sub.ID, sub.CurrentPeriodStart).
			Count(&used).Error; err != nil {
			return nil, err
		}
		if used < int64(sub.SessionsPerPeriod) {
			rate := int64(therapist.SessionPriceCents)
			var singlePlan model.PricingPlan
			if err := tx.Where("type = ? AND active = ?", "session", true).Order("created_at desc").Take(&singlePlan).Error; err == nil && singlePlan.PriceCents > 0 {
				rate = int64(singlePlan.PriceCents)
			} else if rate <= 0 {
				rate = payments.ListSessionPriceCents
			}
			price, err := pricing.Tiers(tx.Statement.Context, tx).Apply(rate, client.BudgetTier)
			if err != nil {
				return nil, err
			}
			id := sub.ID
			return &credit{subscriptionID: &id, priceCents: price}, nil
		}
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, err
	}

	var pkgs []model.SessionPackage
	if err := tx.Where("client_id = ? AND status = ? AND expires_at > ?", client.ID, "active", now).
		Find(&pkgs).Error; err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(pkgs))
	for i, p := range pkgs {
		ids[i] = p.ID
	}
	var counts []struct {
		PackageID uuid.UUID
		N         int
	}
	if err := tx.Raw(`SELECT package_id, COUNT(*) AS n FROM bookings WHERE package_id IN ? AND `+creditConsumed+` GROUP BY package_id`, ids).
		Scan(&counts).Error; err != nil {
		return nil, err
	}
	used := map[uuid.UUID]int{}
	for _, c := range counts {
		used[c.PackageID] = c.N
	}
	live := make([]payments.PackageCredit, len(pkgs))
	for i, p := range pkgs {
		u := used[p.ID]
		live[i] = payments.PackageCredit{
			ID: p.ID.String(), SessionsTotal: int(p.SessionsTotal), Used: u,
			Remaining:         payments.RemainingCredits(int(p.SessionsTotal), u),
			SessionPriceCents: int64(p.SessionPriceCents), Currency: p.Currency, ExpiresAt: p.ExpiresAt,
		}
	}
	next := payments.PickPackageForBooking(live, now)
	if next == nil {
		return nil, nil
	}
	id, err := uuid.Parse(next.ID)
	if err != nil {
		return nil, err
	}
	// Worth what the client paid for the credit, not today's list price.
	return &credit{packageID: &id, priceCents: next.SessionPriceCents}, nil
}

// newBooking builds a booking row. Money is checked to fit the integer column.
func newBooking(client model.ClientProfile, therapist model.TherapistProfile, startsAt time.Time, format string, durationMin int, price int64, split payments.PayoutSplit, now time.Time) (model.Booking, error) {
	p, err := cents32(price)
	if err != nil {
		return model.Booking{}, err
	}
	fee, err := cents32(split.PlatformFeeCents)
	if err != nil {
		return model.Booking{}, err
	}
	payout, err := cents32(split.TherapistPayoutCents)
	if err != nil {
		return model.Booking{}, err
	}
	return model.Booking{
		ID: uuid.New(), ClientID: client.ID, TherapistID: therapist.ID, StartsAt: startsAt,
		DurationMin: int32(durationMin), Format: format, Status: statusPending, PriceCents: p,
		Currency: therapist.Currency, PaymentStatus: "unpaid", PaymentProvider: "none", PayoutState: "none",
		PlatformFeeCents: fee, TherapistPayoutCents: payout, CreatedAt: now, UpdatedAt: now,
	}, nil
}

type placed struct {
	booking model.Booking
	// packageID is the pending package a charge or transfer will activate.
	packageID *uuid.UUID
	covered   bool
}

// Book creates a booking for the signed-in client with their selected therapist.
// startsAtMs must be one of the recomputed open slots. Payment order is
// subscription credit, else package credit, else a charge through the gateway.
func (s *Service) Book(ctx context.Context, userID uuid.UUID, req BookRequest) (BookResult, error) {
	in, ok := parseBook(req)
	if !ok {
		return BookResult{}, ErrInvalid
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return BookResult{}, err
	}
	// Clients book only the therapist they accepted from matching.
	if client.SelectedTherapistID == nil || *client.SelectedTherapistID != in.therapistID {
		return BookResult{}, ErrInvalid
	}
	therapist, err := s.approvedTherapist(ctx, in.therapistID)
	if errors.Is(err, ErrNotFound) {
		return BookResult{}, ErrInvalid
	}
	if err != nil {
		return BookResult{}, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Select("email").Where("id = ?", userID).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return BookResult{}, ErrUnauthorized
		}
		return BookResult{}, s.store("book_user", err)
	}

	now := s.now()
	open, err := s.openSlots(ctx, s.db, therapist, now)
	if err != nil {
		return BookResult{}, err
	}
	if _, ok := containsInstant(open, in.startsAtMs); !ok {
		return BookResult{}, ErrSlotTaken
	}
	startsAt := time.UnixMilli(in.startsAtMs).UTC()

	plan := s.preparePayment(ctx, in, client, therapist, user.Email)
	wantsPackage := in.payWith == "package"

	var out placed
	var verdict error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "client", client.ID); err != nil {
			return err
		}
		if err := lock(tx, "therapist", therapist.ID); err != nil {
			return err
		}
		// The slot is judged again under the lock, so two clients cannot both take it.
		open, err := s.openSlots(ctx, tx, therapist, now)
		if err != nil {
			return err
		}
		if _, ok := containsInstant(open, in.startsAtMs); !ok {
			verdict = ErrSlotTaken
			return nil
		}

		// Prepaid credit comes first, whatever the client picked.
		c, err := s.pickCredit(tx, client, therapist, now)
		if err != nil {
			return err
		}
		if c != nil {
			split, err := payments.ComputePayoutSplit(c.priceCents, payments.PlatformFeeBps)
			if err != nil {
				return err
			}
			b, err := newBooking(client, therapist, startsAt, in.format, domain.SessionDurationMin, c.priceCents, split, now)
			if err != nil {
				return err
			}
			b.Status, b.PaymentStatus = statusConfirmed, "covered"
			b.SubscriptionID, b.PackageID = c.subscriptionID, c.packageID
			if err := tx.Create(&b).Error; err != nil {
				return err
			}
			out = placed{booking: b, covered: true}
			return nil
		}

		if plan.err != nil {
			verdict = plan.err
			return nil
		}
		b, err := newBooking(client, therapist, startsAt, in.format, domain.SessionDurationMin, plan.priceCents, plan.split, now)
		if err != nil {
			return err
		}
		b.PaymentProvider = billing.StoredProvider(plan.gw.ID())
		if wantsPackage {
			var pkgPlan model.PricingPlan
			if err := tx.Where("key = ? AND active = ?", "package_4", true).Take(&pkgPlan).Error; err != nil {
				pkgPlan = model.PricingPlan{
					SessionsCount: payments.PackageSessions,
					DiscountBps:   payments.PackageDiscountBps,
					ValidityDays:  payments.PackageValidityDays,
				}
			}
			unit, err := cents32(plan.priceCents)
			if err != nil {
				return err
			}
			total, err := cents32(plan.priceCents * int64(pkgPlan.SessionsCount))
			if err != nil {
				return err
			}
			expiresAt := now.Add(time.Duration(pkgPlan.ValidityDays) * 24 * time.Hour)
			pkg := model.SessionPackage{
				ID: uuid.New(), ClientID: client.ID, TherapistID: therapist.ID,
				SessionsTotal: pkgPlan.SessionsCount, SessionPriceCents: unit, PriceCents: total,
				Currency: therapist.Currency, Status: "pending", AutoRenew: in.autoRenew,
				ExpiresAt: expiresAt, CreatedAt: now, UpdatedAt: now,
			}
			if err := tx.Create(&pkg).Error; err != nil {
				return err
			}
			b.PackageID = &pkg.ID
			out.packageID = &pkg.ID
		}
		if err := tx.Create(&b).Error; err != nil {
			return err
		}
		out.booking = b
		return nil
	})
	if err != nil {
		return BookResult{}, s.store("book_tx", err)
	}
	if verdict != nil {
		return BookResult{}, verdict
	}

	b := out.booking
	if out.covered {
		s.confirm(ctx, b, nil)
		s.payouts.PayCovered(ctx, b.ID.String())
		return BookResult{BookingID: b.ID}, nil
	}
	return s.charge(ctx, in, plan, client, therapist, user.Email, out, now)
}

// charge takes the booking from pending to confirmed or to a started checkout.
// The booking row already holds the slot; every failure here cancels it.
func (s *Service) charge(ctx context.Context, in bookInput, plan payPlan, client model.ClientProfile, therapist model.TherapistProfile, email string, out placed, now time.Time) (BookResult, error) {
	b := out.booking
	gw := plan.gw
	wantsPackage := in.payWith == "package"

	// Reserve the gift against this booking before the checkout is priced. The
	// hold is a compare-and-swap, so if the balance went elsewhere in between,
	// the client simply pays the full price.
	var giftCents int64
	if plan.gift != nil {
		held, err := s.ledger.Hold(ctx, billing.GiftHold{
			GiftCodeID: plan.gift.GiftCodeID, ClientID: client.ID, BookingID: b.ID, AmountCents: plan.gift.CreditCents,
		})
		if err != nil {
			s.abandon(ctx, b.ID, out.packageID)
			return BookResult{}, ErrPaymentFailed
		}
		if held {
			giftCents = plan.gift.CreditCents
		}
	}
	chargeCents := plan.priceCents - giftCents

	// The gift covers the whole session: nothing to charge, so confirm it here.
	if giftCents > 0 && chargeCents == 0 {
		gift32, err := cents32(giftCents)
		if err != nil {
			s.abandon(ctx, b.ID, out.packageID)
			return BookResult{}, s.store("gift_amount", err)
		}
		extra := map[string]any{"payment_status": "paid", "payment_provider": "none", "gift_credit_cents": gift32}
		s.confirm(ctx, b, extra)
		if err := s.ledger.Settle(ctx, b.ID); err != nil {
			_ = s.store("gift_settle", err)
		}
		// The gifter's money is already in; the therapist's full share moves
		// the way a prepaid credit's does.
		s.payouts.PayCovered(ctx, b.ID.String())
		return BookResult{BookingID: b.ID, GiftCreditCents: &giftCents}, nil
	}

	checkout := billing.Checkout{
		Kind: billing.KindSession, BookingID: b.ID.String(), ClientEmail: email,
		ClientID: client.ID.String(), CustomerID: deref(client.StripeCustomerID),
		Description:          fmt.Sprintf("Therapy session — %d min", domain.SessionDurationMin),
		AmountCents:          chargeCents,
		Currency:             therapist.Currency,
		PlatformFeeCents:     plan.split.PlatformFeeCents,
		TherapistPayoutCents: plan.split.TherapistPayoutCents,
		AutoRenew:            in.autoRenew && wantsPackage,
		Locale:               in.locale,
		SuccessURL:           fmt.Sprintf("%s/%s/dashboard?paid=1", s.baseURL, in.locale),
		CancelURL: fmt.Sprintf("%s/%s/book?plan=%s&slot=%d&format=%s", s.baseURL, in.locale,
			url.QueryEscape(in.payWith), in.startsAtMs, url.QueryEscape(in.format)),
		ExpiresAt: now.Add(CheckoutHoldTTL),
	}
	if wantsPackage && out.packageID != nil {
		var pkgPlan model.PricingPlan
		sessionsCount := int64(payments.PackageSessions)
		if err := s.db.WithContext(ctx).Where("key = ? AND active = ?", "package_4", true).Take(&pkgPlan).Error; err == nil {
			sessionsCount = int64(pkgPlan.SessionsCount)
			if client.BudgetTier == "standard" && pkgPlan.StripePriceID != nil {
				checkout.PriceID = *pkgPlan.StripePriceID
			}
		}
		checkout.Kind = billing.KindPackage
		checkout.PackageID = out.packageID.String()
		checkout.AmountCents = plan.priceCents * sessionsCount
		checkout.Description = fmt.Sprintf("Therapy package — %d sessions", sessionsCount)
	}
	// A destination charge sends the therapist's share straight to their payout
	// account. A part-gifted session cannot ride one: the therapist is owed their
	// full share while the card is charged less.
	if !wantsPackage && giftCents == 0 && therapist.PayoutsEnabled && therapist.StripeAccountID != nil {
		checkout.PayoutAccountID = *therapist.StripeAccountID
	}

	if gw.ID() == billing.GatewayManual {
		if b.StartsAt.Before(now.Add(TransferLeadTime)) {
			s.abandon(ctx, b.ID, out.packageID)
			return BookResult{}, ErrTransferTooSoon
		}
		unpaid, err := UnpaidTransfers(ctx, s.db, client.ID, now)
		if err != nil {
			s.abandon(ctx, b.ID, out.packageID)
			return BookResult{}, s.store("unpaid_transfers", err)
		}
		if unpaid >= MaxUnpaidTransfers {
			s.abandon(ctx, b.ID, out.packageID)
			return BookResult{}, ErrUnpaidLimit
		}
	}

	res, err := gw.CreateCheckout(ctx, checkout)
	if err != nil {
		// Release the held slot, package, and any gift credit. No details are logged.
		s.abandon(ctx, b.ID, out.packageID)
		if errors.Is(err, billing.ErrGatewayUnavailable) {
			return BookResult{}, billing.ErrGatewayUnavailable
		}
		return BookResult{}, ErrPaymentFailed
	}

	s.saveCustomer(ctx, client, res.CustomerID)
	if res.Confirmed {
		// No charge: the booking is confirmed and left unpaid, which is what
		// the payment page quotes. A package stays pending until it is paid.
		s.confirm(ctx, b, noChargeExtra(gw.ID()))
		if in.autoRenew && wantsPackage {
			if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("id = ?", client.ID).
				Updates(map[string]any{"auto_renew_opt_in": true, "updated_at": s.now()}).Error; err != nil {
				_ = s.store("auto_renew_consent", err)
			}
		}
		return BookResult{BookingID: b.ID}, nil
	}
	if res.CheckoutURL == "" {
		s.abandon(ctx, b.ID, out.packageID)
		return BookResult{}, ErrPaymentFailed
	}

	gift32, err := cents32(giftCents)
	if err != nil {
		s.abandon(ctx, b.ID, out.packageID)
		return BookResult{}, s.store("gift_amount", err)
	}
	updates := map[string]any{"gift_credit_cents": gift32, "updated_at": s.now()}
	bookingCol, packageCol := billing.ProviderColumns(gw.ID())
	if bookingCol != "" && res.ProviderRef != "" {
		updates[bookingCol] = res.ProviderRef
	}
	storeErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Booking{}).Where("id = ?", b.ID).Updates(updates).Error; err != nil {
			return err
		}
		if out.packageID != nil && packageCol != "" && res.ProviderRef != "" {
			return tx.Model(&model.SessionPackage{}).Where("id = ?", *out.packageID).
				Updates(map[string]any{packageCol: res.ProviderRef, "updated_at": s.now()}).Error
		}
		return nil
	})
	if storeErr != nil {
		s.abandon(ctx, b.ID, out.packageID)
		return BookResult{}, s.store("checkout_ref", storeErr)
	}
	return BookResult{BookingID: b.ID, CheckoutURL: res.CheckoutURL, Gateway: gw.ID()}, nil
}

// confirm marks a booking confirmed, with the extra columns, and gives it a room.
func (s *Service) confirm(ctx context.Context, b model.Booking, extra map[string]any) {
	updates := map[string]any{"status": statusConfirmed, "updated_at": s.now()}
	for k, v := range extra {
		updates[k] = v
	}
	if url := s.createRoom(ctx, b.StartsAt, int(b.DurationMin), b.Format); url != nil {
		updates["video_room_url"] = *url
	}
	if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ?", b.ID).Updates(updates).Error; err != nil {
		_ = s.store("confirm", err)
		return
	}
	s.calendar.Sync(ctx, b.ID)
}

// abandon releases a booking that never reached a checkout: the slot, the
// held package, and any gift credit. It runs even if the request was cancelled.
func (s *Service) abandon(ctx context.Context, bookingID uuid.UUID, packageID *uuid.UUID) {
	bg := context.WithoutCancel(ctx)
	now := s.now()
	if err := s.db.WithContext(bg).Model(&model.Booking{}).Where("id = ?", bookingID).
		Updates(map[string]any{"status": "cancelled_by_client", "updated_at": now}).Error; err != nil {
		_ = s.store("abandon_booking", err)
	}
	if err := s.ledger.Release(bg, bookingID); err != nil {
		_ = s.store("abandon_gift", err)
	}
	if packageID != nil {
		if err := s.db.WithContext(bg).Model(&model.SessionPackage{}).Where("id = ?", *packageID).
			Updates(map[string]any{"status": "cancelled", "updated_at": now}).Error; err != nil {
			_ = s.store("abandon_package", err)
		}
	}
}

// IntroRequest is POST /bookings/intro.
type IntroRequest struct {
	TherapistID string
	StartsAtMs  int64
	Format      *string
}

// BookIntro books the free 15-minute intro. It is confirmed at once with no
// price, no payout, and no gateway. A client gets one live intro: a cancelled
// one hands the offer back.
func (s *Service) BookIntro(ctx context.Context, userID uuid.UUID, req IntroRequest) (uuid.UUID, error) {
	therapistID, err := uuid.Parse(req.TherapistID)
	if err != nil || req.StartsAtMs <= 0 {
		return uuid.Nil, ErrInvalid
	}
	format := "video"
	if req.Format != nil {
		if !validate.OneOf(*req.Format, formats) {
			return uuid.Nil, ErrInvalid
		}
		format = *req.Format
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return uuid.Nil, err
	}
	if client.SelectedTherapistID == nil || *client.SelectedTherapistID != therapistID {
		return uuid.Nil, ErrInvalid
	}
	used, err := s.introUsed(s.db.WithContext(ctx), client.ID)
	if err != nil {
		return uuid.Nil, s.store("intro_lookup", err)
	}
	if used {
		return uuid.Nil, ErrIntroUsed
	}
	therapist, err := s.approvedTherapist(ctx, therapistID)
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, ErrInvalid
	}
	if err != nil {
		return uuid.Nil, err
	}

	now := s.now()
	// The intro starts at the top of an open slot and simply ends earlier, so
	// the same server-side slot check applies.
	open, err := s.openSlots(ctx, s.db, therapist, now)
	if err != nil {
		return uuid.Nil, err
	}
	if _, ok := containsInstant(open, req.StartsAtMs); !ok {
		return uuid.Nil, ErrSlotTaken
	}
	startsAt := time.UnixMilli(req.StartsAtMs).UTC()

	var booking model.Booking
	var verdict error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "client", client.ID); err != nil {
			return err
		}
		if err := lock(tx, "therapist", therapist.ID); err != nil {
			return err
		}
		used, err := s.introUsed(tx, client.ID)
		if err != nil {
			return err
		}
		if used {
			verdict = ErrIntroUsed
			return nil
		}
		open, err := s.openSlots(ctx, tx, therapist, now)
		if err != nil {
			return err
		}
		if _, ok := containsInstant(open, req.StartsAtMs); !ok {
			verdict = ErrSlotTaken
			return nil
		}
		b, err := newBooking(client, therapist, startsAt, format, onboarding.IntroSessionDurationMin, 0, payments.PayoutSplit{}, now)
		if err != nil {
			return err
		}
		b.Status, b.PaymentStatus, b.IsIntroSession = statusConfirmed, "covered", true
		if err := tx.Create(&b).Error; err != nil {
			return err
		}
		booking = b
		return nil
	})
	if err != nil {
		return uuid.Nil, s.store("intro_tx", err)
	}
	if verdict != nil {
		return uuid.Nil, verdict
	}
	s.provisionRoom(ctx, booking.ID, booking.StartsAt, int(booking.DurationMin), booking.Format)
	s.calendar.Sync(ctx, booking.ID)
	return booking.ID, nil
}

// introUsed is true while the client holds, or has taken, their intro. A
// cancelled intro does not count.
func (s *Service) introUsed(db *gorm.DB, clientID uuid.UUID) (bool, error) {
	var n int64
	err := db.Model(&model.Booking{}).
		Where("client_id = ? AND is_intro_session = ? AND status IN ?", clientID, true,
			[]string{statusPending, statusConfirmed, "completed"}).
		Count(&n).Error
	return n > 0, err
}

// Reschedule moves a confirmed booking to another open slot with the same
// therapist. Payment is unchanged. A new room is created for the new time and
// both reminder timestamps are cleared so the reminders fire again.
func (s *Service) Reschedule(ctx context.Context, userID uuid.UUID, bookingID string, startsAtMs int64) error {
	id, err := uuid.Parse(bookingID)
	if err != nil || startsAtMs <= 0 {
		return ErrInvalid
	}
	var client model.ClientProfile
	clientErr := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&client).Error
	if clientErr != nil && !errors.Is(clientErr, gorm.ErrRecordNotFound) {
		return s.store("reschedule_client", clientErr)
	}
	var booking model.Booking
	bookErr := s.db.WithContext(ctx).Where("id = ?", id).Take(&booking).Error
	if bookErr != nil && !errors.Is(bookErr, gorm.ErrRecordNotFound) {
		return s.store("reschedule_booking", bookErr)
	}
	// A missing booking, a missing profile, and someone else's booking read the same.
	if clientErr != nil || bookErr != nil || booking.ClientID != client.ID {
		return ErrUnauthorized
	}
	now := s.now()
	if booking.Status != statusConfirmed || !booking.StartsAt.After(now) {
		return ErrTooLate
	}
	// A booking moves only while its therapist is still approved: a suspended or
	// re-vetting therapist takes no new session time, as with a new booking.
	therapist, err := s.approvedTherapist(ctx, booking.TherapistID)
	if err != nil {
		return err
	}
	// Inside the cancellation window a session cannot move: moving it out and
	// then cancelling would turn a late (unrefunded) cancellation into a
	// refunded one.
	if domain.IsLateCancellation(booking.StartsAt, int(therapist.CancellationWindowHours), now) {
		return ErrTooLate
	}

	open, err := s.openSlots(ctx, s.db, therapist, now)
	if err != nil {
		return err
	}
	startsAt, ok := containsInstant(open, startsAtMs)
	if !ok {
		return ErrSlotTaken
	}
	roomURL := s.createRoom(ctx, startsAt, int(booking.DurationMin), booking.Format)

	var verdict error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "therapist", therapist.ID); err != nil {
			return err
		}
		open, err := s.openSlots(ctx, tx, therapist, now)
		if err != nil {
			return err
		}
		if _, ok := containsInstant(open, startsAtMs); !ok {
			verdict = ErrSlotTaken
			return nil
		}
		res := tx.Model(&model.Booking{}).Where("id = ? AND status = ?", booking.ID, statusConfirmed).
			Updates(map[string]any{
				"starts_at": startsAt, "video_room_url": roomURL,
				"reminder_24h_sent_at": nil, "reminder_1h_sent_at": nil, "updated_at": s.now(),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			verdict = ErrTooLate
		}
		return nil
	})
	if err != nil {
		return s.store("reschedule_tx", err)
	}
	if verdict == nil {
		// The old events are removed and the new time is pushed.
		s.calendar.Resync(ctx, booking.ID)
	}
	return verdict
}

// Cancel cancels a booking for its client or its therapist. Inside the
// therapist's window a client cancel keeps the payment and sets lateCancelled.
// Any other cancel asks the gateway for a refund and the ledger for a gift
// release. A failed refund leaves the booking untouched.
func (s *Service) Cancel(ctx context.Context, userID uuid.UUID, role, bookingID string) error {
	id, err := uuid.Parse(bookingID)
	if err != nil {
		return ErrInvalid
	}
	var verdict error
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// NO KEY UPDATE serializes two cancels of one booking without blocking
		// the ledger's foreign-key checks on the same row.
		var b model.Booking
		if err := tx.Clauses(forNoKeyUpdate).Where("id = ?", id).Take(&b).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				verdict = ErrNotFound
				return nil
			}
			return err
		}
		now := s.now()

		// Only a participant may cancel; the status records who did. A booking the
		// caller is not in reads exactly like one that does not exist, and that is
		// decided before anything about the booking (its time, its state) is told.
		var status string
		late := false
		switch role {
		case "client":
			var client model.ClientProfile
			if err := tx.Where("user_id = ?", userID).Take(&client).Error; err != nil || client.ID != b.ClientID {
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				verdict = ErrNotFound
				return nil
			}
			status = "cancelled_by_client"
			var t model.TherapistProfile
			window := int32(24)
			if err := tx.Select("cancellation_window_hours").Where("id = ?", b.TherapistID).Take(&t).Error; err == nil {
				window = t.CancellationWindowHours
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			late = domain.IsLateCancellation(b.StartsAt, int(window), now)
		case "therapist":
			var t model.TherapistProfile
			if err := tx.Where("user_id = ?", userID).Take(&t).Error; err != nil || t.ID != b.TherapistID {
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				verdict = ErrNotFound
				return nil
			}
			status = "cancelled_by_therapist"
		default:
			verdict = ErrNotFound
			return nil
		}
		if !b.StartsAt.After(now) {
			verdict = ErrTooLate
			return nil
		}

		switch b.Status {
		case statusPending, statusConfirmed:
		case "cancelled_by_client", "cancelled_by_therapist":
			return nil // already cancelled: nothing to refund twice
		default:
			verdict = ErrInvalid
			return nil
		}

		paymentStatus := b.PaymentStatus
		payoutState := gorm.Expr("payout_state")
		if !late {
			refunded, err := s.refund(ctx, b)
			if err != nil {
				verdict = err
				return nil
			}
			// Gift credit goes back on the code, whether it was only held for an
			// unpaid booking or already spent. A subscription credit needs no
			// equivalent: cancelled bookings do not count as used.
			if err := s.ledger.Release(ctx, b.ID); err != nil {
				return err
			}
			if refunded || (b.GiftCreditCents > 0 && b.PaymentStatus == "paid") {
				paymentStatus = "refunded"
			}
			// A payout recorded as owed is withdrawn with the refund.
			payoutState = gorm.Expr("CASE WHEN payout_state = 'owed' THEN 'none' ELSE payout_state END")
		}
		return tx.Model(&model.Booking{}).Where("id = ? AND status IN ?", b.ID, []string{statusPending, statusConfirmed}).
			Updates(map[string]any{
				"status": status, "payment_status": paymentStatus, "late_cancelled": late, "payout_state": payoutState, "updated_at": now,
			}).Error
	})
	if err != nil {
		return s.store("cancel_tx", err)
	}
	if verdict == nil {
		// Removal is idempotent, so an already-cancelled booking is harmless.
		s.calendar.Remove(ctx, id)
	}
	return verdict
}

// refund asks the gateway that took the money to return it. It reports whether
// a charge was refunded. A paid booking is refunded in full; a prepaid or gift
// payout transfer is reversed. Nothing is called when there is nothing to return.
func (s *Service) refund(ctx context.Context, b model.Booking) (bool, error) {
	ref := billing.PaymentRef(b.PaymentProvider, b.StripePaymentIntentID, b.PayPalCaptureID)
	charged := b.PaymentStatus == "paid" && (ref != "" || b.PaymentProvider == billing.GatewayManual)
	transfer := ""
	if b.StripeTransferID != nil && (b.PaymentStatus == "covered" || b.GiftCreditCents > 0) {
		transfer = *b.StripeTransferID
	}
	if !charged && transfer == "" {
		return false, nil
	}
	if !charged {
		ref = ""
	}
	target := billing.RefundGateway(b.PaymentProvider, transfer != "")
	gw, ok := s.registry.Get(target)
	if !ok {
		return false, ErrRefundFailed
	}
	if err := gw.Refund(ctx, billing.RefundRequest{
		BookingID: b.ID.String(), PaymentRef: ref, TransferRef: transfer, Currency: b.Currency,
	}); err != nil {
		return false, ErrRefundFailed
	}
	return charged, nil
}
