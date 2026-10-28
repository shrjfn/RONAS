package email

import "fmt"

// Billing mail. Amounts arrive as integer minor units plus a currency, exactly
// as stored, and are formatted here; a receipt is never built from a float.
// Line items stay generic ("therapy session"), and the sliding-scale tier a
// client is on is not printed, since it says something about their situation.
// None of these is sent by a product flow yet; see Names.

// PaymentReceiptProps is the input to PaymentReceipt.
type PaymentReceiptProps struct {
	AmountMinor int64
	Currency    string
	PaidOnLabel string
	// DescriptionLabel is generic, for example "Therapy session".
	DescriptionLabel string
	InvoiceURL       string
}

// PaymentReceipt is a receipt for a paid session or invoice.
func PaymentReceipt(l Locale, p PaymentReceiptProps) Content {
	amount := FormatMoney(p.AmountMinor, p.Currency, l)
	if l == FA {
		return Content{
			Subject: "رسید پرداخت روناس", Preheader: fmt.Sprintf("پرداخت %s ثبت شد.", amount),
			Blocks: []Block{
				h("پرداخت شما ثبت شد"),
				details(Row{"مبلغ", amount}, Row{"بابت", p.DescriptionLabel}, Row{"تاریخ", p.PaidOnLabel}),
				btn("دریافت فاکتور", p.InvoiceURL),
				divider(),
				note("این رسید برای بازپرداخت از سوی بیمه یا کارفرما کافی است و نامی از موضوع درمان در آن نیست."),
			},
		}
	}
	return Content{
		Subject: "Your RONAS receipt", Preheader: fmt.Sprintf("Payment of %s received.", amount),
		Blocks: []Block{
			h("Payment received"),
			details(Row{"Amount", amount}, Row{"For", p.DescriptionLabel}, Row{"Date", p.PaidOnLabel}),
			btn("Download invoice", p.InvoiceURL),
			divider(),
			note("This receipt is enough for insurance or employer reimbursement, and names nothing about what you discussed."),
		},
	}
}

// PaymentFailedProps is the input to PaymentFailed.
type PaymentFailedProps struct {
	AmountMinor int64
	Currency    string
	// RetryOnLabel is when the automatic retry happens.
	RetryOnLabel string
	BillingURL   string
}

// PaymentFailed says a card was declined.
func PaymentFailed(l Locale, p PaymentFailedProps) Content {
	amount := FormatMoney(p.AmountMinor, p.Currency, l)
	if l == FA {
		return Content{
			Subject: "پرداخت انجام نشد", Preheader: "کارت شما پذیرفته نشد — جلسه‌های آینده در خطرند.",
			Blocks: []Block{
				h("پرداخت انجام نشد"),
				para(fmt.Sprintf("تلاش برای دریافت %s از کارت شما ناموفق بود. بانک‌ها معمولاً این کار را بابت انقضای کارت یا محدودیت پرداخت برون‌مرزی انجام می‌دهند.", amount)),
				btn("به‌روزرسانی روش پرداخت", p.BillingURL),
				callout(fmt.Sprintf("در %s یک بار دیگر تلاش می‌کنیم. تا آن زمان جلسه‌های رزروشده سر جای خودشان می‌مانند.", p.RetryOnLabel), "warn"),
			},
		}
	}
	return Content{
		Subject: "Your payment didn't go through", Preheader: "Your card was declined — upcoming sessions are at risk.",
		Blocks: []Block{
			h("Your payment didn't go through"),
			para(fmt.Sprintf("We couldn't take %s from your card. Banks usually decline for an expired card or a block on cross-border payments.", amount)),
			btn("Update payment method", p.BillingURL),
			callout(fmt.Sprintf("We'll try once more on %s. Your booked sessions stay in place until then.", p.RetryOnLabel), "warn"),
		},
	}
}

// SubscriptionRenewingProps is the input to SubscriptionRenewing.
type SubscriptionRenewingProps struct {
	AmountMinor   int64
	Currency      string
	RenewsOnLabel string
	PlanLabel     string
	BillingURL    string
}

// SubscriptionRenewing warns that a plan renews soon.
func SubscriptionRenewing(l Locale, p SubscriptionRenewingProps) Content {
	amount := FormatMoney(p.AmountMinor, p.Currency, l)
	if l == FA {
		return Content{
			Subject: "تمدید خودکار اشتراک", Preheader: fmt.Sprintf("اشتراک شما در %s تمدید می‌شود.", p.RenewsOnLabel),
			Blocks: []Block{
				h("اشتراک شما به‌زودی تمدید می‌شود"),
				details(Row{"طرح", p.PlanLabel}, Row{"مبلغ", amount}, Row{"تاریخ تمدید", p.RenewsOnLabel}),
				para("کاری لازم نیست؛ این پیام فقط برای اینکه غافلگیر نشوید."),
				quiet("مدیریت اشتراک", p.BillingURL),
			},
		}
	}
	return Content{
		Subject: "Your plan renews soon", Preheader: fmt.Sprintf("Your subscription renews on %s.", p.RenewsOnLabel),
		Blocks: []Block{
			h("Your plan renews soon"),
			details(Row{"Plan", p.PlanLabel}, Row{"Amount", amount}, Row{"Renews", p.RenewsOnLabel}),
			para("There's nothing to do — this is just so the charge isn't a surprise."),
			quiet("Manage subscription", p.BillingURL),
		},
	}
}

// SubscriptionCancelledProps is the input to SubscriptionCancelled.
type SubscriptionCancelledProps struct {
	AccessUntilLabel string
	ResubscribeURL   string
}

// SubscriptionCancelled confirms a plan was cancelled.
func SubscriptionCancelled(l Locale, p SubscriptionCancelledProps) Content {
	if l == FA {
		return Content{
			Subject: "اشتراک شما لغو شد", Preheader: fmt.Sprintf("دسترسی شما تا %s برقرار است.", p.AccessUntilLabel),
			Blocks: []Block{
				h("اشتراک شما لغو شد"),
				para(fmt.Sprintf("تمدید خودکار خاموش شد. تا %s همه‌چیز مثل قبل کار می‌کند و پس از آن پرداخت تازه‌ای انجام نمی‌شود.", p.AccessUntilLabel)),
				para("پرونده، پیام‌ها و یادداشت‌های پیشرفت شما پاک نمی‌شوند و هر وقت برگردید سر جای خودشان‌اند."),
				quiet("فعال‌سازی دوباره", p.ResubscribeURL),
			},
		}
	}
	return Content{
		Subject: "Your subscription is cancelled", Preheader: fmt.Sprintf("You keep access until %s.", p.AccessUntilLabel),
		Blocks: []Block{
			h("Your subscription is cancelled"),
			para(fmt.Sprintf("Automatic renewal is off. Everything keeps working until %s, and you won't be charged again after that.", p.AccessUntilLabel)),
			para("Your history, messages and progress notes aren't deleted — they'll be there if you come back."),
			quiet("Start again", p.ResubscribeURL),
		},
	}
}

// PayoutSentProps is the input to PayoutSent.
type PayoutSentProps struct {
	AmountMinor    int64
	Currency       string
	SessionCount   int
	ArrivesByLabel string
	EarningsURL    string
}

// PayoutSent tells a therapist a payout is on its way.
func PayoutSent(l Locale, p PayoutSentProps) Content {
	amount := FormatMoney(p.AmountMinor, p.Currency, l)
	count := FormatNumber(p.SessionCount, l)
	if l == FA {
		return Content{
			Subject: "پرداخت شما ارسال شد", Preheader: fmt.Sprintf("%s در راه حساب شماست.", amount),
			Blocks: []Block{
				h("پرداخت شما ارسال شد"),
				details(Row{"مبلغ خالص", amount}, Row{"تعداد جلسه", count}, Row{"رسیدن به حساب", p.ArrivesByLabel}),
				para("ریز جلسه‌ها و کسر کارمزد سکو در صفحه‌ی درآمد شما آمده است."),
				btn("مشاهده‌ی درآمد", p.EarningsURL),
			},
		}
	}
	return Content{
		Subject: "Your payout is on its way", Preheader: fmt.Sprintf("%s is heading to your account.", amount),
		Blocks: []Block{
			h("Your payout is on its way"),
			details(Row{"Net amount", amount}, Row{"Sessions", count}, Row{"Expected", p.ArrivesByLabel}),
			para("The session-by-session breakdown and platform fee are on your earnings page."),
			btn("View earnings", p.EarningsURL),
		},
	}
}
