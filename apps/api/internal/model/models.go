package model

// All returns every GORM model in this package. internal/migrations hands this
// list to AutoMigrate, so a new model belongs here and nowhere else needs to
// know about it. Loading the models does not touch the database.
func All() []any {
	return []any{
		&User{},
		&Account{},
		&TwoFactor{},
		&Verification{},
		&RefreshToken{},
		&TherapistProfile{},
		&ClientProfile{},
		&Availability{},
		&TimeOff{},
		&BusyBlock{},
		&Subscription{},
		&SessionPackage{},
		&MoodEntry{},
		&Goal{},
		&AuditLog{},
		&TherapyGroup{},
		&GroupMembership{},
		&GroupSession{},
		&CalendarConnection{},
		&MessageThread{},
		&Message{},
		&Booking{},
		&SyncedCalendarEvent{},
		&ClientReport{},
		&GiftCode{},
		&GiftRedemption{},
		&SystemSetting{},
		&PaymentEvent{},
		&PricingPlan{},
		&VoucherContract{},
		&Voucher{},
		&VoucherRedemption{},
		&AdminPermission{},
		&AdminRole{},
		&AdminRolePermission{},
		&AdminUserRole{},
		&TherapistStatusLog{},
		&SafetyFollowUp{},
		&ConsentEvent{},
	}
}
