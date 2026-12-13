// Pandora is a Discord bot that answers questions about Sentry issues,
// using Claude and Sentry's hosted MCP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/bwmarrin/discordgo"
)

var version = "dev"

const (
	memoryTurns    = 10
	memoryTTL      = 2 * time.Hour
	connectTimeout = 30 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run() error {
	if err := loadDotEnv(".env"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("reading .env: %w", err)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sentry := NewSentry(cfg.SentryToken, cfg.SentryOrg)
	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	if err := sentry.Connect(cctx); err != nil {
		slog.Error("could not connect to Sentry, will retry on first question", "err", err)
	} else {
		slog.Info("connected to Sentry", "tools", len(sentry.Tools()))
	}
	cancel()
	defer sentry.Close()

	dg, err := discordgo.New("Bot " + cfg.DiscordToken)
	if err != nil {
		return fmt.Errorf("creating Discord session: %w", err)
	}
	dg.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentsDirectMessages | discordgo.IntentsMessageContent

	bot := &Bot{
		ctx:       ctx,
		cfg:       cfg,
		assistant: &Assistant{client: anthropic.NewClient(), sentry: sentry},
		sentry:    sentry,
		memory:    NewMemory(memoryTurns, memoryTTL),
	}
	dg.AddHandler(bot.onMessage)
	dg.AddHandler(func(s *discordgo.Session, r *discordgo.Ready) {
		slog.Info("connected to Discord", "user", r.User.Username)
	})

	if err := dg.Open(); err != nil {
		return fmt.Errorf("connecting to Discord: %w", err)
	}
	defer dg.Close()

	<-ctx.Done()
	slog.Info("shutting down")
	return nil
}
