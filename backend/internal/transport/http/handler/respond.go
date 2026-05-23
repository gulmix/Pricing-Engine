package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gulmix/pricing-engine/internal/domain"
)

func respond(c *gin.Context, status int, data any) {
	c.JSON(status, gin.H{"data": data})
}

func respondErr(c *gin.Context, status int, msg any) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func handleErr(c *gin.Context, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		respondErr(c, http.StatusNotFound, "not found")
		return
	}
	respondErr(c, http.StatusInternalServerError, "internal server error")
}
