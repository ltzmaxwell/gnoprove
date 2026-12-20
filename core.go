package main

// Small core subset detection and graded verdicts (docs/vm-core.md).
//
// Only a complete, vacuity-passing proof that stays inside the GnoVM core
// subset with zero unchecked assumptions earns grade "proved". Every other
// passing run earns grade "conditional" and lists its unchecked assumptions
// first.

import (
	"fmt"
	"regexp"
	"strings"
)

// verdictGrade distinguishes proofs inside the GnoVM core subset ("proved")
// from passing runs that rest on unchecked assumptions or fall outside the
// core ("conditional"). Non-passing runs carry gradeNone ("").
type verdictGrade string

const (
	gradeNone        verdictGrade = ""
	gradeProved      verdictGrade = "proved"
	gradeConditional verdictGrade = "conditional"
)

var (
	reFltUse  = regexp.MustCompile(`\b(?:Flt|fAdd|fSub|fMul|fDiv|fNeg|fLt|fLe|fEq|fRound32|fZero|fFromInt|fToInt)\b`)
	reBitsUse = regexp.MustCompile(`\b(?:bAnd|bOr|bXor|bShl|bShr|bAndNot|bNot)\b`)
)

// detectCoreDomains reports whether the emitted user declarations in vpr
// actually use the uninterpreted Flt (floating-point) or Bits (bitwise)
// domains. The prelude always declares both domains, so domain blocks and
// comments are excluded before scanning.
func detectCoreDomains(vpr string) (usesFloats, usesBits bool) {
	if vpr == "" {
		return false, false
	}
	// Strip the prelude domain declarations (`domain Bits { ... }`, `domain Flt { ... }`)
	// by scanning only emitted methods, functions, predicates, fields, and ADTs.
	lines := strings.Split(vpr, "\n")
	inDomain := false
	depth := 0
	for _, raw := range lines {
		code := stripViperComment(raw)
		trimmed := strings.TrimSpace(code)
		if !inDomain && strings.HasPrefix(trimmed, "domain ") {
			inDomain = true
			depth = 0
		}
		if inDomain {
			for i := 0; i < len(code); i++ {
				switch code[i] {
				case '{':
					depth++
				case '}':
					depth--
					if depth <= 0 {
						inDomain = false
					}
				}
			}
			continue
		}
		if !usesFloats && reFltUse.MatchString(code) {
			usesFloats = true
		}
		if !usesBits && reBitsUse.MatchString(code) {
			usesBits = true
		}
		if usesFloats && usesBits {
			return true, true
		}
	}
	return usesFloats, usesBits
}

// withEmittedViper populates emitted-Viper core-subset signals (uninterpreted
// float/bit domains, dynamic re-entry count, and writes-through count) on vr.
func (v *verdictRecord) withEmittedViper(t *translator, vpr string) {
	if vpr != "" {
		v.UsesFloats, v.UsesBits = detectCoreDomains(vpr)
		if t != nil {
			v.ReentrancyCount = len(t.dynamicHavocs(vpr))
			v.WritesThroughCount = len(t.launderWrites)
			if len(v.Measures) == 0 {
				v.Measures = measuresOf(vpr)
			}
		}
	}
}

// grade computes the canonical verdict grade ("proved" vs "conditional") and
// the ordered list of unchecked assumptions (most critical unchecked
// assumptions first) for a passing verdictRecord.
func (v verdictRecord) grade() (verdictGrade, []string) {
	if v.Backend != backendStatusVerified || v.FunctionsChecked == 0 || v.exitCode() != 0 {
		return gradeNone, nil
	}

	var assumptions []string

	// 1. Uninterpreted value domains (outside GnoVM core subset).
	if v.UsesFloats {
		assumptions = append(assumptions, "uninterpreted floating-point domain (Flt)")
	}
	if v.UsesBits {
		assumptions = append(assumptions, "uninterpreted bitwise operations domain (Bits)")
	}

	// 2. Unchecked premises, Lean-only premises, and assumed bodies first.
	if n := len(v.Premises); n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d unchecked %s (%s)",
			n, plural(n, "premise"), strings.Join(v.Premises, "; ")))
	}
	if n := len(v.PremisesLean); n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d Lean-claimed %s not re-checked by gnoprove",
			n, plural(n, "premise")))
	}
	if n := v.AssumedCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d assumed %s (body not translated)",
			n, plural(n, "contract")))
	}
	if n := len(v.PremisesTested); n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d oracle-tested %s (VM-sampled, not formally proved)",
			n, plural(n, "premise")))
	}
	if n := v.ReadsCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d pure-read %s assumed functional",
			n, plural(n, "assumption")))
	}
	if n := v.CallbacksCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d external callback %s bound",
			n, plural(n, "contract")))
	}
	if n := v.ReentrancyCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d dynamic re-entry %s",
			n, plural(n, "site")))
	}
	if n := v.WritesThroughCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d inter-realm writes-through %s",
			n, plural(n, "assertion")))
	}

	// 3. Unproved recursive or wildcard termination claims.
	var unprovedRec int
	for _, m := range v.Measures {
		if strings.Contains(m, fnRecursive) || strings.Contains(m, decreasesWild) {
			unprovedRec++
		}
	}
	if unprovedRec > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d unproved recursive/wildcard termination %s",
			unprovedRec, plural(unprovedRec, "claim")))
	}

	// 4. Incomplete coverage or non-core verification modes.
	if !v.ProbesRun || !v.probesPassed() {
		assumptions = append(assumptions, "vacuity probes not both PASS")
	}
	if n := v.FunctionsDropped; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d %s not translated/covered",
			n, plural(n, "function")))
	}
	if n := v.RefusedCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d refused %s",
			n, plural(n, "construct")))
	}
	if v.FuncFilter != "" {
		assumptions = append(assumptions, fmt.Sprintf("filtered scope (-func %s)", v.FuncFilter))
	}
	if v.SafetyOnly {
		assumptions = append(assumptions, "safety-only mode (author contracts not checked)")
	}
	if v.Excerpt {
		assumptions = append(assumptions, "package excerpt (not the full package)")
	}
	if v.GateMode {
		assumptions = append(assumptions, "gate mode (vacuity probes skipped)")
	}
	if v.Experimental {
		assumptions = append(assumptions, "experimental mode")
	}

	if len(assumptions) == 0 {
		return gradeProved, nil
	}
	return gradeConditional, assumptions
}

// gradeLine returns the CLI graded verdict line. For conditional runs,
// unchecked assumptions are listed immediately after "conditional".
func (v verdictRecord) gradeLine() string {
	g, assumptions := v.grade()
	switch g {
	case gradeProved:
		return "GRADE: proved (GnoVM core subset; zero unchecked assumptions)"
	case gradeConditional:
		return "GRADE: conditional — unchecked assumptions: " + strings.Join(assumptions, "; ")
	default:
		return ""
	}
}
