# API Surface

## Plot endpoints

- `POST /api/v1/plots`
  - body: `{ "ownerId": "uuid", "name": "My Plot", "templateName": "default" }`
- `GET /api/v1/plots?ownerId=<uuid>`
- `GET /api/v1/plots/<plotId>`
- `POST /api/v1/plots/<plotId>/start`
- `POST /api/v1/plots/<plotId>/stop`
- `POST /api/v1/plots/<plotId>/mode`
  - body: `{ "mode": "play|dev|build" }`
- `POST /api/v1/plots/<plotId>/whitelist`
  - body: `{ "enabled": true }`
- `GET /api/v1/plots/<plotId>/members`
- `POST /api/v1/plots/<plotId>/members`
  - body: `{ "playerId": "uuid", "role": "visitor|build|dev|owner" }`
- `GET /api/v1/plots/<plotId>/addons`
- `POST /api/v1/plots/<plotId>/addons`
  - body: `{ "playerId": "uuid", "addonId": "extra-dimension", "quantity": 1 }`
- `POST /api/v1/plots/<plotId>/activity`
  - body: `{ "playerCount": 0 }`
- `GET /api/v1/plots/<plotId>/access?playerId=<uuid>`

## Node agent endpoints into orchestrator

All of these require `X-DCS-Shared-Secret`.

- `POST /api/v1/nodes/register`
- `POST /api/v1/nodes/heartbeat`
- `POST /api/v1/jobs/claim`
- `POST /api/v1/jobs/<jobId>`
- `POST /api/v1/plots/<plotId>/instance/ready`
- `POST /api/v1/plots/<plotId>/instance/saved`
- `POST /api/v1/plots/<plotId>/instance/stopped`

## Player entitlement endpoints

- `GET /api/v1/players/<playerId>`
- `POST /api/v1/players/<playerId>/rank`
- `POST /api/v1/players/<playerId>/addons/grant`

## Notes

- Plot starts are blocked while a plot is already starting or saving.
- Concurrent active plot count is enforced against the player rank at start time.
- Idle save scheduling is done by the orchestrator background loop.
- Snapshot storage is currently local filesystem zip output created by the node agent.
