package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/etl-madness/flow-insights-api/internal/query"
	"golang.org/x/crypto/bcrypt"
)

type Claims struct {
	Subject string   `json:"sub"`
	Expiry  int64    `json:"exp"`
	Issued  int64    `json:"iat"`
	KID     string   `json:"kid,omitempty"`
	Roles   []string `json:"roles,omitempty"`
}

type JWTValidator struct {
	Keys       map[string][]byte
	CurrentKID string
}

func NewJWTValidator(keys map[string]string, currentKID string) *JWTValidator {
	parsed := make(map[string][]byte, len(keys))
	for keyID, key := range keys {
		parsed[keyID] = []byte(key)
	}
	return &JWTValidator{Keys: parsed, CurrentKID: currentKID}
}

func (v *JWTValidator) Validate(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid JWT")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid JWT header")
	}
	var header struct {
		Algorithm string `json:"alg"`
		KID       string `json:"kid"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, fmt.Errorf("invalid JWT header")
	}
	if header.Algorithm != "HS256" {
		return nil, fmt.Errorf("unsupported JWT algorithm")
	}
	keyID := header.KID
	if keyID == "" {
		keyID = v.CurrentKID
	}
	key, ok := v.Keys[keyID]
	if !ok {
		return nil, fmt.Errorf("unknown JWT key ID")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, fmt.Errorf("invalid JWT signature")
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return nil, fmt.Errorf("invalid JWT signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid JWT payload")
	}
	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, fmt.Errorf("invalid JWT payload")
	}
	if claims.Expiry > 0 && time.Now().Unix() >= claims.Expiry {
		return nil, fmt.Errorf("JWT is expired")
	}
	if claims.Subject == "" {
		return nil, fmt.Errorf("JWT subject is required")
	}
	claims.KID = keyID
	return &claims, nil
}

func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func AuthenticateBasic(ctx context.Context, dsn, username, password string) (bool, error) {
	driver, dialect, cleanDSN := query.ParseDSN(dsn)
	db, err := sql.Open(driver, cleanDSN)
	if err != nil {
		return false, err
	}
	defer db.Close()

	var storedHash string
	var isActive bool
	tableName := "dbo.flow_api_users"
	switch strings.ToLower(dialect) {
	case "sqlite", "mysql":
		tableName = "flow_api_users"
	}
	placeholder := "?"
	switch strings.ToLower(dialect) {
	case "sqlserver":
		placeholder = "@p1"
	case "postgres":
		placeholder = "$1"
	case "oracle":
		placeholder = ":1"
	}
	var queryText string
	if strings.EqualFold(strings.ToLower(dialect), "sqlite") {
		queryText = fmt.Sprintf("SELECT password_hash, is_active FROM %s WHERE lower(username) = lower(%s)", tableName, placeholder)
	} else {
		queryText = fmt.Sprintf("SELECT password_hash, is_active FROM %s WHERE LOWER(username) = LOWER(%s)", tableName, placeholder)
	}
	err = db.QueryRowContext(ctx,
		queryText,
		username,
	).Scan(&storedHash, &isActive)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !isActive {
		return false, nil
	}
	return VerifyPassword(storedHash, password), nil
}
