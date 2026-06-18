package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/auth"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

const refreshKeyPrefix = "refresh:"

type AuthService struct {
	users  repository.UserRepository
	tokens *auth.TokenManager
	cache  cache.Cache
}

func NewAuthService(users repository.UserRepository, tokens *auth.TokenManager, cache cache.Cache) *AuthService {
	return &AuthService{users: users, tokens: tokens, cache: cache}
}

func (s *AuthService) Register(ctx context.Context, in domain.RegisterInput) (*domain.User, auth.TokenPair, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, auth.TokenPair{}, fmt.Errorf("hash password: %w", err)
	}

	role := in.Role
	if role == "" {
		role = domain.RoleViewer
	}

	user, err := s.users.Create(ctx, in.Email, string(hash), role)
	if err != nil {
		return nil, auth.TokenPair{}, err
	}

	pair, err := s.issueTokens(ctx, user.ID, user.Role)
	if err != nil {
		return nil, auth.TokenPair{}, err
	}

	return user, pair, nil
}

func (s *AuthService) Login(ctx context.Context, in domain.LoginInput) (*domain.User, auth.TokenPair, error) {
	user, err := s.users.GetByEmail(ctx, in.Email)
	if err != nil {
		return nil, auth.TokenPair{}, domain.ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		return nil, auth.TokenPair{}, domain.ErrInvalidCredentials
	}

	pair, err := s.issueTokens(ctx, user.ID, user.Role)
	if err != nil {
		return nil, auth.TokenPair{}, err
	}

	return user, pair, nil
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (auth.TokenPair, error) {
	claims, err := s.tokens.Parse(refreshToken)
	if err != nil {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}
	if claims.Type != "refresh" {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}

	key := refreshKeyPrefix + claims.ID
	storedUserID, err := s.cache.Get(ctx, key)
	if err != nil || string(storedUserID) != claims.Subject {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}

	_ = s.cache.Del(ctx, key)

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}

	return s.issueTokens(ctx, userID, claims.Role)
}

func (s *AuthService) issueTokens(ctx context.Context, userID uuid.UUID, role domain.Role) (auth.TokenPair, error) {
	pair, err := s.tokens.NewPair(userID, role)
	if err != nil {
		return auth.TokenPair{}, fmt.Errorf("generate tokens: %w", err)
	}

	claims, err := s.tokens.Parse(pair.RefreshToken)
	if err != nil {
		return auth.TokenPair{}, err
	}

	key := refreshKeyPrefix + claims.ID
	if err := s.cache.Set(ctx, key, []byte(userID.String()), s.tokens.RefreshTTL()); err != nil {
		return auth.TokenPair{}, fmt.Errorf("store refresh token: %w", err)
	}

	return pair, nil
}
