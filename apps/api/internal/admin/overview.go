package admin

import (
	"context"
	"time"

	"github.com/ronas/api/internal/domain/roles"
)

// Overview is the numbers the admin cockpit opens on. Every field is a count,
// so nothing clinical or personal leaves the database through it.
type Overview struct {
	Accounts  AccountCounts   `json:"accounts"`
	Therapist TherapistCounts `json:"therapists"`
	Bookings  BookingCounts   `json:"bookings"`
	Care      CareCounts      `json:"care"`
	Billing   BillingCounts   `json:"billing"`
}

// AccountCounts is the people on the platform, by role.
type AccountCounts struct {
	Clients       int64 `json:"clients"`
	Therapists    int64 `json:"therapists"`
	Staff         int64 `json:"staff"`
	NewLast7Days  int64 `json:"newLast7Days"`
	NewLast30Days int64 `json:"newLast30Days"`
}

// TherapistCounts is the vetting pipeline. Awaiting is every therapist whose
// decision is still open (pending or in review).
type TherapistCounts struct {
	Pending       int64 `json:"pending"`
	InReview      int64 `json:"inReview"`
	Approved      int64 `json:"approved"`
	Rejected      int64 `json:"rejected"`
	Awaiting      int64 `json:"awaiting"`
	PayoutsNotSet int64 `json:"payoutsNotSet"`
}

// BookingCounts is the schedule from now.
type BookingCounts struct {
	UpcomingConfirmed int64 `json:"upcomingConfirmed"`
	Next7Days         int64 `json:"next7Days"`
	Completed30Days   int64 `json:"completed30Days"`
	Cancelled30Days   int64 `json:"cancelled30Days"`
}

// CareCounts is the supportive-guidance queue: threads whose newest message is
// from a client are waiting for the care team.
type CareCounts struct {
	Threads          int64 `json:"threads"`
	AwaitingReply    int64 `json:"awaitingReply"`
	OpenReports      int64 `json:"openReports"`
	CrisisFlagged30d int64 `json:"crisisFlagged30d"`
	// OpenSafety is the number of safety follow-ups no one has closed.
	OpenSafety int64 `json:"openSafety"`
}

// BillingCounts is what needs a money decision.
type BillingCounts struct {
	ActiveGiftCodes     int64 `json:"activeGiftCodes"`
	ActiveSubscriptions int64 `json:"activeSubscriptions"`
	PayoutsOwed         int64 `json:"payoutsOwed"`
	// PaymentIssues are sessions whose money went back or is contested (a
	// provider refund or chargeback) while the session still stands, or whose
	// payout is held for a dispute.
	PaymentIssues int64 `json:"paymentIssues"`
	// AwaitingTransfer are upcoming sessions waiting for a bank transfer.
	AwaitingTransfer int64 `json:"awaitingTransfer"`
}

// Overview counts the platform. One round trip per group; each is a plain
// aggregate, so it stays cheap at the sizes this platform runs at.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	var out Overview
	now := s.now()
	week := now.AddDate(0, 0, -7)
	month := now.AddDate(0, 0, -30)
	db := s.db.WithContext(ctx)

	var accounts struct {
		Clients, Therapists, Staff, Week, Month int64
	}
	err := db.Raw(`
		SELECT
			COUNT(*) FILTER (WHERE role = ?)                 AS clients,
			COUNT(*) FILTER (WHERE role = ?)                 AS therapists,
			COUNT(*) FILTER (WHERE role IN (?, ?))           AS staff,
			COUNT(*) FILTER (WHERE created_at >= ?)          AS week,
			COUNT(*) FILTER (WHERE created_at >= ?)          AS month
		FROM "user"`,
		roles.Client, roles.Therapist, roles.Admin, roles.SuperAdmin, week, month).Scan(&accounts).Error
	if err != nil {
		return Overview{}, s.store("overview_accounts", err)
	}
	out.Accounts = AccountCounts{
		Clients: accounts.Clients, Therapists: accounts.Therapists, Staff: accounts.Staff,
		NewLast7Days: accounts.Week, NewLast30Days: accounts.Month,
	}

	var vetting struct {
		Pending, InReview, Approved, Rejected, PayoutsNotSet int64
	}
	err = db.Raw(`
		SELECT
			COUNT(*) FILTER (WHERE vetting_status = 'pending')    AS pending,
			COUNT(*) FILTER (WHERE vetting_status = 'in_review')  AS in_review,
			COUNT(*) FILTER (WHERE vetting_status = 'approved')   AS approved,
			COUNT(*) FILTER (WHERE vetting_status = 'rejected')   AS rejected,
			COUNT(*) FILTER (WHERE vetting_status = 'approved' AND NOT payouts_enabled) AS payouts_not_set
		FROM therapist_profiles`).Scan(&vetting).Error
	if err != nil {
		return Overview{}, s.store("overview_therapists", err)
	}
	out.Therapist = TherapistCounts{
		Pending: vetting.Pending, InReview: vetting.InReview, Approved: vetting.Approved,
		Rejected: vetting.Rejected, Awaiting: vetting.Pending + vetting.InReview,
		PayoutsNotSet: vetting.PayoutsNotSet,
	}

	var bookings struct {
		Upcoming, Next7, Completed, Cancelled int64
	}
	err = db.Raw(`
		SELECT
			COUNT(*) FILTER (WHERE status = 'confirmed' AND starts_at >= ?)                          AS upcoming,
			COUNT(*) FILTER (WHERE status = 'confirmed' AND starts_at >= ? AND starts_at < ?)       AS next7,
			COUNT(*) FILTER (WHERE status = 'completed' AND starts_at >= ? AND starts_at < ?)       AS completed,
			COUNT(*) FILTER (WHERE status IN ('cancelled_by_client', 'cancelled_by_therapist', 'cancelled_by_admin')
				AND starts_at >= ? AND starts_at < ?)                                                AS cancelled
		FROM bookings`,
		now, now, now.Add(7*24*time.Hour), month, now, month, now).Scan(&bookings).Error
	if err != nil {
		return Overview{}, s.store("overview_bookings", err)
	}
	out.Bookings = BookingCounts{
		UpcomingConfirmed: bookings.Upcoming, Next7Days: bookings.Next7,
		Completed30Days: bookings.Completed, Cancelled30Days: bookings.Cancelled,
	}

	var care struct {
		Threads, Awaiting, Reports, Crisis, Safety int64
	}
	err = db.Raw(`
		SELECT
			(SELECT COUNT(*) FROM message_threads)                                    AS threads,
			(SELECT COUNT(*) FROM message_threads t
				WHERE (SELECT m.sender_role FROM messages m WHERE m.thread_id = t.id
					ORDER BY m.created_at DESC LIMIT 1) = 'client')                   AS awaiting,
			(SELECT COUNT(*) FROM client_reports WHERE status = 'open')               AS reports,
			(SELECT COUNT(*) FROM messages WHERE crisis_flagged AND created_at >= ?) +
			(SELECT COUNT(*) FROM client_reports WHERE crisis_flagged AND created_at >= ?) AS crisis,
			(SELECT COUNT(*) FROM safety_follow_ups WHERE status = 'open')            AS safety`,
		month, month).Scan(&care).Error
	if err != nil {
		return Overview{}, s.store("overview_care", err)
	}
	out.Care = CareCounts{
		Threads: care.Threads, AwaitingReply: care.Awaiting,
		OpenReports: care.Reports, CrisisFlagged30d: care.Crisis, OpenSafety: care.Safety,
	}

	var billing struct {
		Gifts, Subscriptions, Owed, Issues, Transfers int64
	}
	err = db.Raw(`
		SELECT
			(SELECT COUNT(*) FROM gift_codes WHERE status = 'active')                 AS gifts,
			(SELECT COUNT(*) FROM subscriptions WHERE status = 'active')              AS subscriptions,
			(SELECT COUNT(*) FROM bookings WHERE payout_state = 'owed')               AS owed,
			(SELECT COUNT(*) FROM bookings WHERE payment_status = 'disputed' OR payout_state = 'held'
				OR (payment_status = 'refunded' AND status = 'confirmed'))           AS issues,
			(SELECT COUNT(*) FROM bookings WHERE payment_provider = 'manual' AND payment_status = 'unpaid'
				AND status = 'confirmed' AND starts_at > ?)                          AS transfers`, s.now()).Scan(&billing).Error
	if err != nil {
		return Overview{}, s.store("overview_billing", err)
	}
	out.Billing = BillingCounts{
		ActiveGiftCodes: billing.Gifts, ActiveSubscriptions: billing.Subscriptions, PayoutsOwed: billing.Owed,
		PaymentIssues: billing.Issues, AwaitingTransfer: billing.Transfers,
	}
	return out, nil
}
