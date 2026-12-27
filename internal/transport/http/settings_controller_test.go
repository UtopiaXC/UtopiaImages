package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/UtopiaXC/UtopiaImages/internal/config"
	"github.com/gin-gonic/gin"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"v0.3.0", "v0.3.0", 0},
		{"0.3.0", "v0.3.0", 0},
		{"v0.3.0", "v0.3.1", -1},
		{"v0.4.0", "v0.3.9", 1},
		{"v1.0.0", "v0.9.9", 1},
		{"v0.3.0-beta.1", "v0.3.0", -1},
		{"v0.3.0", "v0.3.0-beta.1", 1},
		{"v0.3.0-beta.1", "v0.3.0-beta.2", -1},
		{"v0.3.0-alpha.1", "v0.3.0-beta.1", -1},
		{"v0.3.0-beta.2", "v0.3.0-beta.10", -1},
		{"v0.3.0+build.1", "v0.3.0+build.2", 0},
	}
	for _, tc := range tests {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckUpdate(t *testing.T) {
	gin.SetMode(gin.TestMode)

	origBase := githubAPIBaseURL
	origVer := config.Version
	defer func() {
		githubAPIBaseURL = origBase
		config.Version = origVer
	}()
	config.Version = "v0.3.0"

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/UtopiaXC/UtopiaImages/releases/latest":
			_ = json.NewEncoder(w).Encode(githubRelease{
				TagName:    "v0.3.0",
				Name:       "v0.3.0",
				HTMLURL:    "https://github.com/UtopiaXC/UtopiaImages/releases/tag/v0.3.0",
				Prerelease: false,
			})
		case "/repos/UtopiaXC/UtopiaImages/releases":
			_ = json.NewEncoder(w).Encode([]githubRelease{
				{
					TagName:    "v0.4.0-beta.1",
					Name:       "v0.4.0-beta.1",
					HTMLURL:    "https://github.com/UtopiaXC/UtopiaImages/releases/tag/v0.4.0-beta.1",
					Prerelease: true,
				},
				{
					TagName:    "v0.3.0",
					Name:       "v0.3.0",
					HTMLURL:    "https://github.com/UtopiaXC/UtopiaImages/releases/tag/v0.3.0",
					Prerelease: false,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	githubAPIBaseURL = ts.URL

	ctrl := NewSettingsController(nil, nil, nil, "", nil)
	r := gin.New()
	r.GET("/admin/version/check", ctrl.CheckUpdate)

	// 1. Stable only: up to date
	req := httptest.NewRequest(http.MethodGet, "/admin/version/check?include_prerelease=false", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("stable check failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var stableResp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &stableResp); err != nil {
		t.Fatalf("unmarshal stableResp: %v", err)
	}
	if stableResp["has_update"] != false || stableResp["latest_version"] != "v0.3.0" {
		t.Fatalf("unexpected stableResp: %+v", stableResp)
	}

	// 2. Include prerelease: finds v0.4.0-beta.1
	req = httptest.NewRequest(http.MethodGet, "/admin/version/check?include_prerelease=true", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("prerelease check failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var preResp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &preResp); err != nil {
		t.Fatalf("unmarshal preResp: %v", err)
	}
	if preResp["has_update"] != true || preResp["latest_version"] != "v0.4.0-beta.1" || preResp["is_prerelease"] != true {
		t.Fatalf("unexpected preResp: %+v", preResp)
	}
}
