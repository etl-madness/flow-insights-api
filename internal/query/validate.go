package query

import (
	"fmt"
	"regexp"
	"strings"
)

var forbiddenStatement = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|MERGE|DROP|ALTER|CREATE|TRUNCATE|GRANT|REVOKE|CALL|EXEC|EXECUTE|COMMIT|ROLLBACK|SAVEPOINT|ATTACH|DETACH|VACUUM|REINDEX)\b`)

func ValidateReadOnly(sqlText string) error {
	sqlText = strings.TrimSpace(sqlText)
	if sqlText == "" {
		return fmt.Errorf("SQL is required")
	}
	sqlText = strings.TrimSpace(sqlText)
	withoutTrailingSemicolon := strings.TrimSpace(strings.TrimSuffix(sqlText, ";"))
	if strings.Contains(withoutTrailingSemicolon, ";") {
		return fmt.Errorf("multi-statement SQL is not allowed")
	}
	sqlText = withoutTrailingSemicolon
	if forbiddenStatement.MatchString(sqlText) {
		return fmt.Errorf("statement contains a forbidden write or transaction operation")
	}

	first := strings.ToUpper(strings.Fields(sqlText)[0])
	switch first {
	case "SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN":
		return nil
	default:
		return fmt.Errorf("only read-only SQL statements are allowed")
	}
}
