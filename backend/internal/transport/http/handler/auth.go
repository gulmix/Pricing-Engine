package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type AuthHandler struct {
	svc *service.AuthService
	v   *validator.Validate
}

func NewAuthHandler(svc *service.AuthService, v *validator.Validate) *AuthHandler {
	return &AuthHandler{svc: svc, v: v}
}

// Register godoc
// POST /api/v1/auth/register
func (h *AuthHandler) Register(c *gin.Context) {
	var in domain.RegisterInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.v.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	user, pair, err := h.svc.Register(c.Request.Context(), in)
	if err != nil {
		if errors.Is(err, domain.ErrEmailTaken) {
			respondErr(c, http.StatusConflict, "email already taken")
			return
		}
		respondErr(c, http.StatusInternalServerError, "internal server error")
		return
	}

	respond(c, http.StatusCreated, gin.H{"user": user, "tokens": pair})
}

// Login godoc
// POST /api/v1/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var in domain.LoginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.v.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	user, pair, err := h.svc.Login(c.Request.Context(), in)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			respondErr(c, http.StatusUnauthorized, "invalid credentials")
			return
		}
		respondErr(c, http.StatusInternalServerError, "internal server error")
		return
	}

	respond(c, http.StatusOK, gin.H{"user": user, "tokens": pair})
}

// Refresh godoc
// POST /api/v1/auth/refresh
func (h *AuthHandler) Refresh(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refresh_token" validate:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.v.Struct(body); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	pair, err := h.svc.Refresh(c.Request.Context(), body.RefreshToken)
	if err != nil {
		respondErr(c, http.StatusUnauthorized, "invalid or expored refresh token")
		return
	}

	respond(c, http.StatusOK, gin.H{"tokens": pair})
}
