package autosys

import "strings"

type JobStatus struct {
	JobName   string `json:"job_name"`
	Status    string `json:"status"`
	RawStatus string `json:"raw_status,omitempty"`
}

func NormalizeStatus(raw string) string {
	status := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(status, "run"), strings.Contains(status, "start"):
		return "running"
	case strings.Contains(status, "success"), strings.Contains(status, "succeed"), strings.Contains(status, "terminat"), strings.Contains(status, "complete"):
		return "success"
	case strings.Contains(status, "fail"), strings.Contains(status, "error"):
		return "failed"
	case strings.Contains(status, "wait"), strings.Contains(status, "pend"), strings.Contains(status, "queue"):
		return "waiting"
	case strings.Contains(status, "inactive"), strings.Contains(status, "off"), strings.Contains(status, "hold"):
		return "inactive"
	default:
		return "unknown"
	}
}

func NormalizeJob(jobName, rawStatus string) JobStatus {
	return JobStatus{JobName: jobName, Status: NormalizeStatus(rawStatus), RawStatus: rawStatus}
}
