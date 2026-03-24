# Local Development

## Prerequisites

- Java 21 or newer for Paper and Velocity
- Go 1.22 or newer
- Maven 3.9 or newer
- PostgreSQL 16 or newer

## Environment

This project no longer uses one shared env file for every app.

### Orchestrator service

1. Copy `config/orchestrator.env.example` to `config/orchestrator.env`
2. Edit the values under `REQUIRED CHANGES`
3. Only change the `OPTIONAL CHANGES` values if you want non-default behavior

### Node agent service

1. Copy `config/node-agent.env.example` to `config/node-agent.env`
2. Edit the values under `REQUIRED CHANGES`
3. Only change the `OPTIONAL CHANGES` values if you want non-default behavior

### Hub plugin

Copy `config/hub-server.config.yml.example` into your Hub server plugin folder as `plugins/DynamicCodingHub/config.yml`

### Plot plugin

Use `config/plot-server.config.yml.example` as the template for the plot server plugin config. In normal operation the node agent writes this file per plot automatically, but this example shows the expected shape.

### Velocity plugin

Copy `config/velocity-proxy.config.properties.example` into the Velocity plugin data folder as `plugins/dynamiccodingvelocity/config.properties`

## Build

Run:

```powershell
./scripts/check-prereqs.ps1
./scripts/build-all.ps1
```

## Start services

Run:

```powershell
./scripts/start-local.ps1
```

This starts:
- orchestrator on `DCS_HTTP_ADDR`
- node agent registered against `DCS_ORCHESTRATOR_URL`

This does not start a Hub server or Velocity proxy.

## Start a bare-bones local dev stack

Run:

```powershell
./scripts/start-dev.ps1
```

This script will:
- prompt for any required values that are still placeholders or missing
- create or update `config/orchestrator.env`
- create or update `config/node-agent.env`
- create or update `config/dev-launch.env`
- start orchestrator
- start node agent
- create and start a minimal local Hub server
- create and start a minimal local Velocity proxy
- print the proxy port you can join from Minecraft

Important notes for this dev mode:
- it is designed for the simplest possible local connection test
- it uses Velocity `player-info-forwarding-mode = "none"` for local development convenience
- it is not the correct production proxy security setup
- you must provide valid paths to a Velocity jar and a Paper jar when prompted

## Minecraft server setup

You have two choices:

- manual mode: run your own Velocity proxy and Hub/Paper server and place the built plugin jars yourself
- dev mode: use `./scripts/start-dev.ps1` to create and run a minimal local Velocity + Hub stack automatically

`start-dev.ps1` is only meant for the simplest local join test. For a more realistic deployment, run your own dedicated proxy and backend server layout.

## Important current limitation

The local dev launcher still depends on a working PostgreSQL database plus valid Paper and Velocity jars on your machine. The script can prepare configs, start the services, and launch the local proxy and hub, but it cannot invent those external dependencies if they are missing or misconfigured.
