package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestParseDotEnv(t *testing.T) {
	got := parseDotEnv(strings.NewReader(`
# comment
PLAIN=abc
QUOTED="has spaces"
SINGLE='x=y'
export EXPORTED=1
TRAILING=value # a comment
NOEQUALS
`))
	want := map[string]string{"PLAIN": "abc", "QUOTED": "has spaces", "SINGLE": "x=y", "EXPORTED": "1", "TRAILING": "value"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestLoadConfigReportsMissingSettings(t *testing.T) {
	t.Setenv("DISCORD_BOT_TOKEN", "x")
	t.Setenv("SENTRY_AUTH_TOKEN", "")
	t.Setenv("DISCORD_SERVER_ID", "")
	_, err := loadConfig()
	if err == nil || !strings.Contains(err.Error(), "SENTRY_AUTH_TOKEN") || !strings.Contains(err.Error(), "DISCORD_SERVER_ID") {
		t.Fatalf("err = %v", err)
	}
	t.Setenv("SENTRY_AUTH_TOKEN", "x")
	t.Setenv("DISCORD_SERVER_ID", "1")
	if _, err := loadConfig(); err != nil {
		t.Fatal(err)
	}
}

func TestFilterTools(t *testing.T) {
	all := []*mcp.Tool{{Name: "update_issue"}, {Name: "delete_dashboard"}, {Name: "search_issues"}, {Name: "submit_feedback_to_sentry_team"}}
	allowed, missing := filterTools(all)

	var names []string
	for _, tool := range allowed {
		names = append(names, tool.Name)
	}
	if got := strings.Join(names, ","); got != "search_issues,update_issue" {
		t.Errorf("allowed = %s", got)
	}
	for _, m := range missing {
		if m == "search_issues" || m == "find_organizations" {
			t.Errorf("%s should not be reported missing", m)
		}
	}
	if len(missing) != len(allowedTools)-3 {
		t.Errorf("missing has %d names, want %d", len(missing), len(allowedTools)-3)
	}
}

func TestSentryCallRefusesToolsOffTheAllowlist(t *testing.T) {
	s := NewSentry("token", "")
	text, isError := s.Call(t.Context(), "delete_dashboard", nil)
	if !isError || !strings.Contains(text, "not allowed") {
		t.Errorf("got %q, %v", text, isError)
	}
}

func TestMemory(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	m := NewMemory(4, time.Hour)
	m.now = func() time.Time { return now }

	t.Run("keeps only the last turns, starting with a user turn", func(t *testing.T) {
		for i := range 3 {
			m.Add("alice", roleUser, "q"+string(rune('0'+i)))
			m.Add("alice", roleAssistant, "a"+string(rune('0'+i)))
		}
		h := m.History("alice")
		if len(h) != 4 || h[0].Text != "q1" || h[0].Role != roleUser {
			t.Fatalf("history = %+v", h)
		}
	})

	t.Run("users don't share memory", func(t *testing.T) {
		m.Add("bob", roleUser, "hello")
		if m.Count("bob") != 1 || m.Count("alice") != 4 {
			t.Errorf("bob=%d alice=%d", m.Count("bob"), m.Count("alice"))
		}
	})

	t.Run("forget clears one user only", func(t *testing.T) {
		m.Forget("bob")
		if m.Count("bob") != 0 || m.Count("alice") != 4 {
			t.Errorf("bob=%d alice=%d", m.Count("bob"), m.Count("alice"))
		}
	})

	t.Run("old turns expire", func(t *testing.T) {
		now = now.Add(2 * time.Hour)
		if n := m.Count("alice"); n != 0 {
			t.Errorf("count = %d after expiry", n)
		}
	})

	t.Run("a leading assistant turn is dropped", func(t *testing.T) {
		m.Add("carol", roleAssistant, "orphan")
		m.Add("carol", roleUser, "q")
		h := m.History("carol")
		if len(h) != 1 || h[0].Role != roleUser {
			t.Errorf("history = %+v", h)
		}
	})
}

func TestShouldRespond(t *testing.T) {
	cfg := Config{ServerID: "server", AllowedUserIDs: map[string]bool{"vip": true}}
	msg := func(author, guild string, bot bool) *discordgo.Message {
		return &discordgo.Message{GuildID: guild, Author: &discordgo.User{ID: author, Bot: bot}}
	}
	cases := []struct {
		name string
		m    *discordgo.Message
		want bool
	}{
		{"member in our server", msg("someone", "server", false), true},
		{"other server", msg("someone", "elsewhere", false), false},
		{"DM from a stranger", msg("someone", "", false), false},
		{"DM from an allowed user", msg("vip", "", false), true},
		{"another bot", msg("robot", "server", true), false},
	}
	for _, c := range cases {
		if got := shouldRespond(cfg, c.m); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestStripMention(t *testing.T) {
	if got := stripMention("<@123> look at MYAPP-1 <@!123>", "123"); got != "look at MYAPP-1" {
		t.Errorf("got %q", got)
	}
}

func TestSplitMessage(t *testing.T) {
	if parts := splitMessage("short", 2000); len(parts) != 1 || parts[0] != "short" {
		t.Errorf("short: %q", parts)
	}

	words := strings.Repeat("word ", 1000) // 5000 chars
	parts := splitMessage(words, 2000)
	if len(parts) != 3 {
		t.Fatalf("got %d parts", len(parts))
	}
	for _, p := range parts {
		if utf8.RuneCountInString(p) > 2000 {
			t.Errorf("part too long: %d", utf8.RuneCountInString(p))
		}
		if strings.HasPrefix(p, " ") || strings.HasSuffix(strings.TrimSpace(p), "wor") {
			t.Errorf("split mid-word or with leading space: %q...", p[:10])
		}
	}

	unbroken := strings.Repeat("é", 4500)
	parts = splitMessage(unbroken, 2000)
	if len(parts) != 3 || utf8.RuneCountInString(parts[0]) != 2000 {
		t.Errorf("hard cut: %d parts, first %d runes", len(parts), utf8.RuneCountInString(parts[0]))
	}
}

func TestInputSchemaPassesSchemaThrough(t *testing.T) {
	raw := map[string]any{
		"$schema":  "https://json-schema.org/draft/2020-12/schema",
		"type":     "object",
		"required": []any{"text"},
		"properties": map[string]any{
			"text":    map[string]any{"type": "string"},
			"project": map[string]any{"type": []any{"string", "null"}, "default": nil},
		},
		"additionalProperties": false,
	}
	b, err := json.Marshal(inputSchema(raw))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	json.Unmarshal(b, &got)

	if got["type"] != "object" || got["additionalProperties"] != false {
		t.Errorf("top level lost: %s", b)
	}
	props, _ := got["properties"].(map[string]any)
	project, _ := props["project"].(map[string]any)
	if types, _ := project["type"].([]any); len(types) != 2 {
		t.Errorf("nullable type lost: %s", b)
	}
	if req, _ := got["required"].([]any); len(req) != 1 || req[0] != "text" {
		t.Errorf("required lost: %s", b)
	}
}

func TestFormatHistory(t *testing.T) {
	at := time.Date(2026, 12, 13, 9, 30, 0, 0, time.UTC)
	newestFirst := []*discordgo.Message{
		{Author: &discordgo.User{ID: "bot", Username: "pandora"}, Content: strings.Repeat("x", 1000), Timestamp: at.Add(2 * time.Minute)},
		{Author: &discordgo.User{ID: "u1", Username: "dev", GlobalName: "Dev Person"}, Content: "ugh, that again", Timestamp: at.Add(time.Minute)},
		{
			Author:    &discordgo.User{ID: "sentry", Username: "Sentry", Bot: true},
			Timestamp: at,
			Embeds: []*discordgo.MessageEmbed{{
				Title:       "QueryException: deadlock",
				Description: "MYAPP-W2 via [Discord]",
				Footer:      &discordgo.MessageEmbedFooter{Text: "MYAPP-W2 via Discord"},
			}},
		},
	}
	got := formatHistory(newestFirst, "bot")
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines:\n%s", len(lines), got)
	}
	if lines[0] != "[13 Dec 09:30] Sentry:" {
		t.Errorf("oldest first: %q", lines[0])
	}
	if lines[1] != "  [embed] QueryException: deadlock | MYAPP-W2 via [Discord] | MYAPP-W2 via Discord" {
		t.Errorf("embed line: %q", lines[1])
	}
	if lines[2] != "[13 Dec 09:31] Dev Person: ugh, that again" {
		t.Errorf("person line: %q", lines[2])
	}
	if !strings.HasPrefix(lines[3], "[13 Dec 09:32] pandora (you): xxx") || utf8.RuneCountInString(lines[3]) > 640 {
		t.Errorf("bot line not marked or not truncated: %d chars", utf8.RuneCountInString(lines[3]))
	}
}

func TestBuildPrompt(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 35, 0, 0, time.UTC)
	got := buildPrompt("[13 Dec 09:30] Sentry:\n", "Dev Person", "look into that one?", now)
	for _, want := range []string{"<channel_history>\n[13 Dec 09:30] Sentry:\n</channel_history>", "It is now 13 Dec 09:35 UTC. Dev Person asks:\nlook into that one?"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(buildPrompt("", "Dev", "hi", now), "channel_history") {
		t.Error("empty history should add no history block")
	}
}
