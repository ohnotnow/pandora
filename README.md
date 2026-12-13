# Pandora

A Discord bot that answers questions about your Sentry issues, using Claude and Sentry's hosted MCP server.

## What it does

Mention the bot in a channel (or DM it, if you're on the allow list) and it will look things up in Sentry for you. For example:

```
@Pandora could you look into sentry issue MYAPP-1234?
@Pandora what are the latest unresolved issues across the org?
@Pandora could you look into that myapp issue? Ta!
```

When you mention it in a channel, Pandora reads the previous 20 messages in that channel, including any Sentry alert embeds. It also remembers the last 10 messages of its conversation with each person for two hours.

Claude decides which Sentry tools to call. The bot only offers it an allowlist of tools: read-only ones for issues, events, traces, logs, releases, monitors and the Sentry docs, plus three that can change things. Those are `update_issue` (resolve, ignore, reopen, assign or change priority), `add_issue_note` and `analyze_issue_with_seer`.

It also has a few commands:

- `!ask <question>` asks a question without needing a mention
- `!status` shows whether it's connected to Sentry and how many tools it has
- `!forget` clears your conversation memory
- `!memory` shows how many messages it remembers from your conversation

## Prerequisites

- A Discord bot token, from the [Discord developer portal](https://discord.com/developers/applications). Turn on the **Message Content** intent for the bot, and give its role the "View Channels", "Send Messages" and "Read Message History" permissions.
- An Anthropic API key.
- A Sentry user auth token. The bot uses Sentry's hosted MCP server at `https://mcp.sentry.dev/mcp`, which works with sentry.io but not with self-hosted Sentry.
- Docker to run it, or Go 1.27 or later to run it directly.

## Getting started

Clone the repo:

```bash
git clone https://github.com/ohnotnow/pandora.git
cd pandora
```

Create a `.env` file in the project root:

```
DISCORD_BOT_TOKEN=your-discord-bot-token
ANTHROPIC_API_KEY=your-anthropic-api-key
SENTRY_AUTH_TOKEN=your-sentry-auth-token
DISCORD_SERVER_ID=the-id-of-your-discord-server

# Optional
SENTRY_ORG_SLUG=your-sentry-org
DISCORD_USER_IDS=comma,separated,user,ids
```

| Variable | Required | What it's for |
|---|---|---|
| `DISCORD_BOT_TOKEN` | yes | The bot's Discord token |
| `ANTHROPIC_API_KEY` | yes | Your Anthropic API key |
| `SENTRY_AUTH_TOKEN` | yes | A Sentry user auth token |
| `DISCORD_SERVER_ID` | yes | The only Discord server the bot will answer in |
| `SENTRY_ORG_SLUG` | no | Scopes the Sentry connection to one organisation |
| `DISCORD_USER_IDS` | no | Users who may DM the bot |

Then run it:

```bash
go run .
```

### Running with Docker

`run.sh` builds the image and runs a container named after the bot, reading its settings from `.env.<name>`:

```bash
cp .env .env.pandora
./run.sh pandora
```

`.env` files are kept out of the image by `.dockerignore`.

## Giving the bot new abilities

The tools Claude can use are listed in the `allowedTools` map in `sentry.go`. To let the bot do something new, add the tool's name there. At startup the bot logs any allowlisted tool that Sentry's server no longer offers.

## Contributing

Fork or clone the repo, run `go mod download`, make your change and run the tests:

```bash
go test ./...
```

There's also a test that connects to the real Sentry MCP server. It reads `SENTRY_AUTH_TOKEN` (and `SENTRY_ORG_SLUG`, if set) from `.env`:

```bash
PANDORA_LIVE=1 go test -run Live ./...
```

Pull requests are welcome.

## Licence

MIT. See [LICENSE](LICENSE).
