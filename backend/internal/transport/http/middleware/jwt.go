package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/auth"
)

const (
	UserIDKey = "userID"
	RoleKey   = "role"
)

func JWTAuth(tm *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims, err := tm.Parse(tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		if claims.Type != "access" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "wrong token type"})
			return
		}

		c.Set(UserIDKey, claims.Subject)
		c.Set(RoleKey, string(claims.Role))

		if uid, err := uuid.Parse(claims.Subject); err == nil {
			c.Request = c.Request.WithContext(auth.WithUserID(c.Request.Context(), uid))
		}

		c.Next()
	}
}
