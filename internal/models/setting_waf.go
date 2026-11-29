package models

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// WAF modes and rule-set lines accepted by the WAF setting group.
const (
	WAFModeDetection = "detection"
	WAFModeBlock     = "block"

	WAFCRSLatest = "latest"
	WAFCRSLTS    = "lts"

	// WAFDefaultRefreshHours is how often the IP lists are downloaded again
	// when the operator has not chosen an interval.
	WAFDefaultRefreshHours = 24
)

// WAF is the setting group of the web application firewall (Coraza + OWASP
// CRS). The zero value is a disabled WAF, which is what an installation that
// predates the feature gets.
type WAF struct {
	Enabled bool `json:"enabled"`
	// Mode is WAFModeDetection (log only) or WAFModeBlock.
	Mode string `json:"mode"`
	// CRS picks the rule-set line: WAFCRSLatest or WAFCRSLTS.
	CRS string `json:"crs"`
	// Paranoia is the CRS blocking paranoia level, 1 (fewest false
	// positives) to 4.
	Paranoia int `json:"paranoia"`
	// RefreshHours is the IP list download interval, 1 to 720.
	RefreshHours int `json:"refresh_hours"`
}

// Normalized returns a copy with every unset field replaced by its default.
func (v WAF) Normalized() WAF {
	if v.Mode == "" {
		v.Mode = WAFModeDetection
	}
	if v.CRS == "" {
		v.CRS = WAFCRSLatest
	}
	if v.Paranoia == 0 {
		v.Paranoia = 1
	}
	if v.RefreshHours == 0 {
		v.RefreshHours = WAFDefaultRefreshHours
	}
	return v
}

// Validate is ...
func (v WAF) Validate() error {
	v = v.Normalized()
	return validation.ValidateStruct(&v,
		validation.Field(&v.Mode, validation.In(WAFModeDetection, WAFModeBlock)),
		validation.Field(&v.CRS, validation.In(WAFCRSLatest, WAFCRSLTS)),
		validation.Field(&v.Paranoia, validation.Min(1), validation.Max(4)),
		validation.Field(&v.RefreshHours, validation.Min(1), validation.Max(720)),
	)
}

// WAFIPSource is one downloaded IP list: where it comes from and how its last
// download went.
type WAFIPSource struct {
	// ID is a stable short hash of the URL; it names the file on disk.
	ID  string `json:"id"`
	URL string `json:"url"`
	// Entries is the number of valid lines in the last good download.
	Entries int `json:"entries"`
	// LastOK is the unix time of the last good download, zero if none.
	LastOK int64 `json:"last_ok"`
	// LastError is the failure of the last attempt, empty when it succeeded.
	LastError string `json:"last_error,omitempty"`
	// LastTry is the unix time of the last attempt, good or not.
	LastTry int64 `json:"last_try"`
}

// WAFPathRule restricts a URL prefix to a downloaded IP allowlist.
// Anyone not in the list who requests a URL under Path gets a 403.
type WAFPathRule struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	URL       string `json:"url"`
	Entries   int    `json:"entries"`
	LastOK    int64  `json:"last_ok"`
	LastError string `json:"last_error,omitempty"`
	LastTry   int64  `json:"last_try"`
	// RuleID is the Coraza SecRule id assigned at creation (1010–1099).
	RuleID  int    `json:"rule_id"`
	Message string `json:"msg,omitempty"`
}

// WAFIPLists holds the allow and block list sources and path-scoped IP rules.
type WAFIPLists struct {
	Allow     []WAFIPSource `json:"allow"`
	Block     []WAFIPSource `json:"block"`
	PathRules []WAFPathRule `json:"path_rules,omitempty"`
}
