package risk

type RiskFunc func(*UpdateRisk) string

func NaiveRisk(ur UpdateRisk) string {
	if ur.Error != nil {
		// If there were errors loading module, risk is unclear.
		return RiskUnknown
	}
	if len(ur.IncompatibleChanges) > 0 {
		return RiskHigh
	}
	return RiskLow
}
