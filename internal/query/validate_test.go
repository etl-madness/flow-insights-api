package query

import "testing"

func TestValidateReadOnly(t *testing.T) {
	tests := []struct {
		name    string
		sql     string
		wantErr bool
	}{
		{name: "select", sql: "SELECT status, COUNT(*) FROM dbo.pipeline_runs GROUP BY status"},
		{name: "cte", sql: "WITH totals AS (SELECT 1 AS n) SELECT n FROM totals"},
		{name: "insert", sql: "INSERT INTO dbo.pipeline_runs(status) VALUES ('FAIL')", wantErr: true},
		{name: "delete", sql: "DELETE FROM dbo.pipeline_runs", wantErr: true},
		{name: "multiple", sql: "SELECT 1; SELECT 2", wantErr: true},
		{name: "transaction", sql: "COMMIT", wantErr: true},
		{name: "pragma", sql: "PRAGMA table_info(pipeline_runs)", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateReadOnly(test.sql)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateReadOnly(%q) error = %v, wantErr %v", test.sql, err, test.wantErr)
			}
		})
	}
}
