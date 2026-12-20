package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

func signToken(t *testing.T, keyID, key string) string {
	t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": "HS256", "typ": "JWT", "kid": keyID})
	payload, _ := json.Marshal(map[string]any{"sub": "test-user", "exp": time.Now().Add(time.Hour).Unix(), "roles": []string{"insights_viewer"}})
	headerEncoded := base64.RawURLEncoding.EncodeToString(header)
	payloadEncoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(headerEncoded + "." + payloadEncoded))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return headerEncoded + "." + payloadEncoded + "." + signature
}

func TestJWTValidation(t *testing.T) {
	validator := NewJWTValidator(map[string]string{"primary": "test-signing-key", "next": "next-signing-key"}, "primary")
	token := signToken(t, "next", "next-signing-key")
	claims, err := validator.Validate(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "test-user" || claims.KID != "next" {
		t.Fatalf("claims = %+v", claims)
	}
	if _, err := validator.Validate("bad.token"); err == nil {
		t.Fatal("bad token should fail")
	}
	if _, err := validator.Validate(signToken(t, "unknown", "unknown-key")); err == nil {
		t.Fatal("unknown key should fail")
	}
}

func TestVerifyPasswordAndAuthenticateBasic(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(string(hash), "secret") {
		t.Fatal("password verification failed")
	}
	if VerifyPassword(string(hash), "wrong") {
		t.Fatal("wrong password should fail")
	}

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE flow_api_users (
		username TEXT, password_hash TEXT, is_active INTEGER
	); INSERT INTO flow_api_users VALUES ('alice', ?, 1)`, string(hash)); err != nil {
		t.Fatal(err)
	}

	dbPath := t.TempDir() + "/auth.db"
	db.Close()
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE flow_api_users (
		username TEXT, password_hash TEXT, is_active INTEGER
	); INSERT INTO flow_api_users VALUES ('alice', ?, 1)`, string(hash)); err != nil {
		t.Fatal(err)
	}

	valid, err := AuthenticateBasic(context.Background(), "sqlite://"+dbPath, "alice", "secret")
	if err != nil || !valid {
		t.Fatalf("AuthenticateBasic = %v, %v", valid, err)
	}
	valid, err = AuthenticateBasic(context.Background(), "sqlite://"+dbPath, "missing", "secret")
	if err != nil || valid {
		t.Fatalf("missing AuthenticateBasic = %v, %v", valid, err)
	}
}

func signCustomToken(t *testing.T, keyID, key, algorithm string, payload map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": algorithm, "typ": "JWT", "kid": keyID})
	payloadBytes, _ := json.Marshal(payload)
	headerEncoded := base64.RawURLEncoding.EncodeToString(header)
	payloadEncoded := base64.RawURLEncoding.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(headerEncoded + "." + payloadEncoded))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return headerEncoded + "." + payloadEncoded + "." + signature
}

func TestJWTValidationFailureBranches(t *testing.T) {
	validator := NewJWTValidator(map[string]string{"primary": "test-key"}, "primary")
	if _, err := validator.Validate("one.two"); err == nil {
		t.Fatal("two-part token should fail")
	}
	if _, err := validator.Validate(signCustomToken(t, "primary", "test-key", "none", map[string]any{"sub": "user"})); err == nil {
		t.Fatal("unsupported algorithm should fail")
	}
	if _, err := validator.Validate(signCustomToken(t, "primary", "test-key", "HS256", map[string]any{"sub": "user", "exp": time.Now().Add(-time.Hour).Unix()})); err == nil {
		t.Fatal("expired token should fail")
	}
	if _, err := validator.Validate(signCustomToken(t, "primary", "test-key", "HS256", map[string]any{"exp": time.Now().Add(time.Hour).Unix()})); err == nil {
		t.Fatal("missing subject should fail")
	}
	if _, err := validator.Validate(signCustomToken(t, "unknown", "test-key", "HS256", map[string]any{"sub": "user", "exp": time.Now().Add(time.Hour).Unix()})); err == nil {
		t.Fatal("unknown key should fail")
	}
}

func TestResolveFlowAPIPermissionAndPrincipal(t *testing.T) {
	dbPath := t.TempDir() + "/roles.db"
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE flow_api_users (
			username TEXT PRIMARY KEY,
			password_hash TEXT NOT NULL,
			permission TEXT NOT NULL,
			is_active INTEGER NOT NULL DEFAULT 1
		);
		INSERT INTO flow_api_users(username,password_hash,permission,is_active)
			VALUES ('alice','','read-only',1);
		INSERT INTO flow_api_users(username,password_hash,permission,is_active)
			VALUES ('EXAMPLE\Flow_Insights_Admins','', 'all',1);
	`); err != nil {
		t.Fatal(err)
	}

	permission, found, err := ResolveFlowAPIPermission(context.Background(), "sqlite://"+dbPath, []string{"EXAMPLE\\Flow_Insights_Admins"})
	if err != nil || !found || permission != "all" {
		t.Fatalf("group permission = %q, %v, %v", permission, found, err)
	}
	principal := PrincipalForPermission("user", "ad", []string{"EXAMPLE\\Flow_Insights_Admins"}, permission)
	if !principal.HasPermission("insights:dashboard:view") ||
		!principal.HasPermission("insights:dashboard:delete") {
		t.Fatalf("admin principal = %+v", principal)
	}

	permission, found, err = ResolveFlowAPIPermission(context.Background(), "sqlite://"+dbPath, []string{"alice"})
	if err != nil || !found || permission != "read-only" {
		t.Fatalf("user permission = %q, %v, %v", permission, found, err)
	}
	principal = PrincipalForPermission("alice", "local", nil, permission)
	if !principal.HasPermission("insights:dashboard:view") ||
		principal.HasPermission("insights:dashboard:create") {
		t.Fatalf("viewer principal = %+v", principal)
	}
}

func TestPrincipalContextAndActiveValues(t *testing.T) {
	ctx := WithPrincipal(context.Background(), Principal{
		Identity:    "alice",
		Permissions: []string{"insights:dashboard:view"},
	})
	principal, ok := PrincipalFromContext(ctx)
	if !ok || principal.Identity != "alice" || !principal.HasPermission("insights:dashboard:view") {
		t.Fatalf("principal context = %+v, %v", principal, ok)
	}
	if activeValue(true) != true ||
		activeValue(int(1)) != true ||
		activeValue(int64(1)) != true ||
		activeValue(int32(1)) != true ||
		activeValue("true") != true ||
		activeValue("1") != true ||
		activeValue(false) != false ||
		activeValue("false") != false {
		t.Fatal("activeValue coverage failed")
	}
	if FlowAPIPermissionRank("all") != 100 ||
		FlowAPIPermissionRank("write") != 80 ||
		FlowAPIPermissionRank("upload") != 70 ||
		FlowAPIPermissionRank("execution-only") != 50 ||
		FlowAPIPermissionRank("read-only") != 40 ||
		FlowAPIPermissionRank("scoped") != 10 {
		t.Fatal("permission rank mapping failed")
	}
	if maxRank(10, 20) != 20 || maxRank(30, 20) != 30 {
		t.Fatal("maxRank failed")
	}
}
