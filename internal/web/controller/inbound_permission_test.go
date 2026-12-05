package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
	"github.com/mhsanaei/3x-ui/v3/internal/web/locale"
	"github.com/mhsanaei/3x-ui/v3/internal/web/runtime"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

// Operator roles have users.* only. Creating an inbound must require
// inbounds.create so a reseller session cannot open ports on the panel.
func TestInboundAddRequiresCreatePermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbDir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "x-ui.db"))
	prev := runtime.GetManager()
	runtime.SetManager(runtime.NewManager(runtime.LocalDeps{APIPort: func() int { return 0 }, SetNeedRestart: func() {}}))
	t.Cleanup(func() { runtime.SetManager(prev) })

	db := database.GetDB()
	var ownerRole, opRole model.AdminRole
	if err := db.Where("slug = ?", model.AdminRoleSlugOwner).First(&ownerRole).Error; err != nil {
		t.Fatalf("owner role: %v", err)
	}
	if err := db.Where("slug = ?", model.AdminRoleSlugOperator).First(&opRole).Error; err != nil {
		t.Fatalf("operator role: %v", err)
	}
	ownerHash, err := crypto.HashPasswordAsBcrypt("owner-pass")
	if err != nil {
		t.Fatal(err)
	}
	opHash, err := crypto.HashPasswordAsBcrypt("op-pass")
	if err != nil {
		t.Fatal(err)
	}
	owner := model.User{Username: "owner", Password: ownerHash, RoleId: ownerRole.Id, Status: model.AdminStatusActive}
	op := model.User{Username: "reseller", Password: opHash, RoleId: opRole.Id, Status: model.AdminStatusActive}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatalf("create owner: %v", err)
	}
	if err := db.Create(&op).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
		c.Next()
	})
	engine.Use(sessions.Sessions("3x-ui", cookie.NewStore([]byte("01234567890123456789012345678901"))))
	engine.GET("/test/login/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))
		var u model.User
		if err := db.Where("id = ?", id).First(&u).Error; err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		if err := session.SetLoginUser(c, &u); err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusOK)
	})
	api := engine.Group("/panel/api")
	NewInboundController(api.Group("/inbounds"))

	addAs := func(userID, port int) (int, string) {
		t.Helper()
		loginW := httptest.NewRecorder()
		engine.ServeHTTP(loginW, httptest.NewRequest(http.MethodGet, "/test/login/"+strconv.Itoa(userID), nil))
		if loginW.Code != http.StatusOK {
			t.Fatalf("login user %d: %d", userID, loginW.Code)
		}
		form := url.Values{
			"protocol": {"vless"},
			"port":     {strconv.Itoa(port)},
			"tag":      {"perm-" + strconv.Itoa(port)},
			"enable":   {"true"},
			"settings": {`{"clients":[],"decryption":"none"}`},
		}
		req := httptest.NewRequest(http.MethodPost, "/panel/api/inbounds/add", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range loginW.Result().Cookies() {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	code, body := addAs(op.Id, 46001)
	if code != http.StatusForbidden || !strings.Contains(body, "inbounds.create") {
		t.Fatalf("operator add: status=%d body=%s, want 403 inbounds.create", code, body)
	}
	var n int64
	if err := db.Model(&model.Inbound{}).Where("tag = ?", "perm-46001").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("operator inbound was stored despite missing create permission")
	}

	code, body = addAs(owner.Id, 46002)
	if code != http.StatusOK || !strings.Contains(body, `"success":true`) {
		t.Fatalf("owner add: status=%d body=%s", code, body)
	}
}
