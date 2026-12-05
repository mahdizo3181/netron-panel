package panel

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xlzd/gotp"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
)

// install.sh replaces the credentials only while this reports true, and before
// the first start a database holds no user at all.
func TestHasDefaultCredential(t *testing.T) {
	hash := func(t *testing.T, password string) string {
		t.Helper()
		h, err := crypto.HashPasswordAsBcrypt(password)
		if err != nil {
			t.Fatalf("hash: %v", err)
		}
		return h
	}
	cases := []struct {
		name string
		user *model.User
		want bool
	}{
		{name: "no user before the first start", user: nil, want: true},
		{name: "legacy admin/admin", user: &model.User{Username: "admin", Password: hash(t, "admin")}, want: true},
		{name: "chosen credentials", user: &model.User{Username: "admin", Password: hash(t, "s3cret-Pass")}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
			if err := database.GetDB().Where("1 = 1").Delete(&model.User{}).Error; err != nil {
				t.Fatalf("clear users: %v", err)
			}
			if tc.user != nil {
				if err := database.GetDB().Create(tc.user).Error; err != nil {
					t.Fatalf("create user: %v", err)
				}
			}
			got, err := (&UserService{}).HasDefaultCredential()
			if err != nil || got != tc.want {
				t.Fatalf("HasDefaultCredential() = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestUpdateFirstUserSetsOwnerRoleWhenUnset(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	svc := &UserService{}
	if err := svc.UpdateFirstUser("panel-admin", "long-secret-1"); err != nil {
		t.Fatalf("UpdateFirstUser: %v", err)
	}
	var user model.User
	if err := database.GetDB().First(&user).Error; err != nil {
		t.Fatalf("reload user: %v", err)
	}
	var role model.AdminRole
	if err := database.GetDB().Where("id = ?", user.RoleId).First(&role).Error; err != nil {
		t.Fatalf("load role: %v", err)
	}
	if !role.OwnerRole {
		t.Fatalf("role_id = %d (%q), want owner role", user.RoleId, role.Slug)
	}
}

func hashPassword(t *testing.T, password string) string {
	t.Helper()
	h, err := crypto.HashPasswordAsBcrypt(password)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	return h
}

func roleIDBySlug(t *testing.T, slug string) int {
	t.Helper()
	var role model.AdminRole
	if err := database.GetDB().Where("slug = ?", slug).First(&role).Error; err != nil {
		t.Fatalf("load role %q: %v", slug, err)
	}
	return role.Id
}

// Owner 2FA must not force an operator who never enrolled to enter a code.
func TestCheckUserPerUserTwoFactor(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	db := database.GetDB()
	if err := db.Where("1 = 1").Delete(&model.User{}).Error; err != nil {
		t.Fatalf("clear users: %v", err)
	}

	ownerSecret := gotp.RandomSecret(16)
	owner := &model.User{
		Username:        "owner",
		Password:        hashPassword(t, "owner-pass"),
		RoleId:          roleIDBySlug(t, model.AdminRoleSlugOwner),
		Status:          model.AdminStatusActive,
		TwoFactorEnable: true,
		TwoFactorToken:  ownerSecret,
	}
	operator := &model.User{
		Username: "reseller",
		Password: hashPassword(t, "reseller-pass"),
		RoleId:   roleIDBySlug(t, model.AdminRoleSlugOperator),
		Status:   model.AdminStatusActive,
	}
	if err := db.Create(owner).Error; err != nil {
		t.Fatalf("create owner: %v", err)
	}
	if err := db.Create(operator).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}

	svc := &UserService{}

	if _, err := svc.CheckUser("reseller", "reseller-pass", ""); err != nil {
		t.Fatalf("operator without 2FA: %v", err)
	}

	if _, err := svc.CheckUser("owner", "owner-pass", ""); !errors.Is(err, ErrNeedTwoFactor) {
		t.Fatalf("owner without code: err=%v, want ErrNeedTwoFactor", err)
	}

	code := gotp.NewDefaultTOTP(ownerSecret).Now()
	if _, err := svc.CheckUser("owner", "owner-pass", code); err != nil {
		t.Fatalf("owner with valid code: %v", err)
	}

	if _, err := svc.CheckUser("owner", "owner-pass", "000000"); !errors.Is(err, ErrInvalidTwoFactor) {
		t.Fatalf("owner with bad code: err=%v, want ErrInvalidTwoFactor", err)
	}

	resellerSecret := gotp.RandomSecret(16)
	if err := db.Model(operator).Updates(map[string]any{
		"two_factor_enable": true,
		"two_factor_token":  resellerSecret,
	}).Error; err != nil {
		t.Fatalf("enable operator 2FA: %v", err)
	}
	ownerCode := gotp.NewDefaultTOTP(ownerSecret).AtTime(time.Now())
	if _, err := svc.CheckUser("reseller", "reseller-pass", ownerCode); !errors.Is(err, ErrInvalidTwoFactor) {
		t.Fatalf("operator must reject owner code: err=%v", err)
	}
	resellerCode := gotp.NewDefaultTOTP(resellerSecret).Now()
	if _, err := svc.CheckUser("reseller", "reseller-pass", resellerCode); err != nil {
		t.Fatalf("operator with own code: %v", err)
	}
}

func TestEnableDisableResetTwoFactor(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	db := database.GetDB()
	if err := db.Where("1 = 1").Delete(&model.User{}).Error; err != nil {
		t.Fatalf("clear users: %v", err)
	}
	user := &model.User{
		Username: "solo",
		Password: hashPassword(t, "solo-pass"),
		RoleId:   roleIDBySlug(t, model.AdminRoleSlugOwner),
		Status:   model.AdminStatusActive,
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create: %v", err)
	}

	svc := &UserService{}
	secret := gotp.RandomSecret(16)
	if err := svc.EnableTwoFactor(user.Id, secret, "000000"); !errors.Is(err, ErrInvalidTwoFactor) {
		t.Fatalf("enable with bad code: %v", err)
	}
	code := gotp.NewDefaultTOTP(secret).Now()
	if err := svc.EnableTwoFactor(user.Id, secret, code); err != nil {
		t.Fatalf("enable: %v", err)
	}
	var loaded model.User
	if err := db.First(&loaded, user.Id).Error; err != nil || !loaded.TwoFactorEnable || loaded.TwoFactorToken != secret {
		t.Fatalf("after enable: %#v err=%v", loaded, err)
	}

	if err := svc.DisableTwoFactor(user.Id, "000000"); !errors.Is(err, ErrInvalidTwoFactor) {
		t.Fatalf("disable with bad code: %v", err)
	}
	code = gotp.NewDefaultTOTP(secret).Now()
	if err := svc.DisableTwoFactor(user.Id, code); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if err := db.First(&loaded, user.Id).Error; err != nil || loaded.TwoFactorEnable || loaded.TwoFactorToken != "" {
		t.Fatalf("after disable: %#v err=%v", loaded, err)
	}

	if err := svc.EnableTwoFactor(user.Id, secret, gotp.NewDefaultTOTP(secret).Now()); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	if err := svc.ResetTwoFactor(user.Id); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if err := db.First(&loaded, user.Id).Error; err != nil || loaded.TwoFactorEnable || loaded.TwoFactorToken != "" {
		t.Fatalf("after reset: %#v err=%v", loaded, err)
	}
}

// The login route refuses names over MaxUsernameLength unread, so storing one would lock
// the admin out of their own panel.
func TestUserSettersRefuseNamesTheLoginRouteRefuses(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	svc := &UserService{}
	if err := svc.UpdateFirstUser("admin", "s3cret-Pass"); err != nil {
		t.Fatalf("UpdateFirstUser: %v", err)
	}
	var user model.User
	if err := database.GetDB().First(&user).Error; err != nil {
		t.Fatalf("load user: %v", err)
	}
	long := strings.Repeat("a", MaxUsernameLength+1)
	if err := svc.UpdateFirstUser(long, "s3cret-Pass"); err == nil {
		t.Fatal("UpdateFirstUser stored a name the login route refuses")
	}
	if err := svc.UpdateUser(user.Id, long, "s3cret-Pass"); err == nil {
		t.Fatal("UpdateUser stored a name the login route refuses")
	}
	var stored model.User
	if err := database.GetDB().First(&stored, user.Id).Error; err != nil || stored.Username != "admin" {
		t.Fatalf("stored username = %q (%v), want it unchanged", stored.Username, err)
	}
}

// A stored 2FA secret in a form gotp cannot decode made every login panic (HTTP 500).
func TestCheckUserTwoFactorSecretForms(t *testing.T) {
	cases := []struct {
		name, stored, codeSecret string
		want                     bool
	}{
		{"canonical", "JBSWY3DPEHPK3PXP", "JBSWY3DPEHPK3PXP", true},
		{"lower case", "jbswy3dpehpk3pxp", "JBSWY3DPEHPK3PXP", true},
		{"not base32", "totp-secret", "JBSWY3DPEHPK3PXP", false},
		{"empty secret", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
			svc := &UserService{}
			if err := svc.UpdateFirstUser("admin", "s3cret-Pass"); err != nil {
				t.Fatalf("UpdateFirstUser: %v", err)
			}
			if err := database.GetDB().Model(&model.User{}).
				Where("username = ?", "admin").
				Updates(map[string]any{
					"two_factor_enable": true,
					"two_factor_token":  tc.stored,
				}).Error; err != nil {
				t.Fatal(err)
			}
			code := ""
			if tc.codeSecret != "" {
				code = gotp.NewDefaultTOTP(tc.codeSecret).AtTime(time.Now())
			}
			user, err := svc.CheckUser("admin", "s3cret-Pass", code)
			if got := err == nil && user != nil; got != tc.want {
				t.Fatalf("CheckUser with stored secret %q: ok = %v (%v), want %v", tc.stored, got, err, tc.want)
			}
		})
	}
}
