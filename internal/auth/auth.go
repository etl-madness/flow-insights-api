package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/etl-madness/flow-insights-api/internal/query"
	"github.com/etl-madness/flow-insights-api/internal/tableconfig"
	"golang.org/x/crypto/bcrypt"
)

type Principal struct {
	Identity    string
	AuthSource  string
	Groups      []string
	Roles       []string
	Permissions []string
}

type principalContextKey struct{}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

func (p Principal) HasPermission(permission string) bool {
	for _, candidate := range p.Permissions {
		if candidate == permission {
			return true
		}
	}
	return false
}

const (
	jwtClockSkewLeewaySeconds = int64(30)
	expectedInsightsAudience  = "flow-insights-api"
)

type Claims struct {
	Subject    string   `json:"sub"`
	Expiry     int64    `json:"exp"`
	NotBefore  int64    `json:"nbf,omitempty"`
	Issued     int64    `json:"iat"`
	JTI        string   `json:"jti,omitempty"`
	KID        string   `json:"kid,omitempty"`
	Roles      []string `json:"roles,omitempty"`
	AuthSource string   `json:"auth_src,omitempty"`
	Groups     []string `json:"groups,omitempty"`
	Issuer     string   `json:"iss,omitempty"`
	Audience   any      `json:"aud,omitempty"`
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
	now := time.Now().Unix()
	if claims.Expiry <= 0 {
		return nil, fmt.Errorf("JWT expiration is required")
	}
	if now >= claims.Expiry+jwtClockSkewLeewaySeconds {
		return nil, fmt.Errorf("JWT is expired")
	}
	if claims.NotBefore > 0 && now+jwtClockSkewLeewaySeconds < claims.NotBefore {
		return nil, fmt.Errorf("JWT is not yet valid")
	}
	if strings.TrimSpace(claims.Subject) == "" {
		return nil, fmt.Errorf("JWT subject is required")
	}
	if claims.Issuer != "" && claims.Issuer != "FlowAPI" {
		return nil, fmt.Errorf("invalid JWT issuer")
	}
	if !audienceMatches(claims.Audience, expectedInsightsAudience) {
		return nil, fmt.Errorf("invalid JWT audience")
	}
	claims.KID = keyID
	return &claims, nil
}

func audienceMatches(raw any, expected string) bool {
	if raw == nil {
		// Backward-compatible with older FlowAPI tokens that omit aud
		return true
	}
	switch aud := raw.(type) {
	case string:
		return strings.TrimSpace(aud) == "" || strings.EqualFold(strings.TrimSpace(aud), expected)
	case []any:
		if len(aud) == 0 {
			return true
		}
		for _, item := range aud {
			if s, ok := item.(string); ok && strings.EqualFold(strings.TrimSpace(s), expected) {
				return true
			}
		}
		return false
	case []string:
		if len(aud) == 0 {
			return true
		}
		for _, s := range aud {
			if strings.EqualFold(strings.TrimSpace(s), expected) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func isTokenStateUnavailableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") ||
		strings.Contains(msg, "invalid object name") ||
		strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "doesn't exist") ||
		strings.Contains(msg, "ora-00942") ||
		strings.Contains(msg, "permission was denied") ||
		strings.Contains(msg, "permission denied")
}

// IsTokenRevoked checks whether the given JWT jti has been revoked in FlowAPI's
// shared flow_api_token_state table. Gracefully returns false if the table is missing
// or inaccessible (logging a warning), matching FlowAPI's token_store.go behavior.
func IsTokenRevoked(ctx context.Context, dsn, jti string) (bool, error) {
	jti = strings.TrimSpace(jti)
	if jti == "" || strings.TrimSpace(dsn) == "" {
		return false, nil
	}
	driver, dialect, cleanDSN := query.ParseDSN(dsn)
	db, err := sql.Open(driver, cleanDSN)
	if err != nil {
		return false, err
	}
	defer db.Close()

	tableName := qualifySharedTable(dialect, "flow_api_token_state")
	p1, p2, p3 := "?", "?", "?"
	switch strings.ToLower(dialect) {
	case "sqlserver":
		p1, p2, p3 = "@p1", "@p2", "@p3"
	case "postgres":
		p1, p2, p3 = "$1", "$2", "$3"
	case "oracle":
		p1, p2, p3 = ":1", ":2", ":3"
	}
	queryText := fmt.Sprintf(
		"SELECT 1 FROM %s WHERE jti = %s AND token_kind = %s AND expires_at >= %s",
		tableName, p1, p2, p3,
	)
	cutoff := time.Now().UTC().Add(-time.Duration(jwtClockSkewLeewaySeconds) * time.Second)
	var marker int
	err = db.QueryRowContext(ctx, queryText, jti, "jwt_revoke", cutoff).Scan(&marker)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		if isTokenStateUnavailableErr(err) {
			log.Printf("[flow-insights-api] WARNING: token revocation table %q unavailable (%v); skipping revocation check", tableName, err)
			return false, nil
		}
		log.Printf("[flow-insights-api] ERROR: token revocation query failed on %q: %v", tableName, err)
		return false, err
	}
	return true, nil
}

func qualifySharedTable(dialect, baseName string) string {
	switch strings.ToLower(dialect) {
	case "sqlite", "mysql":
		return baseName
	default:
		schema := strings.TrimSpace(tableconfig.Active.Schema)
		if schema == "" {

			schema = "dbo"
		}
		log.Printf("[flow-insights-api] qualifySharedTable: %s.%s", schema, baseName)

		return schema + "." + baseName
	}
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

func ResolveFlowAPIPermission(ctx context.Context, dsn string, identities []string) (string, bool, error) {
	if len(identities) == 0 {
		return "", false, nil
	}
	driver, dialect, cleanDSN := query.ParseDSN(dsn)
	db, err := sql.Open(driver, cleanDSN)
	if err != nil {
		return "", false, err
	}
	defer db.Close()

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
	queryText := fmt.Sprintf(
		"SELECT permission, is_active FROM %s WHERE LOWER(username) = LOWER(%s)",
		tableName,
		placeholder,
	)

	bestPermission := ""
	bestRank := -1
	found := false
	for _, identity := range identities {
		identity = strings.TrimSpace(identity)
		if identity == "" {
			continue
		}
		var permission string
		var isActive any
		err := db.QueryRowContext(ctx, queryText, identity).Scan(&permission, &isActive)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return "", false, err
		}
		if !activeValue(isActive) {
			continue
		}
		found = true
		rank := FlowAPIPermissionRank(permission)
		if rank > bestRank {
			bestRank = rank
			bestPermission = strings.TrimSpace(permission)
		}
	}
	return bestPermission, found, nil
}

func activeValue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case int32:
		return typed != 0
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true") ||
			strings.TrimSpace(typed) == "1"
	default:
		return false
	}
}

func FlowAPIPermissionRank(permission string) int {
	tokens := strings.Split(strings.ToLower(permission), ",")
	rank := 0
	for _, token := range tokens {
		switch strings.TrimSpace(token) {
		case "all", "admin", "*":
			return 100
		case "write", "read-write":
			rank = maxRank(rank, 80)
		case "upload", "template-admin":
			rank = maxRank(rank, 70)
		case "execution-only", "execute", "template-viewer":
			rank = maxRank(rank, 50)
		case "read-only", "read", "viewer", "readonly":
			rank = maxRank(rank, 40)
		case "scoped", "granular", "acl":
			rank = maxRank(rank, 10)
		}
	}
	return rank
}

func maxRank(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func PrincipalForPermission(identity, authSource string, groups []string, permission string) Principal {
	roles := ReportingRolesForFlowAPIPermission(permission)
	permissions := PermissionsForRoles(roles)
	return Principal{
		Identity:    identity,
		AuthSource:  authSource,
		Groups:      append([]string(nil), groups...),
		Roles:       roles,
		Permissions: permissions,
	}
}

func ReportingRolesForFlowAPIPermission(permission string) []string {
	tokens := strings.Split(strings.ToLower(permission), ",")
	roles := []string{}
	seen := map[string]bool{}
	add := func(role string) {
		if !seen[role] {
			seen[role] = true
			roles = append(roles, role)
		}
	}
	for _, token := range tokens {
		switch strings.TrimSpace(token) {
		case "all", "admin", "*":
			add("insights_admin")
		case "write", "read-write", "upload":
			add("insights_builder")
		case "template-admin", "template-viewer":
			add("insights_viewer")
		case "read-only", "read", "viewer", "readonly":
			add("insights_viewer")
		case "execution-only", "execute", "scoped", "granular", "acl":
			// Pipeline-only permissions do not grant reporting access.
		}
	}
	return roles
}
