package seed

// DevTherapistPassword is the shared dev password for the four seeded therapists.
// It is argon2id-hashed into account.password. The admin password comes from the environment.
const DevTherapistPassword = "password1234"

type therapist struct {
	Name              string
	NameFa            string
	Email             string
	Headline          string
	HeadlineFa        string
	Bio               string
	BioFa             string
	Specialties       []string
	Dialects          []string
	LicenseCountry    string
	LicenseRegion     string
	SessionPriceCents int32
	Timezone          string
}

// therapists matches scripts/seed.ts.
var therapists = []therapist{
	{
		Name:              "Dr. Leila Farahani",
		NameFa:            "دکتر لیلا فراهانی",
		Email:             "leila.farahani@example.com",
		Headline:          "Anxiety & migration-adjustment specialist",
		HeadlineFa:        "متخصص اضطراب و سازگاری با مهاجرت",
		Bio:               "Fifteen years supporting Iranians abroad through anxiety, homesickness, and the quiet grief of living between two homes. Warm, practical, CBT-informed.",
		BioFa:             "پانزده سال همراهی ایرانیان خارج از کشور در مسیر اضطراب، دلتنگی برای وطن و سوگِ خاموشِ زندگی میان دو خانه. گرم، عمل‌گرا و مبتنی بر رفتاردرمانی شناختی.",
		Specialties:       []string{"anxiety", "migration", "stress"},
		Dialects:          []string{"farsi", "english"},
		LicenseCountry:    "DE",
		LicenseRegion:     "Berlin",
		SessionPriceCents: 5000,
		Timezone:          "Europe/Berlin",
	},
	{
		Name:              "Dr. Arman Rezaei",
		NameFa:            "دکتر آرمان رضایی",
		Email:             "arman.rezaei@example.com",
		Headline:          "Relationships, family, and couples work",
		HeadlineFa:        "روابط، خانواده و زوج‌درمانی",
		Bio:               "I work with couples and families navigating intergenerational expectations, marriage across cultures, and communication that heals rather than wounds.",
		BioFa:             "با زوج‌ها و خانواده‌هایی کار می‌کنم که با انتظارات بین‌نسلی، ازدواج میان‌فرهنگی و گفت‌وگویی که التیام می‌بخشد — نه زخم می‌زند — دست‌وپنجه نرم می‌کنند.",
		Specialties:       []string{"relationships", "family", "identity"},
		Dialects:          []string{"farsi", "dari", "english"},
		LicenseCountry:    "GB",
		LicenseRegion:     "London",
		SessionPriceCents: 5000,
		Timezone:          "Europe/London",
	},
	{
		Name:              "Shirin Kaviani",
		NameFa:            "شیرین کاویانی",
		Email:             "shirin.kaviani@example.com",
		Headline:          "Depression, grief, and finding light again",
		HeadlineFa:        "افسردگی، سوگ و بازیافتن روشنایی",
		Bio:               "A gentle, depth-oriented space for sorrow that has no easy words — loss of loved ones, of homeland, of the person you once were.",
		BioFa:             "فضایی ملایم و ژرف‌نگر برای اندوهی که واژه‌ی آسانی ندارد — از دست دادن عزیزان، وطن، و آن کسی که روزگاری بودید.",
		Specialties:       []string{"depression", "grief", "identity"},
		Dialects:          []string{"farsi"},
		LicenseCountry:    "US",
		LicenseRegion:     "CA",
		SessionPriceCents: 5000,
		Timezone:          "America/Los_Angeles",
	},
	{
		Name:              "Dr. Nadia Hosseini",
		NameFa:            "دکتر نادیا حسینی",
		Email:             "nadia.hosseini@example.com",
		Headline:          "Stress, burnout, and high-achiever exhaustion",
		HeadlineFa:        "استرس، فرسودگی شغلی و خستگیِ موفق‌ها",
		Bio:               "For professionals carrying two cultures' worth of expectations. Evidence-based tools for burnout, perfectionism, and sleep.",
		BioFa:             "برای حرفه‌ای‌هایی که بارِ انتظاراتِ دو فرهنگ را به دوش می‌کشند. ابزارهای مبتنی بر شواهد برای فرسودگی، کمال‌گرایی و خواب.",
		Specialties:       []string{"stress", "anxiety", "depression"},
		Dialects:          []string{"dari", "farsi", "english"},
		LicenseCountry:    "AE",
		LicenseRegion:     "Dubai",
		SessionPriceCents: 5000,
		Timezone:          "Asia/Dubai",
	},
}
