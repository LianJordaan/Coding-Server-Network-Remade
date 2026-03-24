# Overview

## Services

- `services/orchestrator`: authoritative control plane and lifecycle API
- `services/node-agent`: per-machine worker that launches and saves plot servers
- `plugins/velocity-proxy`: dynamic routing and plot join handling
- `plugins/hub-server`: player-facing plot creation and management UX
- `plugins/plot-server`: mode enforcement, access checks, and activity reporting

## Current Local Implementation

- Metadata storage: PostgreSQL
- Plot snapshot storage: local filesystem zip snapshots under the node work directory
- Plot runtime: Paper server processes when a Paper jar is provided, otherwise mock mode
- Routing: Velocity plugin dynamically registers active plot servers by backend-reported host and port

## Lifecycle

1. Hub creates or starts a plot through the orchestrator.
2. Orchestrator selects a node and enqueues a start job.
3. Node agent restores a snapshot or clones the default template, injects plot config, and launches the plot runtime.
4. Node agent reports the instance as ready.
5. Hub tells Velocity to connect the player to the plot.
6. Plot server reports player activity back to the orchestrator.
7. After five minutes with zero players, the orchestrator enqueues a save.
8. Node agent snapshots the plot and reports it stored.

## Access Rules

- Public users can join active plots only when whitelist is off and the plot is in play mode.
- When whitelist is on, access is limited to the owner and players granted visitor, build, or dev roles.
- Dev world switching is only available in dev mode and only for players with dev access.
- Build mode keeps players in the play world but in creative.
