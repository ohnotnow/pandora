package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const sentryMCPURL = "https://mcp.sentry.dev/mcp"

// maxToolResultChars caps how much of one tool result is passed to Claude.
const maxToolResultChars = 60_000

// allowedTools is every Sentry MCP tool the bot may use. Anything the server
// offers that isn't listed here is never shown to Claude. Add a name here to
// give the bot a new ability.
var allowedTools = map[string]bool{
	// Finding things
	"whoami":               true,
	"find_organizations":   true, // only offered when not scoped to one org
	"find_teams":           true,
	"find_projects":        true,
	"find_project_members": true,
	"find_releases":        true,
	"get_release_details":  true,
	"get_sentry_resource":  true,

	// Issues and events
	"search_issues":          true,
	"get_issue_details":      true,
	"get_issue_activity":     true,
	"get_issue_breadcrumbs":  true,
	"get_issue_tag_values":   true,
	"get_issue_user_reports": true,
	"get_event_stacktrace":   true,
	"search_issue_events":    true,
	"find_related_issues":    true,

	// Searching telemetry
	"search_errors":       true,
	"search_logs":         true,
	"search_traces":       true,
	"search_metrics":      true,
	"get_trace_details":   true,
	"get_span_details":    true,
	"get_replay_details":  true,
	"find_dropped_events": true,

	// Cron and uptime monitors (read-only)
	"find_monitors":              true,
	"get_monitor_details":        true,
	"find_uptime_monitors":       true,
	"get_uptime_monitor_details": true,

	// Sentry docs
	"search_docs": true,
	"get_doc":     true,

	// The only tools that change anything
	"update_issue":            true, // resolve / ignore / reopen / assign / priority
	"add_issue_note":          true,
	"analyze_issue_with_seer": true,
}

// filterTools keeps the allowlisted tools, sorted by name so the request is
// stable for prompt caching, and reports allowlisted names the server lacks.
func filterTools(all []*mcp.Tool) (allowed []*mcp.Tool, missing []string) {
	offered := map[string]bool{}
	for _, t := range all {
		offered[t.Name] = true
		if allowedTools[t.Name] {
			allowed = append(allowed, t)
		}
	}
	for name := range allowedTools {
		if !offered[name] && name != "find_organizations" {
			missing = append(missing, name)
		}
	}
	slices.SortFunc(allowed, func(a, b *mcp.Tool) int { return strings.Compare(a.Name, b.Name) })
	slices.Sort(missing)
	return allowed, missing
}

// sentryBearer adds Sentry's non-OAuth auth header to every request.
type sentryBearer struct {
	token string
	next  http.RoundTripper
}

func (s sentryBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Sentry-Bearer "+s.token)
	return s.next.RoundTrip(r)
}

// Sentry is a connection to Sentry's hosted MCP server.
type Sentry struct {
	url        string
	httpClient *http.Client

	mu      sync.Mutex
	session *mcp.ClientSession
	tools   []*mcp.Tool
}

func NewSentry(token, org string) *Sentry {
	url := sentryMCPURL
	if org != "" {
		url += "/" + org
	}
	return &Sentry{
		url:        url,
		httpClient: &http.Client{Transport: sentryBearer{token: token, next: http.DefaultTransport}},
	}
}

// Connect (re)connects and refreshes the tool list.
func (s *Sentry) Connect(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != nil {
		s.session.Close()
		s.session, s.tools = nil, nil
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "pandora", Version: version}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             s.url,
		HTTPClient:           s.httpClient,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return fmt.Errorf("connecting to Sentry MCP: %w", err)
	}

	var all []*mcp.Tool
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			session.Close()
			return fmt.Errorf("listing Sentry tools: %w", err)
		}
		all = append(all, tool)
	}
	allowed, missing := filterTools(all)
	if len(missing) > 0 {
		slog.Warn("allowlisted Sentry tools the server no longer offers", "tools", missing)
	}
	s.session, s.tools = session, allowed
	return nil
}

func (s *Sentry) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.session != nil
}

func (s *Sentry) Tools() []*mcp.Tool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tools)
}

func (s *Sentry) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != nil {
		s.session.Close()
		s.session = nil
	}
}

// Call runs one tool and returns its text and whether it failed. A failed
// connection is retried once on a fresh session.
func (s *Sentry) Call(ctx context.Context, name string, args any) (string, bool) {
	if !allowedTools[name] {
		return "Tool " + name + " is not allowed.", true
	}
	res, err := s.call(ctx, name, args)
	if err != nil && ctx.Err() == nil {
		slog.Warn("Sentry tool call failed, reconnecting", "tool", name, "err", err)
		if cerr := s.Connect(ctx); cerr != nil {
			return "Could not reach Sentry: " + cerr.Error(), true
		}
		res, err = s.call(ctx, name, args)
	}
	if err != nil {
		return "Error: " + err.Error(), true
	}
	return resultText(res), res.IsError
}

func (s *Sentry) call(ctx context.Context, name string, args any) (*mcp.CallToolResult, error) {
	s.mu.Lock()
	session := s.session
	s.mu.Unlock()
	if session == nil {
		return nil, errors.New("not connected to Sentry")
	}
	if args == nil {
		args = map[string]any{}
	}
	return session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
}

func resultText(res *mcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	if len(parts) == 0 && res.StructuredContent != nil {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			parts = append(parts, string(b))
		}
	}
	text := strings.Join(parts, "\n")
	if text == "" {
		return "No result"
	}
	if len(text) > maxToolResultChars {
		text = strings.ToValidUTF8(text[:maxToolResultChars], "") + "\n[result truncated]"
	}
	return text
}
