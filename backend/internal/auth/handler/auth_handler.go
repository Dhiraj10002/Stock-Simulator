package handler

import (
	"net/http"
	"errors"
	"strings"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/otp"
	"github.com/redis/go-redis/v9"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/dto"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/service"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/config"
	"github.com/Dhiraj10002/Stock-Simulator/backend/pkg/response"
	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	service *service.AuthService
}

func New(cfg *config.Config) *AuthHandler {
	return &AuthHandler{
		service: service.New(cfg),
	}
}

func (h *AuthHandler) Register(c *gin.Context) {

	var req dto.RegisterRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"Invalid request body",
			err.Error(),
		)
		return
	}

	if h.service.EmailOTPEnabled() {
		ip := c.GetString("frontend_client_ip")
		if ip == "" {
			ip = c.ClientIP()
		}
		id, err := h.service.BeginSignup(c.Request.Context(), req, ip)
		if err != nil {
			signupOTPError(c, err)
			return
		}
		response.Success(c, http.StatusAccepted, "Verification code sent", gin.H{
			"verification_required": true, "challenge_id": id,
			"email": strings.ToLower(strings.TrimSpace(req.Email)), "expires_in": 300, "resend_after": 60,
		})
		return
	}
	if err := h.service.Register(req); err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			err.Error(),
			nil,
		)
		return
	}

	response.Success(
		c,
		http.StatusCreated,
		"User registered successfully",
		nil,
	)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.LoginRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"Invalid request body",
			err.Error(),
		)
		return
	}

	loginResponse, err := h.service.Login(req)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Login successful", loginResponse)
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID := c.GetString("user_id")
	user, err := h.service.CurrentUser(userID)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	response.Success(c, http.StatusOK, "Current user retrieved successfully", user)
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	var req dto.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	loginResponse, err := h.service.Refresh(req.RefreshToken, c.GetHeader("Idempotency-Key"))
	if err != nil {
		response.Error(c, http.StatusUnauthorized, "Invalid refresh token", nil)
		return
	}

	response.Success(c, http.StatusOK, "Token refreshed successfully", loginResponse)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	var req dto.LogoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.service.Logout(req.RefreshToken); err != nil {
		response.Error(c, http.StatusUnauthorized, "Invalid refresh token", nil)
		return
	}

	response.Success(c, http.StatusOK, "Logged out successfully", nil)
}


func (h *AuthHandler) ConfigureEmailOTP(client *redis.Client) error {
	return h.service.ConfigureEmailOTP(client)
}

func signupOTPError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, otp.ErrLimited):
		response.Error(c, http.StatusTooManyRequests, "Too many verification requests; try again later", nil)
	case errors.Is(err, otp.ErrInvalid):
		response.Error(c, http.StatusBadRequest, "Invalid or expired verification code", nil)
	case errors.Is(err, service.ErrSignupRejected):
		response.Error(c, http.StatusBadRequest, "Unable to complete signup; try signing in or use another email", nil)
	default:
		response.Error(c, http.StatusServiceUnavailable, "Email verification temporarily unavailable", nil)
	}
}

func (h *AuthHandler) VerifyEmail(c *gin.Context) {
	if !h.service.EmailOTPEnabled() {
		response.Error(c, http.StatusNotFound, "Endpoint not found", nil)
		return
	}
	var req struct {
		Email string `json:"email" binding:"required,email,max=255"`
		ChallengeID string `json:"challenge_id" binding:"required,len=32"`
		Code string `json:"code" binding:"required,len=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid verification request", nil)
		return
	}
	if err := h.service.VerifySignup(c.Request.Context(), req.Email, req.ChallengeID, req.Code); err != nil {
		signupOTPError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Email verified and account created", nil)
}
