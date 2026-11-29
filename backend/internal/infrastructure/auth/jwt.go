package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// DevFallbackSecret signs tokens only when JWT_SECRET is unset outside production; production start-up rejects it.
const DevFallbackSecret = "super-secret-payroll-enterprise-jwt-key-2024"

var JwtSecretKey = []byte(DevFallbackSecret)

// TokenTTL is how long a new token lives; main sets it from JWT_TTL.
var TokenTTL = 24 * time.Hour

type Claims struct {
	UserID             string `json:"user_id"`
	CompanyID          string `json:"company_id"`
	EmployeeExternalID string `json:"employee_external_id"`
	Email              string `json:"email"`
	Role               string `json:"role"`
	Name               string `json:"name"`
	jwt.RegisteredClaims
}

// dummy is a bcrypt hash of a throwaway value, used to spend the same time as a real comparison.
var dummy, _ = bcrypt.GenerateFromPassword([]byte("timing-equaliser-not-a-password"), 10)

// HashPassword hashes a raw password using bcrypt
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	return string(bytes), err
}

// CheckPasswordHash compares a password with its hash
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// GenerateToken generates a signed JWT token for an authenticated user (valid for TokenTTL)
func GenerateToken(userID, companyID, employeeExternalID, email, role, name string) (string, error) {
	claims := Claims{
		UserID:             userID,
		CompanyID:          companyID,
		EmployeeExternalID: employeeExternalID,
		Email:              email,
		Role:               role,
		Name:               name,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TokenTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(JwtSecretKey)
}

// ValidateToken parses and validates a JWT token string
func ValidateToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return JwtSecretKey, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid or expired token")
}

// DummyHash returns a hash that never matches a real password.
func DummyHash() string { return string(dummy) }
