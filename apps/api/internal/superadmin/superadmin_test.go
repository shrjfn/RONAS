package superadmin_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/password"
	"github.com/ronas/api/internal/platform/testdb"
	"github.com/ronas/api/internal/superadmin"
	"gorm.io/gorm"
)

const (
	email = "Owner@Example.com"
	pass  = "correct horse battery"
)

func TestSuperAdmin(t *testing.T) {
	url := testdb.URL(t)
	admin, err := database.Open(url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	cases := []struct {
		name string
		run  func(t *testing.T, db *gorm.DB)
	}{
		{"validates the environment", testValidation},
		{"creates the account", testCreate},
		{"is idempotent", testIdempotent},
		{"follows a new password and ends sessions", testPasswordRotation},
		{"follows a new email", testEmailChange},
		{"restores protected fields", testRestoresInvariants},
		{"refuses an email another account uses", testEmailTaken},
		{"survives concurrent starts", testConcurrent},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name := "sa_" + string(rune('a'+i))
			if err := admin.Gorm().Exec(`CREATE DATABASE ` + name).Error; err != nil {
				t.Fatal(err)
			}
			db, err := database.Open(replaceDB(url, name))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := migrations.Up(context.Background(), db.Gorm()); err != nil {
				t.Fatal(err)
			}
			c.run(t, db.Gorm())
		})
	}
}

func replaceDB(url, name string) string {
	const marker = "/ronas?"
	for i := 0; i+len(marker) <= len(url); i++ {
		if url[i:i+len(marker)] == marker {
			return url[:i] + "/" + name + "?" + url[i+len(marker):]
		}
	}
	return url
}

func ensure(t *testing.T, db *gorm.DB, mail, pw string) superadmin.Result {
	t.Helper()
	res, err := superadmin.Ensure(context.Background(), db, mail, pw)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func theUser(t *testing.T, db *gorm.DB) model.User {
	t.Helper()
	var user model.User
	if err := db.Where("role = ?", "super_admin").Take(&user).Error; err != nil {
		t.Fatal(err)
	}
	return user
}

func hash(t *testing.T, db *gorm.DB, id uuid.UUID) string {
	t.Helper()
	var a model.Account
	if err := db.Where("user_id = ? AND provider_id = 'credential'", id).Take(&a).Error; err != nil || a.Password == nil {
		t.Fatal(err)
	}
	return *a.Password
}

func testValidation(t *testing.T, db *gorm.DB) {
	ctx := context.Background()
	if _, err := superadmin.Ensure(ctx, db, "", ""); !errors.Is(err, superadmin.ErrNotConfigured) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := superadmin.Ensure(ctx, db, "not-an-email", pass); !errors.Is(err, superadmin.ErrEmailInvalid) {
		t.Fatalf("bad email: %v", err)
	}
	if _, err := superadmin.Ensure(ctx, db, email, ""); !errors.Is(err, superadmin.ErrPasswordShort) {
		t.Fatalf("no password: %v", err)
	}
	if _, err := superadmin.Ensure(ctx, db, email, "short-pass"); !errors.Is(err, superadmin.ErrPasswordShort) {
		t.Fatalf("short password: %v", err)
	}
	var n int64
	if err := db.Model(&model.User{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("a rejected call created %d users", n)
	}
}

func testCreate(t *testing.T, db *gorm.DB) {
	res := ensure(t, db, email, pass)
	if !res.Created || res.Updated {
		t.Fatalf("result %+v", res)
	}
	user := theUser(t, db)
	if user.Email != "owner@example.com" || user.Name != superadmin.Name || !user.EmailVerified || user.TwoFactorEnabled {
		t.Fatalf("user %+v", user)
	}
	ok, err := password.Verify(hash(t, db, user.ID), pass)
	if err != nil || !ok {
		t.Fatal("the stored hash does not verify")
	}
}

func testIdempotent(t *testing.T, db *gorm.DB) {
	ensure(t, db, email, pass)
	first := theUser(t, db)
	firstHash := hash(t, db, first.ID)
	time.Sleep(20 * time.Millisecond)

	res := ensure(t, db, email, pass)
	if res.Created || res.Updated {
		t.Fatalf("second run %+v", res)
	}
	second := theUser(t, db)
	if second.ID != first.ID || !second.UpdatedAt.Equal(first.UpdatedAt) || hash(t, db, second.ID) != firstHash {
		t.Fatal("a second run rewrote the account")
	}
	var users int64
	if err := db.Model(&model.User{}).Count(&users).Error; err != nil || users != 1 {
		t.Fatalf("users %d", users)
	}
}

func testPasswordRotation(t *testing.T, db *gorm.DB) {
	ensure(t, db, email, pass)
	user := theUser(t, db)
	now := time.Now().UTC()
	if err := db.Create(&model.RefreshToken{
		ID: uuid.New(), UserID: user.ID, JTIHash: "jti-1", FamilyID: uuid.New(), ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	const next = "a different long password"
	res := ensure(t, db, email, next)
	if res.Created || !res.Updated {
		t.Fatalf("result %+v", res)
	}
	if ok, err := password.Verify(hash(t, db, user.ID), next); err != nil || !ok {
		t.Fatal("the new password does not verify")
	}
	var live int64
	if err := db.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", user.ID).Count(&live).Error; err != nil || live != 0 {
		t.Fatalf("%d sessions survived a password change: %v", live, err)
	}
}

func testEmailChange(t *testing.T, db *gorm.DB) {
	ensure(t, db, email, pass)
	id := theUser(t, db).ID
	res := ensure(t, db, "new-owner@example.com", pass)
	if res.Created || !res.Updated {
		t.Fatalf("result %+v", res)
	}
	user := theUser(t, db)
	if user.ID != id || user.Email != "new-owner@example.com" {
		t.Fatalf("user %+v", user)
	}
	var users int64
	if err := db.Model(&model.User{}).Count(&users).Error; err != nil || users != 1 {
		t.Fatalf("users %d", users)
	}
}

func testRestoresInvariants(t *testing.T, db *gorm.DB) {
	ensure(t, db, email, pass)
	user := theUser(t, db)
	if err := db.Model(&model.User{}).Where("id = ?", user.ID).
		Updates(map[string]any{"name": "Hijacked", "email_verified": false, "two_factor_enabled": true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.TwoFactor{ID: uuid.New(), Secret: "s", BackupCodes: "[]", Verified: true, UserID: user.ID}).Error; err != nil {
		t.Fatal(err)
	}
	res := ensure(t, db, email, pass)
	if !res.Updated {
		t.Fatalf("result %+v", res)
	}
	got := theUser(t, db)
	if got.Name != superadmin.Name || !got.EmailVerified {
		t.Fatalf("user %+v", got)
	}
	// The account's own two-factor factor is kept: staff routes need it.
	var factors int64
	if err := db.Model(&model.TwoFactor{}).Where("user_id = ?", user.ID).Count(&factors).Error; err != nil || factors != 1 || !got.TwoFactorEnabled {
		t.Fatalf("a plain restart removed the factor: %d %v", factors, err)
	}

	// The break-glass option removes it.
	res, err := superadmin.EnsureWith(t.Context(), db, email, pass, superadmin.Options{ResetTwoFactor: true})
	if err != nil || !res.Updated {
		t.Fatalf("reset %+v %v", res, err)
	}
	got = theUser(t, db)
	if err := db.Model(&model.TwoFactor{}).Where("user_id = ?", user.ID).Count(&factors).Error; err != nil || factors != 0 || got.TwoFactorEnabled {
		t.Fatalf("factor survived the reset: %d %v", factors, err)
	}
	if res, err := superadmin.EnsureWith(t.Context(), db, email, pass, superadmin.Options{ResetTwoFactor: true}); err != nil || res.Updated {
		t.Fatalf("a second reset changed something: %+v %v", res, err)
	}
}

func testEmailTaken(t *testing.T, db *gorm.DB) {
	now := time.Now().UTC()
	other := model.User{ID: uuid.New(), Name: "Admin", Email: "owner@example.com", Role: "admin", CreatedAt: now, UpdatedAt: now}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := superadmin.Ensure(context.Background(), db, email, pass); !errors.Is(err, superadmin.ErrEmailTaken) {
		t.Fatalf("got %v", err)
	}
	var got model.User
	if err := db.Where("id = ?", other.ID).Take(&got).Error; err != nil || got.Role != "admin" {
		t.Fatalf("the other account was promoted: %+v %v", got, err)
	}

	// An existing super admin cannot be moved onto a taken address either.
	if err := db.Delete(&model.User{}, "id = ?", other.ID).Error; err != nil {
		t.Fatal(err)
	}
	ensure(t, db, email, pass)
	other.ID = uuid.New()
	other.Email = "taken@example.com"
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := superadmin.Ensure(context.Background(), db, "taken@example.com", pass); !errors.Is(err, superadmin.ErrEmailTaken) {
		t.Fatalf("got %v", err)
	}
	if theUser(t, db).Email != "owner@example.com" {
		t.Fatal("the email moved")
	}
}

func testConcurrent(t *testing.T, db *gorm.DB) {
	const starts = 4
	errs := make(chan error, starts)
	var wg sync.WaitGroup
	for i := 0; i < starts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := superadmin.Ensure(context.Background(), db, email, pass)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var n int64
	if err := db.Model(&model.User{}).Where("role = 'super_admin'").Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("super admins %d %v", n, err)
	}
}
