package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/UtopiaXC/UtopiaImages/internal/auth"
	"github.com/UtopiaXC/UtopiaImages/internal/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestAdminCreateAndUpdateUserRole(t *testing.T) {
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.Role{}, &model.StoragePolicy{}, &model.RolePolicy{}, &model.User{}, &model.Session{}, &model.ApiToken{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}

	adminRole := model.Role{ID: 1, Name: "admin", DisplayName: "系统管理员", IsSystem: true}
	userRole := model.Role{ID: 2, Name: "user", DisplayName: "普通用户", QuotaBytes: 10 * 1024 * 1024 * 1024, IsSystem: true}
	customRole := model.Role{ID: 3, Name: "Writiger", DisplayName: "Writiger", QuotaBytes: 100 * 1024 * 1024 * 1024}
	db.Create(&adminRole)
	db.Create(&userRole)
	db.Create(&customRole)

	admin := model.User{ID: 1, Username: "admin", PasswordHash: "x", RoleID: 1, Status: "active"}
	db.Create(&admin)

	ctrl := NewAdminController(db, nil, "", nil)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(auth.CtxUserKey, &admin)
		c.Next()
	})
	r.POST("/admin/users", ctrl.CreateUser)
	r.PATCH("/admin/users/:id", ctrl.UpdateUser)
	r.GET("/admin/roles", ctrl.ListRoles)

	// 1. CreateUser with custom role ID 3
	createBody, _ := json.Marshal(map[string]any{
		"username": "writiger",
		"password": "password123",
		"nickname": "Writiger",
		"email":    "writiger@example.com",
		"role_id":  3,
	})
	req := httptest.NewRequest(http.MethodPost, "/admin/users", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("CreateUser failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var created model.User
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created user: %v", err)
	}
	if created.RoleID != 3 || created.Role == nil || created.Role.Name != "Writiger" {
		t.Fatalf("expected created user role_id=3 (Writiger), got role_id=%d role=%+v", created.RoleID, created.Role)
	}

	// 2. Force user to default role 2, then test UpdateUser -> role 3
	if err := db.Model(&model.User{}).Where("id = ?", created.ID).Update("role_id", 2).Error; err != nil {
		t.Fatalf("failed to reset role_id: %v", err)
	}
	updateBody, _ := json.Marshal(map[string]any{
		"nickname": "Writiger",
		"email":    "writiger@example.com",
		"role_id":  3,
		"status":   "active",
	})
	req = httptest.NewRequest(http.MethodPatch, "/admin/users/"+strconv.Itoa(int(created.ID)), bytes.NewReader(updateBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("UpdateUser failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		User model.User `json:"user"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal update response: %v", err)
	}
	if resp.User.RoleID != 3 || resp.User.Role == nil || resp.User.Role.Name != "Writiger" {
		t.Fatalf("expected updated response role_id=3 (Writiger), got role_id=%d role=%+v", resp.User.RoleID, resp.User.Role)
	}

	// 3. Re-read from DB directly
	var reloaded model.User
	db.Preload("Role").First(&reloaded, created.ID)
	if reloaded.RoleID != 3 || reloaded.Role == nil || reloaded.Role.QuotaBytes != 100*1024*1024*1024 {
		t.Fatalf("expected DB role_id=3 with 100GB quota, got role_id=%d role=%+v", reloaded.RoleID, reloaded.Role)
	}
}
