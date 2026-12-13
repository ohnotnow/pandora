package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
)

// Config holds the bot's settings, read from the environment (and ./.env).
type Config struct {
	DiscordToken   string
	SentryToken    string
	SentryOrg      string          // optional: scopes the Sentry MCP connection to one org
	ServerID       string          // the only Discord server the bot answers in
	AllowedUserIDs map[string]bool // users who may DM the bot
}

func loadConfig() (Config, error) {
	cfg := Config{
		DiscordToken:   os.Getenv("DISCORD_BOT_TOKEN"),
		SentryToken:    os.Getenv("SENTRY_AUTH_TOKEN"),
		SentryOrg:      os.Getenv("SENTRY_ORG_SLUG"),
		ServerID:       os.Getenv("DISCORD_SERVER_ID"),
		AllowedUserIDs: csvSet(os.Getenv("DISCORD_USER_IDS")),
	}

	var missing []string
	for name, v := range map[string]string{
		"DISCORD_BOT_TOKEN": cfg.DiscordToken,
		"SENTRY_AUTH_TOKEN": cfg.SentryToken,
		"DISCORD_SERVER_ID": cfg.ServerID,
	} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return cfg, errors.New("missing required settings: " + strings.Join(missing, ", "))
	}
	return cfg, nil
}

// loadDotEnv sets any KEY=value pairs from path that aren't already in the
// environment, so real environment variables (e.g. docker --env-file) win.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	for k, v := range parseDotEnv(f) {
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
	return nil
}

func parseDotEnv(r io.Reader) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		} else if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		out[strings.TrimSpace(k)] = v
	}
	return out
}

func csvSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out[p] = true
		}
	}
	return out
}
