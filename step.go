package sagas

import (
	"fmt"
	"strings"
)

// FailurePolicy sets what a saga does when a step's compensation fails or ends unknown after its attempts. The empty
// value means Block.
type FailurePolicy string

const (
	// Block blocks every compensation that waits on a compensation that fails or ends unknown after its attempts.
	// Other branches go on. It is the default.
	Block FailurePolicy = "block"
	// Continue goes on with the compensations that remain.
	Continue FailurePolicy = "continue"
	// BlockAll makes a compensation of this step that fails or ends unknown after its attempts block every compensation
	// that did not start. A saga with a BlockAll step lets the compensations of one level begin together, up to the
	// concurrency limit, and begins the next level only after all of them end. The level of a step is 0 when no step
	// after it, directly or not, has a Compensate, and otherwise one more than the highest level among those steps.
	BlockAll FailurePolicy = "block-all"
)

const nameRule = `name may hold only ASCII letters, digits, "-", "_" and "." and must start with a letter or a digit`

func checkName(name string) ruleList {
	if name == "" {
		return ruleList{"empty name"}
	}

	valid := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	}

	for i := range len(name) {
		if c := name[i]; !valid(c) && (i == 0 || !strings.ContainsRune("-_.", rune(c))) {
			return ruleList{nameRule}
		}
	}

	return nil
}

func checkSettings(s *StepReport) ruleList {
	var rules ruleList

	if s.AttemptTimeout < 0 {
		rules = append(rules, "AttemptTimeout is negative")
	}

	rules = append(rules, checkRetry("RetryPolicy", s.RetryPolicy)...)
	rules = append(rules, checkRetry("RecoveryPolicy", s.RecoveryPolicy.retry())...)

	if s.RecoveryPolicy.AttemptTimeout < 0 {
		rules = append(rules, "RecoveryPolicy.AttemptTimeout is negative")
	}

	switch s.FailurePolicy {
	case "", Block, Continue, BlockAll:
	default:
		rules = append(rules, fmt.Sprintf("unknown compensation failure policy %q", string(s.FailurePolicy)))
	}

	if s.FailurePolicy != "" && !s.Compensate {
		rules = append(rules, "FailurePolicy without Compensate")
	}

	return rules
}

func checkRetry(prefix string, p RetryPolicy) ruleList {
	var rules ruleList

	if p.Attempts < UnlimitedAttempts {
		rules = append(rules, prefix+".Attempts is negative and not UnlimitedAttempts")
	}

	if p.Initial < 0 {
		rules = append(rules, prefix+".Initial is negative")
	}

	if p.Max < 0 {
		rules = append(rules, prefix+".Max is negative")
	}

	switch {
	case p.Multiplier < 0:
		rules = append(rules, prefix+".Multiplier is negative")
	case p.Multiplier > 0 && p.Multiplier < 1:
		rules = append(rules, prefix+".Multiplier is below 1")
	default:
	}

	if p.Initial >= 0 && p.Max >= 0 && p.maxDelay() < p.initial() {
		rules = append(rules, prefix+".Max is below "+prefix+".Initial after defaults")
	}

	return rules
}
