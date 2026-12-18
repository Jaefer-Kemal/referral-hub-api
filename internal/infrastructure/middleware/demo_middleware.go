package middleware

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

// demoAllowedWrites are the only non-GET requests a read-only demo accepts.
var demoAllowedWrites = map[string]bool{
	"/api/v1/auth/login":   true,
	"/api/v1/auth/refresh": true,
	"/api/v1/auth/logout":  true,
	// The demo scorer is a pure function (no database writes); the API calls it over HTTP.
	"/demo-ml/score":    true,
	"/demo-ml/feedback": true,
}

// DemoReadOnlyEnabled reports whether the server runs as a read-only demo. Code paths that
// do not go through the HTTP middleware (the chat WebSocket) check it before writing.
func DemoReadOnlyEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("DEMO_READ_ONLY")), "true")
}

// ReadOnlyDemo turns the whole API read-only when DEMO_READ_ONLY=true.
// Visitors can sign in with the sample accounts and look at everything,
// but every create, update and delete request is refused.
func ReadOnlyDemo() gin.HandlerFunc {
	enabled := DemoReadOnlyEnabled()

	return func(c *gin.Context) {
		if !enabled {
			c.Next()
			return
		}
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if demoAllowedWrites[c.Request.URL.Path] {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"success": false,
			"error":   "This is a read-only demo. Changes are turned off.",
		})
	}
}
