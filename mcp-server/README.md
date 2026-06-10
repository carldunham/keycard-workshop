# Keycard Workshop: Support Escalation MCP Server

An MCP server that lets an AI agent triage customer support tickets and escalate them to engineering as Linear issues.

It works. It is also **deliberately insecure** — that's the point. Over the workshop you'll find the leaks and fix them with [Keycard](https://keycard.ai).

## What it does

| Tool | What it does |
| --- | --- |
| `get_support_tickets` | Reads support tickets (local JSON for now) |
| `escalate_ticket` | Creates a Linear issue from a ticket |
| `delete_issue` | Trashes a Linear issue |

## Prerequisites

- Node.js >= 20.12
- The shared workshop Linear API key and team ID (provided by the instructor)

## Setup

```bash
npm install
cp .env.example .env
# paste LINEAR_API_KEY and LINEAR_TEAM_ID into .env
npm run dev
```

The MCP endpoint is `http://localhost:8000/mcp`. Connect your coding agent to it and ask it to look at the open support tickets.

## Workshop

The chapter-by-chapter guide lives on the workshop docs site. Start at the first chapter and work through in order.
