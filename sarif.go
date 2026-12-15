package main

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
)

const sarifSchemaURL = "https://json.schemastore.org/sarif-2.1.0.json"

type sarifLog struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool       sarifTool        `json:"tool"`
	Results    []sarifResult    `json:"results"`
	Properties map[string]any   `json:"properties,omitempty"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules,omitempty"`
}

type sarifRule struct {
	ID               string           `json:"id"`
	ShortDescription sarifMessage     `json:"shortDescription"`
	DefaultConfig    sarifRuleConfig  `json:"defaultConfiguration"`
}

type sarifRuleConfig struct {
	Level string `json:"level"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations,omitempty"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           *sarifRegion          `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

func sarifRuleMeta(kind, rule string) (id, desc, level string) {
	switch kind {
	case "verification_failure":
		return "gnoprove/verification-failure", "Formal verification assertion or contract failed", "error"
	case "vacuity":
		return "gnoprove/vacuity", "Contract or function body is vacuous (unsatisfiable or unreachable exit)", "error"
	case "strict_ai":
		if rule != "" {
			return "gnoprove/strict-ai/" + rule, "Strict AI soundness gate violation (" + rule + ")", "error"
		}
		return "gnoprove/strict-ai", "Strict AI soundness gate violation", "error"
	case "fault":
		return "gnoprove/internal-fault", "Internal translation or prover fault", "error"
	case "refusal":
		return "gnoprove/refusal", "Construct refused by gnoprove sound subset", "warning"
	default:
		return "gnoprove/" + kind, "gnoprove diagnostic", "warning"
	}
}

func buildSARIFLog(r jsonReport) sarifLog {
	ruleSeen := map[string]bool{}
	var rules []sarifRule
	results := make([]sarifResult, 0, len(r.Diagnostics))

	for _, d := range r.Diagnostics {
		id, desc, level := sarifRuleMeta(d.Kind, d.Rule)
		if !ruleSeen[id] {
			ruleSeen[id] = true
			rules = append(rules, sarifRule{
				ID:               id,
				ShortDescription: sarifMessage{Text: desc},
				DefaultConfig:    sarifRuleConfig{Level: level},
			})
		}
		var parts []string
		if d.Func != "" {
			parts = append(parts, d.Func+": "+d.Message)
		} else {
			parts = append(parts, d.Message)
		}
		if d.Where != "" {
			parts = append(parts, "counterexample: "+d.Where)
		}
		if d.Hint != "" {
			parts = append(parts, "hint: "+d.Hint)
		}
		res := sarifResult{
			RuleID:  id,
			Level:   level,
			Message: sarifMessage{Text: strings.Join(parts, " | ")},
		}
		file := d.File
		if file == "" {
			file = r.Input
		}
		if file != "" {
			loc := sarifLocation{
				PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifactLocation{URI: filepath.ToSlash(file)},
				},
			}
			if d.Line > 0 {
				loc.PhysicalLocation.Region = &sarifRegion{StartLine: d.Line}
			}
			res.Locations = []sarifLocation{loc}
		}
		results = append(results, res)
	}

	vr := verdictRecordFromJSON(r)
	return sarifLog{
		Version: "2.1.0",
		Schema:  sarifSchemaURL,
		Runs: []sarifRun{
			{
				Tool: sarifTool{
					Driver: sarifDriver{
						Name:           "gnoprove",
						Version:        r.Version,
						InformationURI: "https://github.com/ltzmaxwell/gnoprove",
						Rules:          rules,
					},
				},
				Results: results,
				Properties: map[string]any{
					"verdict":     vr.sarifVerdict(),
					"scope":       vr.Filter,
					"covered":     vr.FunctionsChecked,
					"dropped":     vr.FunctionsDropped,
					"strictAI":    r.StrictAI,
					"autoFold":    r.AutoFold,
					"reproStatus": r.ReproStatus,
				},
			},
		},
	}
}

func writeSARIFReport(w io.Writer, r jsonReport) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(buildSARIFLog(r))
}

// buildMergedSARIFLog combines diagnostics from multiple target reports (e.g.
// from -config gnoprove.toml) into one valid SARIF 2.1.0 run for GitHub Code
// Scanning, deduplicating rule definitions across targets.
func buildMergedSARIFLog(reports []jsonReport) sarifLog {
	ruleSeen := map[string]bool{}
	var rules []sarifRule
	results := make([]sarifResult, 0)
	version := proverVersion()
	totalCovered := 0
	totalDropped := 0
	failedTargets := 0

	for _, r := range reports {
		if r.Version != "" {
			version = r.Version
		}
		vr := verdictRecordFromJSON(r)
		totalCovered += vr.FunctionsChecked
		totalDropped += vr.FunctionsDropped
		if vr.exitCode() != 0 {
			failedTargets++
		}
		sub := buildSARIFLog(r)
		if len(sub.Runs) == 0 {
			continue
		}
		for _, rule := range sub.Runs[0].Tool.Driver.Rules {
			if !ruleSeen[rule.ID] {
				ruleSeen[rule.ID] = true
				rules = append(rules, rule)
			}
		}
		results = append(results, sub.Runs[0].Results...)
	}

	verdict := "passed"
	if failedTargets > 0 {
		verdict = "failed"
	}
	return sarifLog{
		Version: "2.1.0",
		Schema:  sarifSchemaURL,
		Runs: []sarifRun{
			{
				Tool: sarifTool{
					Driver: sarifDriver{
						Name:           "gnoprove",
						Version:        version,
						InformationURI: "https://github.com/ltzmaxwell/gnoprove",
						Rules:          rules,
					},
				},
				Results: results,
				Properties: map[string]any{
					"verdict":       verdict,
					"targets":       len(reports),
					"failedTargets": failedTargets,
					"covered":       totalCovered,
					"dropped":       totalDropped,
				},
			},
		},
	}
}

func writeMergedSARIFReport(w io.Writer, reports []jsonReport) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(buildMergedSARIFLog(reports))
}

func writeStructuredReport(w io.Writer, r jsonReport, asSARIF bool) error {
	if asSARIF {
		return writeSARIFReport(w, r)
	}
	return writeJSONReport(w, r)
}
