package email

import "fmt"

// Account and security mail. These are the only templates a signed-out person
// can receive, so they carry no account detail beyond the address they were
// sent to. None of them is sent by a product flow yet; see Names.

// VerifyEmailProps is the input to VerifyEmail.
type VerifyEmailProps struct {
	URL            string
	ExpiresMinutes int
}

// VerifyEmail asks a new address to confirm itself.
func VerifyEmail(l Locale, p VerifyEmailProps) Content {
	n := FormatNumber(p.ExpiresMinutes, l)
	if l == FA {
		return Content{
			Subject: "ایمیل خود را تأیید کنید", Preheader: "یک مرحله تا فعال‌سازی حساب روناس.",
			Blocks: []Block{
				h("یک مرحله تا شروع"),
				para("برای اینکه مطمئن شویم این نشانی متعلق به شماست، ایمیل خود را تأیید کنید. تا پیش از آن، حساب شما محدود می‌ماند."),
				btn("تأیید ایمیل", p.URL),
				note(fmt.Sprintf("این پیوند تا %s دقیقه معتبر است. اگر شما در روناس ثبت‌نام نکرده‌اید، این پیام را نادیده بگیرید.", n)),
			},
		}
	}
	return Content{
		Subject: "Verify your email address", Preheader: "One step left to activate your RONAS account.",
		Blocks: []Block{
			h("One step to get started"),
			para("Confirm this address belongs to you so we can activate your account. Until then, access stays limited."),
			btn("Verify email", p.URL),
			note(fmt.Sprintf("This link works for %s minutes. If you didn't sign up for RONAS, you can ignore this message.", n)),
		},
	}
}

// PasswordResetProps is the input to PasswordReset.
type PasswordResetProps struct {
	URL            string
	ExpiresMinutes int
}

// PasswordReset carries a one-time reset link.
func PasswordReset(l Locale, p PasswordResetProps) Content {
	n := FormatNumber(p.ExpiresMinutes, l)
	if l == FA {
		return Content{
			Subject: "بازنشانی گذرواژه", Preheader: "پیوند بازنشانی گذرواژه شما.",
			Blocks: []Block{
				h("گذرواژه تازه"),
				para("درخواست بازنشانی گذرواژه برای این نشانی ثبت شد. برای انتخاب گذرواژه‌ی تازه روی دکمه‌ی زیر بزنید."),
				btn("انتخاب گذرواژه تازه", p.URL),
				note(fmt.Sprintf("این پیوند تا %s دقیقه و تنها یک بار کار می‌کند.", n)),
				callout("اگر این درخواست از سوی شما نبوده، کاری لازم نیست؛ گذرواژه‌ی فعلی بدون تغییر می‌ماند.", "warn"),
			},
		}
	}
	return Content{
		Subject: "Reset your password", Preheader: "Your password reset link.",
		Blocks: []Block{
			h("Set a new password"),
			para("We received a request to reset the password for this address. Choose a new one using the button below."),
			btn("Choose a new password", p.URL),
			note(fmt.Sprintf("This link works for %s minutes and can only be used once.", n)),
			callout("If you didn't ask for this, no action is needed — your current password stays unchanged.", "warn"),
		},
	}
}

// PasswordChangedProps is the input to PasswordChanged.
type PasswordChangedProps struct {
	WhenLabel  string
	SupportURL string
}

// PasswordChanged confirms a password change.
func PasswordChanged(l Locale, p PasswordChangedProps) Content {
	if l == FA {
		return Content{
			Subject: "گذرواژه شما تغییر کرد", Preheader: "تأیید تغییر گذرواژه حساب.",
			Blocks: []Block{
				h("گذرواژه شما تغییر کرد"),
				para(fmt.Sprintf("گذرواژه‌ی حساب شما در %s تغییر کرد. اگر خودتان این کار را کرده‌اید، همه‌چیز مرتب است.", p.WhenLabel)),
				callout("اگر این تغییر کار شما نبوده، همین حالا با ما تماس بگیرید — حساب شما ممکن است در دسترس دیگری باشد.", "urgent"),
				quiet("تماس با پشتیبانی", p.SupportURL),
			},
		}
	}
	return Content{
		Subject: "Your password was changed", Preheader: "Confirmation of a password change on your account.",
		Blocks: []Block{
			h("Your password was changed"),
			para(fmt.Sprintf("The password on your account was changed on %s. If that was you, there's nothing to do.", p.WhenLabel)),
			callout("If it wasn't you, contact us straight away — someone else may have access to your account.", "urgent"),
			quiet("Contact support", p.SupportURL),
		},
	}
}

// NewDeviceSignInProps is the input to NewDeviceSignIn.
type NewDeviceSignInProps struct {
	WhenLabel string
	// Device is for example "Chrome on macOS", never an IP address or a place.
	Device    string
	SecureURL string
}

// NewDeviceSignIn warns about a sign-in from a device the account has not used.
func NewDeviceSignIn(l Locale, p NewDeviceSignInProps) Content {
	if l == FA {
		return Content{
			Subject: "ورود تازه به حساب شما", Preheader: "ورودی از دستگاهی که نمی‌شناسیم ثبت شد.",
			Blocks: []Block{
				h("ورود از یک دستگاه تازه"),
				para(fmt.Sprintf("در %s از %s به حساب شما وارد شدند. اگر خودتان بوده‌اید، این پیام را نادیده بگیرید.", p.WhenLabel, p.Device)),
				callout("اگر شما نبوده‌اید، گذرواژه را تغییر دهید و ورود دومرحله‌ای را روشن کنید.", "warn"),
				btn("بررسی امنیت حساب", p.SecureURL),
			},
		}
	}
	return Content{
		Subject: "New sign-in to your account", Preheader: "We noticed a sign-in from a device we don't recognise.",
		Blocks: []Block{
			h("A new device signed in"),
			para(fmt.Sprintf("Your account was accessed from %s on %s. If that was you, you can ignore this message.", p.Device, p.WhenLabel)),
			callout("If it wasn't you, change your password and turn on two-factor authentication.", "warn"),
			btn("Review account security", p.SecureURL),
		},
	}
}

// TwoFactorEnabledProps is the input to TwoFactorEnabled.
type TwoFactorEnabledProps struct {
	// RecoveryCode is one display copy of one recovery code, never the set.
	RecoveryCode string
	SecurityURL  string
}

// TwoFactorEnabled confirms two-factor sign-in is on.
func TwoFactorEnabled(l Locale, p TwoFactorEnabledProps) Content {
	if l == FA {
		return Content{
			Subject: "ورود دومرحله‌ای فعال شد", Preheader: "کد بازیابی خود را جایی امن نگه دارید.",
			Blocks: []Block{
				h("ورود دومرحله‌ای فعال شد"),
				para("از این پس برای ورود، افزون بر گذرواژه به کد یک‌بارمصرف اپلیکیشن احرازهویت نیاز دارید."),
				code(p.RecoveryCode, "اگر به گوشی خود دسترسی نداشتید، با این کد بازیابی می‌توانید وارد شوید:"),
				callout("این کد تنها یک بار کار می‌کند و دوباره نمایش داده نمی‌شود. آن را جایی امن — نه در همین صندوق ایمیل — نگه دارید.", "warn"),
				quiet("مدیریت تنظیمات امنیتی", p.SecurityURL),
			},
		}
	}
	return Content{
		Subject: "Two-factor authentication is on", Preheader: "Save your recovery code somewhere safe.",
		Blocks: []Block{
			h("Two-factor authentication is on"),
			para("From now on, signing in needs a one-time code from your authenticator app as well as your password."),
			code(p.RecoveryCode, "If you ever lose access to your phone, this recovery code will get you in:"),
			callout("It works once and won't be shown again. Store it somewhere safe — not in this inbox.", "warn"),
			quiet("Manage security settings", p.SecurityURL),
		},
	}
}
