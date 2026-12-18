package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

type Claims struct {
	Version int64 `json:"sv"`
	jwt.RegisteredClaims
}

type Issuer struct {
	secret []byte
	ttl    time.Duration
}

func NewIssuer(secret []byte, ttl time.Duration) *Issuer {
	return &Issuer{
		secret: secret,
		ttl:    ttl,
	}
}

func (i *Issuer) Sign(userID uuid.UUID) (string, error) {
	return i.signVersion(userID, 0)
}

func (i *Issuer) signVersion(userID uuid.UUID, version int64) (string, error) {
	now := time.Now()
	claims := Claims{
		Version: version,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(i.ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(i.secret)
}

func (i *Issuer) Parse(token string) (uuid.UUID, error) {
	id, _, err := i.ParseSession(token)
	return id, err
}
func (i *Issuer) ParseSession(token string) (uuid.UUID, int64, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return i.secret, nil
	})
	if err != nil {
		return uuid.Nil, 0, err
	}
	if !parsed.Valid {
		return uuid.Nil, 0, errors.New("invalid token")
	}

	if err := validate.UUID(claims.Subject); err != nil {
		return uuid.Nil, 0, err
	}
	userID, _ := uuid.Parse(claims.Subject)
	return userID, claims.Version, nil
}
