package autosys

import "testing"

func TestNormalizeStatus(t *testing.T) {
	tests := map[string]string{
		"RUNNING":    "running",
		"SUCCEEDED":  "success",
		"TERMINATED": "success",
		"FAILURE":    "failed",
		"WAITING":    "waiting",
		"ON_HOLD":    "inactive",
		"":           "unknown",
	}
	for input, expected := range tests {
		if actual := NormalizeStatus(input); actual != expected {
			t.Fatalf("NormalizeStatus(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestNormalizeJob(t *testing.T) {
	job := NormalizeJob("NIGHTLY", "FAILURE")
	if job.JobName != "NIGHTLY" || job.Status != "failed" || job.RawStatus != "FAILURE" {
		t.Fatalf("job = %+v", job)
	}
}
