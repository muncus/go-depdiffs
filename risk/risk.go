package risk

import "golang.org/x/exp/apidiff"

const RiskUnknown = "unknown"
const RiskLow = "low"
const RiskMedium = "medium"
const RiskHigh = "high"

type UpdateRisk struct {
	Path                string
	CurrentVersion      string
	UpdateVersion       string
	IncompatibleChanges []apidiff.Change
	Risk                string
	Error               error
}
