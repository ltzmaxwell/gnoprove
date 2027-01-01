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
	reFltUse  = regexp.MustCompile(`\b(?:Flt|boxFlt|unboxFlt|fAdd|fSub|fMul|fDiv|fNeg|fLt|fLe|fEq|fRound32|fZero|fFromInt|fInt32|fToInt)\b`)
	reBitsUse = regexp.MustCompile(`\b(?:bAnd|bOr|bXor|bShl|bShr|bAndNot|bNot)\b`)
)

// detectCoreDomains reports whether emitted code in vpr actually uses the
// uninterpreted Flt (floating-point) or Bits (bitwise) domains. Multi-line and
// line comments are stripped first. Only the prelude's single declaration
// blocks for `domain GnoDyn`, `domain Flt`, and `domain Bits` appearing before
// any user `method`, `predicate`, or `adt` declaration are skipped; every other
// domain, method, function, predicate, field, or ADT referencing Flt or Bits
// is scanned (including code on the same line after a skipped domain's `}`).
func detectCoreDomains(vpr string) (usesFloats, usesBits bool) {
	if vpr == "" {
		return false, false
	}
	cleaned := stripViperComments(vpr)
	lines := strings.Split(cleaned, "\n")
	inSkippedDomain := false
	pastPrelude := false
	skipped := map[string]bool{}
	depth := 0
	scan := func(s string) {
		if !usesFloats && reFltUse.MatchString(s) {
			usesFloats = true
		}
		if !usesBits && reBitsUse.MatchString(s) {
			usesBits = true
		}
	}
	for _, code := range lines {
		trimmed := strings.TrimSpace(code)
		if !inSkippedDomain {
			if (strings.HasPrefix(trimmed, "method ") &&
				!strings.HasPrefix(trimmed, "method strLtTrans(") &&
				!strings.HasPrefix(trimmed, "method strLtTotal(")) ||
				strings.HasPrefix(trimmed, "predicate ") ||
				strings.HasPrefix(trimmed, "adt ") {
				pastPrelude = true
			}
			if !pastPrelude {
				if name := preludeCoreDomainName(trimmed); name != "" && !skipped[name] {
					skipped[name] = true
					inSkippedDomain = true
					depth = 0
				}
			}
		}
		if inSkippedDomain {
			tailStart := -1
			for i := 0; i < len(code); i++ {
				switch code[i] {
				case '{':
					depth++
				case '}':
					depth--
					if depth <= 0 {
						inSkippedDomain = false
						tailStart = i + 1
					}
				}
				if !inSkippedDomain {
					break
				}
			}
			if tailStart >= 0 && tailStart < len(code) {
				scan(code[tailStart:])
			}
		} else {
			scan(code)
		}
		if usesFloats && usesBits {
			return true, true
		}
	}
	return usesFloats, usesBits
}

func preludeCoreDomainName(trimmed string) string {
	for _, name := range []string{"GnoDyn", "Flt", "Bits"} {
		prefix := "domain " + name
		if trimmed == prefix || strings.HasPrefix(trimmed, prefix+" ") || strings.HasPrefix(trimmed, prefix+"{") {
			return name
		}
	}
	return ""
}

// withEmittedViper populates emitted-Viper core-subset signals (uninterpreted
// float/bit domains, measures, dynamic re-entry count, writes-through count,
// and inferred ownership count) on vr. Only when both vpr and t are present
// is ViperScanned set to true; otherwise grade() fails closed to conditional.
func (v *verdictRecord) withEmittedViper(t *translator, vpr string) {
	if vpr == "" {
		return
	}
	v.UsesFloats, v.UsesBits = detectCoreDomains(vpr)
	v.Measures = measuresOf(vpr)
	if t != nil {
		v.ReentrancyCount = len(t.dynamicHavocs(vpr))
		v.WritesThroughCount = len(t.launderWrites)
		v.InferredCount = len(t.inferredClauses())
		v.RawViperCount = len(t.userRawViper)
		v.OutsideRange = t.outsideRange(vpr)
		v.ViperScanned = true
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

	// 0. Fail closed when emitted Viper/translator signals were not scanned.
	if !v.ViperScanned {
		assumptions = append(assumptions, "emitted Viper not scanned for non-core domains/re-entry")
	}

	if len(v.OutsideRange) > 0 {
		assumptions = append(assumptions, v.rangeClause())
	}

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
	if n := v.NopanicPremisesCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d nopanic stub %s",
			n, plural(n, "premise")))
	}
	if n := v.InferredCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d inferred ownership %s",
			n, plural(n, "clause")))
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
	if n := v.RawViperCount; n > 0 {
		assumptions = append(assumptions, fmt.Sprintf("%d raw Viper %s (outside GnoVM core)",
			n, plural(n, "block")))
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

// rangeClause names what puts the run outside the tested range.
func (v verdictRecord) rangeClause() string {
	return "outside the tested range: " + strings.Join(rangeNames(v.OutsideRange), ", ")
}

// rangeLine says where a passing run leaves the tested range.
func (v verdictRecord) rangeLine() string {
	if g, _ := v.grade(); g == gradeNone || len(v.OutsideRange) == 0 {
		return ""
	}
	return "OUTSIDE THE TESTED RANGE (proved like the rest, by a part of this tool that is less tested): " + strings.Join(v.OutsideRange, ", ")
}
