package jwt

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidToken = errors.New("token tidak valid")
	ErrExpiredToken = errors.New("token telah kedaluwarsa")
)

// CustomClaims menyimpan data payload yang ditanamkan di dalam JWT Access Token
type CustomClaims struct {
	UserID         string   `json:"user_id"`
	Username       string   `json:"username"`
	Role           string   `json:"role"`
	Permissions    []string `json:"permissions"`
	PractitionerID *string  `json:"practitioner_id,omitempty"`
	SiteID         *string  `json:"site_id,omitempty"`
	ScopeVersion   int      `json:"scope_version"`
	jwt.RegisteredClaims
}

// TokenInput memuat parameter pembuatan JWT Access Token dengan isolasi site dan scope version.
type TokenInput struct {
	UserID         string
	Username       string
	Role           string
	Permissions    []string
	PractitionerID *string
	SiteID         *string
	ScopeVersion   int
}

// GenerateAccessTokenWithScope membuat JWT Access Token dengan klaim site_id dan scope_version.
func GenerateAccessTokenWithScope(input TokenInput, secret string, duration time.Duration) (string, error) {
	now := time.Now()
	scopeVersion := input.ScopeVersion
	if scopeVersion <= 0 {
		scopeVersion = 1
	}

	claims := CustomClaims{
		UserID:         input.UserID,
		Username:       input.Username,
		Role:           input.Role,
		Permissions:    input.Permissions,
		PractitionerID: input.PractitionerID,
		SiteID:         input.SiteID,
		ScopeVersion:   scopeVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   input.UserID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(duration)),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    "hosim-go",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedToken, err := token.SignedString([]byte(secret))
	if err != nil {
		return "", fmt.Errorf("gagal menandatangani token: %w", err)
	}

	return signedToken, nil
}

// GenerateAccessToken membuat JWT Access Token berumur pendek (wrapper kompatibilitas default ScopeVersion=1).
func GenerateAccessToken(userID, username, role string, permissions []string, practitionerID *string, secret string, duration time.Duration) (string, error) {
	return GenerateAccessTokenWithScope(TokenInput{
		UserID:         userID,
		Username:       username,
		Role:           role,
		Permissions:    permissions,
		PractitionerID: practitionerID,
		ScopeVersion:   1,
	}, secret, duration)
}

// ValidateToken memverifikasi signature dan masa berlaku JWT Access Token
func ValidateToken(tokenString, secret string) (*CustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &CustomClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("metode algoritma tidak valid: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*CustomClaims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// GenerateRefreshToken menghasilkan string acak kriptografis yang aman sebagai Refresh Token
func GenerateRefreshToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("gagal menghasilkan random bytes: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}
