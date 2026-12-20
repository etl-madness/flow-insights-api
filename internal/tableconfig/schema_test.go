package tableconfig

import (
	"database/sql"
	"os"
	"regexp"
	"testing"

	_ "modernc.org/sqlite"
)

func TestSQLiteSchemaDDL(t *testing.T) {
	content, err := os.ReadFile("../../docs/SCHEMA.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	start := regexp.MustCompile(`## SQLite initial DDL`).FindStringIndex(text)
	if start == nil {
		t.Fatal("SQLite DDL section not found")
	}
	remaining := text[start[1]:]
	end := regexp.MustCompile(`## Oracle initial DDL`).FindStringIndex(remaining)
	if end != nil {
		remaining = remaining[:end[0]]
	}
	fenceStart := regexp.MustCompile("(?s)```sql").FindStringIndex(remaining)
	if fenceStart == nil {
		t.Fatal("SQLite SQL block not found")
	}
	sqlStart := fenceStart[1]
	fenceEnd := regexp.MustCompile("```").FindStringIndex(remaining[sqlStart:])
	if fenceEnd == nil {
		t.Fatal("SQLite SQL block end not found")
	}
	block := remaining[sqlStart : sqlStart+fenceEnd[0]]
	block = regexp.MustCompile("^\\r?\\n").ReplaceAllString(block, "")

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(block); err != nil {
		t.Fatalf("SQLite DDL validation failed: %v", err)
	}

	rows, err := db.Query(`
		SELECT name
		FROM sqlite_master
		WHERE type = 'table'
		  AND name LIKE 'insights_%'
		ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		count++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if count != 7 {
		t.Fatalf("SQLite table count = %d, want 7", count)
	}

	if _, err := db.Exec(`INSERT INTO insights_audit_events (event_id, auth_identity) VALUES ('event-1', 'test-user')`); err != nil {
		t.Fatalf("SQLite auth_identity validation failed: %v", err)
	}
}
