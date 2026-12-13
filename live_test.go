package main

import (
	"encoding/json"
	"os"
	"testing"
)

// TestLiveSentryToolSchemas connects to the real Sentry MCP server and checks
// every allowlisted tool converts to a valid Claude tool definition.
// Run with: PANDORA_LIVE=1 go test -run Live ./...
func TestLiveSentryToolSchemas(t *testing.T) {
	if os.Getenv("PANDORA_LIVE") == "" {
		t.Skip("set PANDORA_LIVE=1 to run against the real Sentry server")
	}
	if err := loadDotEnv(".env"); err != nil {
		t.Fatal(err)
	}
	s := NewSentry(os.Getenv("SENTRY_AUTH_TOKEN"), os.Getenv("SENTRY_ORG_SLUG"))
	if err := s.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	params := toolParams(s.Tools())
	t.Logf("%d tools offered to Claude", len(params))
	if len(params) == 0 {
		t.Fatal("no tools")
	}
	for _, p := range params {
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("%s: %v", p.OfTool.Name, err)
		}
		var got struct {
			Name        string         `json:"name"`
			InputSchema map[string]any `json:"input_schema"`
		}
		json.Unmarshal(b, &got)
		if got.InputSchema["type"] != "object" {
			t.Errorf("%s: input_schema type = %v", got.Name, got.InputSchema["type"])
		}
		if _, ok := got.InputSchema["properties"]; !ok {
			t.Errorf("%s: input_schema has no properties", got.Name)
		}
	}
	first, _ := json.MarshalIndent(params[0], "", "  ")
	t.Logf("example:\n%s", first)
}
