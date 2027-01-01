package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestProductionRE2UnicodeWordSemantics(t *testing.T) {
	compiled := regexp.MustCompile(`(?i)^\w+$`)
	if compiled.MatchString("секрет") {
		t.Fatal("Go RE2 unexpectedly treated Unicode letters as \\w; fixture runner must preserve production semantics")
	}
}

func TestStableRuleRequiresFalsePositiveFixture(t *testing.T) {
	root := t.TempDir()
	tp := filepath.Join(root, "dlp", "dlp-example-true-positive.txt")
	if err := os.MkdirAll(filepath.Dir(tp), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(tp, []byte("token_example\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	passes, failures := testRules([]rule{{id: "dlp-example", status: "stable", pattern: `token_\w+`}}, root)
	if passes != 1 {
		t.Fatalf("passes = %d, want 1", passes)
	}
	if len(failures) != 1 || !strings.Contains(failures[0], "no false-positive fixture") {
		t.Fatalf("failures = %v", failures)
	}
}

func TestEveryRuleRequiresTruePositiveFixture(t *testing.T) {
	passes, failures := testRules([]rule{{id: "injection-example", status: "experimental", pattern: `ignore`}}, t.TempDir())
	if passes != 0 || len(failures) != 1 || !strings.Contains(failures[0], "no true-positive fixture") {
		t.Fatalf("passes=%d failures=%v", passes, failures)
	}
}

func TestABAValidatorMatchesProductionChecksum(t *testing.T) {
	compiled := regexp.MustCompile(`(?i)\b(?:routing|aba)[\s:=]+\d{9}\b`)
	if !effectiveMatch(compiled, "aba", "routing: 011000015") {
		t.Fatal("valid ABA routing number rejected")
	}
	if effectiveMatch(compiled, "aba", "routing: 123456789") {
		t.Fatal("invalid ABA routing checksum accepted")
	}
}

func TestParseRulesRejectsMissingStatus(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "bundle.yaml")
	content := "rules:\n  - id: injection-example\n    pattern:\n      regex: 'ignore'\n"
	if err := os.WriteFile(bundle, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err := parseRules(bundle)
	if err == nil || !strings.Contains(err.Error(), "missing or unsupported status") {
		t.Fatalf("parseRules error = %v", err)
	}
}

func TestParseRulesRejectsDuplicateIDs(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "bundle.yaml")
	content := "rules:\n" +
		"  - id: dlp-example\n" +
		"    status: stable\n" +
		"    pattern:\n" +
		"      regex: 'first'\n" +
		"  - id: dlp-example\n" +
		"    status: experimental\n" +
		"    pattern:\n" +
		"      regex: 'second'\n"
	if err := os.WriteFile(bundle, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err := parseRules(bundle)
	if err == nil || !strings.Contains(err.Error(), `duplicate rule id "dlp-example"`) {
		t.Fatalf("parseRules error = %v", err)
	}
}

func TestParseRulesRejectsMalformedFirstRuleID(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "bundle.yaml")
	content := "rules:\n" +
		"  - id: dlp example\n" +
		"    status: stable\n" +
		"    pattern:\n" +
		"      regex: 'first'\n"
	if err := os.WriteFile(bundle, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err := parseRules(bundle)
	if err == nil || !strings.Contains(err.Error(), "malformed rule id line") {
		t.Fatalf("parseRules error = %v", err)
	}
}

func TestParseRulesRejectsNonCanonicalRuleIDKey(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "bundle.yaml")
	content := "rules:\n" +
		"  - id : dlp-example\n" +
		"    status: stable\n" +
		"    pattern:\n" +
		"      regex: 'first'\n"
	if err := os.WriteFile(bundle, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err := parseRules(bundle)
	if err == nil || !strings.Contains(err.Error(), "malformed rule id line") {
		t.Fatalf("parseRules error = %v", err)
	}
}

func TestParseRulesRejectsMalformedLaterRuleIDBeforeOverwrite(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "bundle.yaml")
	content := "rules:\n" +
		"  - id: dlp-first\n" +
		"    status: stable\n" +
		"    pattern:\n" +
		"      regex: 'first'\n" +
		"  - id: dlp second\n" +
		"    status: experimental\n" +
		"    pattern:\n" +
		"      regex: 'second'\n"
	if err := os.WriteFile(bundle, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err := parseRules(bundle)
	if err == nil || !strings.Contains(err.Error(), "malformed rule id line") {
		t.Fatalf("parseRules error = %v", err)
	}
}

func TestIdentifierValidators(t *testing.T) {
	for _, tc := range []struct {
		name, validator, pattern, input string
		want                            bool
	}{
		{"DEA valid lower", "dea", `\b[ABFMPRSX][A-Z9]\d{7}\b`, "fa" + "9876547", true},
		{"DEA invalid labeled", "dea", `\b[ABFMPRSX][A-Z9]\d{7}\b`, "DEA: fa" + "9876543", false},
		{"DEA label", "dea", `\bDEA:\s+[ABFMPRSX][A-Z9]\d{7}\b`, "DEA: AB" + "1234563", true},
		{"DEA later valid", "dea", `\b[ABFMPRSX][A-Z9]\d{7}\b`, "fa" + "9876543 AB" + "1234563", true},
		{"NPI valid", "npi", `\bnpi:\s+[12]\d{9}\b`, "NPI: 1234567893", true},
		{"NPI invalid", "npi", `\bnpi:\s+[12]\d{9}\b`, "NPI: 1234567890", false},
		{"NPI later valid", "npi", `\bnpi:\s+[12]\d{9}\b`, "NPI: 1234567890; NPI: 1234567893", true},
		{"ABA invalid prefix", "aba", `\brouting:\s+\d{9}\b`, "routing: 130000006", false},
		{"ABA valid", "aba", `\brouting:\s+\d{9}\b`, "routing: 021000021", true},
		{"shape unchanged", "", `\b[ABFMPRSX][A-Z9]\d{7}\b`, "fa" + "9876543", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := effectiveMatch(regexp.MustCompile("(?i)"+tc.pattern), tc.validator, tc.input); got != tc.want {
				t.Fatalf("match=%v, want=%v", got, tc.want)
			}
		})
	}
}

func TestUnknownValidatorFailsFixtureRun(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "dlp")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dlp-example-true-positive.txt"), []byte("example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, failures := testRules([]rule{{id: "dlp-example", status: "experimental", pattern: "example", validator: "unknown"}}, root)
	if len(failures) != 1 || !strings.Contains(failures[0], "does not support validator") {
		t.Fatalf("failures=%v", failures)
	}
}
