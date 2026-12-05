package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/xlzd/gotp"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
	"github.com/mhsanaei/3x-ui/v3/internal/web/locale"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

func TestLoginNeedTwoFactorDoesNotBlockOperatorWithout2FA(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	if err := database.GetDB().Where("1 = 1").Delete(&model.User{}).Error; err != nil {
		t.Fatalf("clear users: %v", err)
	}

	ownerSecret := gotp.RandomSecret(16)
	ownerHash, err := crypto.HashPasswordAsBcrypt("owner-pass")
	if err != nil {
		t.Fatalf("hash owner: %v", err)
	}
	opHash, err := crypto.HashPasswordAsBcrypt("reseller-pass")
	if err != nil {
		t.Fatalf("hash operator: %v", err)
	}
	var ownerRole, opRole model.AdminRole
	if err := database.GetDB().Where("slug = ?", model.AdminRoleSlugOwner).First(&ownerRole).Error; err != nil {
		t.Fatalf("owner role: %v", err)
	}
	if err := database.GetDB().Where("slug = ?", model.AdminRoleSlugOperator).First(&opRole).Error; err != nil {
		t.Fatalf("operator role: %v", err)
	}
	if err := database.GetDB().Create(&model.User{
		Username: "owner", Password: ownerHash, RoleId: ownerRole.Id, Status: model.AdminStatusActive,
		TwoFactorEnable: true, TwoFactorToken: ownerSecret,
	}).Error; err != nil {
		t.Fatalf("create owner: %v", err)
	}
	if err := database.GetDB().Create(&model.User{
		Username: "reseller", Password: opHash, RoleId: opRole.Id, Status: model.AdminStatusActive,
	}).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
		c.Next()
	})
	engine.Use(sessions.Sessions("3x-ui", cookie.NewStore([]byte("01234567890123456789012345678901"))))
	NewIndexController(engine.Group("/"))

	csrfReq := httptest.NewRequest(http.MethodGet, "/csrf-token", nil)
	csrfRec := httptest.NewRecorder()
	engine.ServeHTTP(csrfRec, csrfReq)
	var csrfBody struct {
		Success bool   `json:"success"`
		Obj     string `json:"obj"`
	}
	if err := json.Unmarshal(csrfRec.Body.Bytes(), &csrfBody); err != nil || !csrfBody.Success || csrfBody.Obj == "" {
		t.Fatalf("csrf: %s", csrfRec.Body.String())
	}
	cookies := csrfRec.Result().Cookies()

	postLogin := func(username, password, code string) map[string]any {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{
			"username": username, "password": password, "twoFactorCode": code,
		})
		req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(session.CSRFHeaderName, csrfBody.Obj)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if set := rec.Result().Cookies(); len(set) > 0 {
			cookies = set
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode login: %v body=%s", err, rec.Body.String())
		}
		return out
	}

	ownerNeed := postLogin("owner", "owner-pass", "")
	if ownerNeed["success"] != false {
		t.Fatalf("owner without code: %#v", ownerNeed)
	}
	obj, _ := ownerNeed["obj"].(map[string]any)
	if obj["needTwoFactor"] != true {
		t.Fatalf("owner needTwoFactor missing: %#v", ownerNeed)
	}

	opOK := postLogin("reseller", "reseller-pass", "")
	if opOK["success"] != true {
		t.Fatalf("operator without 2FA should login: %#v", opOK)
	}

	ownerOK := postLogin("owner", "owner-pass", gotp.NewDefaultTOTP(ownerSecret).Now())
	if ownerOK["success"] != true {
		t.Fatalf("owner with code: %#v", ownerOK)
	}
}
