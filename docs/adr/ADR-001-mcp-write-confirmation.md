# ADR-001: Gate Tactical writes with MCP elicitation

## Status
Accepted

## Context
The `tactical.allow_write` setting controls tool availability but cannot establish approval for an individual remote action. Direct server-to-client elicitation during a tool call is incompatible with newer MCP protocol versions, so confirmation must use MCP multi-round-trip input requests.

## Decision
Every Tactical write returns an elicitation request before making a mutation. The approval state is signed, expires, is single-use, and is bound to the MCP session, tool name, arguments and operation description. Declined, missing, altered, expired or unsupported confirmations fail closed.

## Consequences
Clients that support MCP elicitation can present a separate confirmation for each write; clients that do not support it remain usable for reads but cannot execute writes. The connected client is responsible for presenting the request to the user, and Tactical API-key permissions remain an independent authorization boundary.
