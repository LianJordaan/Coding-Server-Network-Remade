# Dynamic Coding Servers

Monorepo for a self-hosted Minecraft platform with:

- Velocity proxy for routing players
- Hub server plugin for plot UX
- Per-plot Paper servers with play and coding worlds
- Orchestrator web service for lifecycle and storage
- Node agent for launching and saving plot servers on worker machines

This repository is implemented as a runnable first version with a local development mode and a path to multi-node deployment.

## Structure

- `services/orchestrator`: Go control plane and lifecycle API
- `services/node-agent`: Go worker that launches and saves plot servers
- `plugins/shared`: shared Java HTTP client and backend models
- `plugins/hub-server`: Paper hub plugin for plot UX
- `plugins/plot-server`: Paper plot plugin for access and mode enforcement
- `plugins/velocity-proxy`: Velocity plugin for dynamic routing
- `templates/plots/default`: default template copied into new plots when no snapshot exists
- `scripts`: PowerShell helper scripts for checking prerequisites, building, and starting local services
- `docs`: architecture and runbooks

## Current implementation status

Implemented:

- Plot creation, listing, start, stop, mode switching, whitelist toggle, role assignment, addon assignment APIs
- Rank and addon metadata storage in PostgreSQL
- Node registration, heartbeat, job queueing, and job completion flow
- Idle timeout detection with save job scheduling
- Local snapshot creation as zip archives by the node agent
- Plot plugin mode enforcement and activity reporting
- Hub GUI and create/start flow
- Velocity join routing based on orchestrator state

Partially validated in this environment:

- Go services compile successfully
- Maven plugin modules build successfully
- The local dev launcher script is implemented and syntax-checked
- Full runtime startup still depends on your actual PostgreSQL database plus valid Paper and Velocity jars

## First run

1. Copy `config/orchestrator.env.example` to `config/orchestrator.env`
2. Copy `config/node-agent.env.example` to `config/node-agent.env`
3. Copy the plugin config examples from `config/` into the actual plugin data folders for your Hub, Plot template, and Velocity proxy
4. Install Java 21+, Go 1.22+, Maven 3.9+, and PostgreSQL 16+
5. Run `./scripts/check-prereqs.ps1`
6. Run `./scripts/build-all.ps1`

### Backend services only

Run `./scripts/start-local.ps1` if you only want the orchestrator and node agent.

### Bare-bones local playable dev stack

Run `./scripts/start-dev.ps1` if you want the script to:

- prompt for missing required config values
- create `config/orchestrator.env`, `config/node-agent.env`, and `config/dev-launch.env`
- start the orchestrator and node agent
- create a local Hub server runtime directory
- create a local Velocity runtime directory
- start Hub and Velocity for a simple local test path
- print the proxy port to join from Minecraft

See `docs/runbooks/local-dev.md` for the detailed startup path.
