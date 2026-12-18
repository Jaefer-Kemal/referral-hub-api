package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func newDemoRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ReadOnlyDemo())
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	r.GET("/api/v1/referrals", ok)
	r.POST("/api/v1/referrals", ok)
	r.DELETE("/api/v1/referrals/1", ok)
	r.POST("/api/v1/auth/login", ok)
	return r
}

func TestReadOnlyDemoBlocksWritesWhenEnabled(t *testing.T) {
	t.Setenv("DEMO_READ_ONLY", "true")
	r := newDemoRouter()

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/api/v1/referrals", http.StatusOK},
		{http.MethodPost, "/api/v1/auth/login", http.StatusOK},
		{http.MethodPost, "/api/v1/referrals", http.StatusForbidden},
		{http.MethodDelete, "/api/v1/referrals/1", http.StatusForbidden},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, w.Code, tc.want)
		}
	}
}

func TestReadOnlyDemoOffByDefault(t *testing.T) {
	t.Setenv("DEMO_READ_ONLY", "")
	r := newDemoRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/referrals", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("got %d, want 200 when the demo switch is off", w.Code)
	}
}

func TestCORSOnlyAllowsListedOrigins(t *testing.T) {
	t.Setenv("ALLOWED_ORIGINS", "https://referral-hub-web.vercel.app")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS())
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	check := func(origin string) string {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Header().Get("Access-Control-Allow-Origin")
	}
	if got := check("https://referral-hub-web.vercel.app"); got != "https://referral-hub-web.vercel.app" {
		t.Errorf("listed origin not allowed: %q", got)
	}
	if got := check("https://evil.example.net"); got != "" {
		t.Errorf("unlisted origin allowed: %q", got)
	}
}

func TestDemoReadOnlyEnabled(t *testing.T) {
	t.Setenv("DEMO_READ_ONLY", "true")
	if !DemoReadOnlyEnabled() {
		t.Fatal("expected the demo to be read-only when DEMO_READ_ONLY=true")
	}
	t.Setenv("DEMO_READ_ONLY", "false")
	if DemoReadOnlyEnabled() {
		t.Fatal("expected the server to accept writes when DEMO_READ_ONLY=false")
	}
}
