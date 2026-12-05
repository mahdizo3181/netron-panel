package database

import (
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
)

func TestMigratePanelTwoFactorToOwnerUser(t *testing.T) {
	if err := InitDB(filepath.Join(t.TempDir(), "x-ui.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = CloseDB() })

	if err := GetDB().Where("seeder_name = ?", "PanelTwoFactorToOwnerUser").Delete(&model.HistoryOfSeeders{}).Error; err != nil {
		t.Fatalf("clear seeder: %v", err)
	}
	if err := GetDB().Where("1 = 1").Delete(&model.User{}).Error; err != nil {
		t.Fatalf("clear users: %v", err)
	}

	var ownerRole model.AdminRole
	if err := GetDB().Where("slug = ?", model.AdminRoleSlugOwner).First(&ownerRole).Error; err != nil {
		t.Fatalf("owner role: %v", err)
	}
	var operatorRole model.AdminRole
	if err := GetDB().Where("slug = ?", model.AdminRoleSlugOperator).First(&operatorRole).Error; err != nil {
		t.Fatalf("operator role: %v", err)
	}

	hash, err := crypto.HashPasswordAsBcrypt("pass")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	owner := &model.User{Username: "owner", Password: hash, RoleId: ownerRole.Id, Status: model.AdminStatusActive}
	operator := &model.User{Username: "reseller", Password: hash, RoleId: operatorRole.Id, Status: model.AdminStatusActive}
	if err := GetDB().Create(owner).Error; err != nil {
		t.Fatalf("create owner: %v", err)
	}
	if err := GetDB().Create(operator).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}

	upsertSetting := func(key, value string) {
		t.Helper()
		var row model.Setting
		err := GetDB().Where("key = ?", key).First(&row).Error
		if err != nil {
			if err := GetDB().Create(&model.Setting{Key: key, Value: value}).Error; err != nil {
				t.Fatalf("create setting %s: %v", key, err)
			}
			return
		}
		if err := GetDB().Model(&row).Update("value", value).Error; err != nil {
			t.Fatalf("update setting %s: %v", key, err)
		}
	}
	upsertSetting("twoFactorEnable", "true")
	upsertSetting("twoFactorToken", "LEGACYOWNERSECRET")

	if err := migratePanelTwoFactorToOwnerUser(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var loadedOwner, loadedOperator model.User
	if err := GetDB().First(&loadedOwner, owner.Id).Error; err != nil {
		t.Fatalf("reload owner: %v", err)
	}
	if err := GetDB().First(&loadedOperator, operator.Id).Error; err != nil {
		t.Fatalf("reload operator: %v", err)
	}
	if !loadedOwner.TwoFactorEnable || loadedOwner.TwoFactorToken != "LEGACYOWNERSECRET" {
		t.Fatalf("owner 2FA = enable=%v token=%q", loadedOwner.TwoFactorEnable, loadedOwner.TwoFactorToken)
	}
	if loadedOperator.TwoFactorEnable || loadedOperator.TwoFactorToken != "" {
		t.Fatalf("operator must stay without 2FA: %#v", loadedOperator)
	}

	var enableRow, tokenRow model.Setting
	_ = GetDB().Where("key = ?", "twoFactorEnable").First(&enableRow).Error
	_ = GetDB().Where("key = ?", "twoFactorToken").First(&tokenRow).Error
	if enableRow.Value != "false" || tokenRow.Value != "" {
		t.Fatalf("panel settings still set: enable=%q token=%q", enableRow.Value, tokenRow.Value)
	}

	if err := migratePanelTwoFactorToOwnerUser(); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}
