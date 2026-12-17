package betterleaks

import "testing"

// Output that is not a report means the scan failed, NOT that the input was
// clean. Treating junk as "no findings" turns every crash into a silent pass.
func TestParseReportRejectsJunk(t *testing.T) {
	for _, in := range []string{"", "   ", "not json", "{}", "INF scanned 12 bytes"} {
		if _, readable := parseReport(in); readable {
			t.Errorf("parseReport(%q) reported a readable report", in)
		}
	}
}

func TestParseReportAcceptsAnEmptyReport(t *testing.T) {
	leaks, readable := parseReport("[]")
	if !readable {
		t.Fatal("[] is a valid report meaning nothing was found")
	}
	if len(leaks) != 0 {
		t.Errorf("got %v, want no leaks", leaks)
	}
}

func TestParseV2ReportAcceptsCompleteReports(t *testing.T) {
	empty, readable := parseV2Report(`{"schema_version":"1","findings":[],"scan":{"state":"complete"}}`)
	if !readable || len(empty) != 0 {
		t.Fatalf("expected a complete report without findings, got %v, %t", empty, readable)
	}

	got, readable := parseV2Report(`{
		"schema_version": "1",
		"findings": [{
			"rule_id": "fixture-rule",
			"location": {"start_line": 3},
			"match": {"value": "fixture value"}
		}],
		"scan": {"state": "complete"}
	}`)
	want := Leak{RuleID: "fixture-rule", StartLine: 3, Secret: "fixture value"}
	if !readable || len(got) != 1 || got[0] != want {
		t.Fatalf("expected %v, got %v, %t", want, got, readable)
	}
}

func TestParseV2ReportRequiresCompleteScan(t *testing.T) {
	tests := map[string]string{
		"legacy array":       `[]`,
		"malformed JSON":     `{"schema_version":"1","findings":[]`,
		"unknown schema":     `{"schema_version":"2","findings":[],"scan":{"state":"complete"}}`,
		"missing findings":   `{"schema_version":"1","scan":{"state":"complete"}}`,
		"null findings":      `{"schema_version":"1","findings":null,"scan":{"state":"complete"}}`,
		"missing scan state": `{"schema_version":"1","findings":[],"scan":{}}`,
		"incomplete scan":    `{"schema_version":"1","findings":[],"scan":{"state":"incomplete"}}`,
	}
	for name, report := range tests {
		t.Run(name, func(t *testing.T) {
			if _, readable := parseV2Report(report); readable {
				t.Fatal("accepted a report without a complete v2 scan")
			}
		})
	}
}
