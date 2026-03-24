# Default Plot Template

Place any base Paper server files or immutable plot template data here.

Current node-agent behavior:
- Copies this directory into the plot working directory if present
- Writes base server.properties and eula.txt
- Injects DynamicCodingPlot plugin config with the plot id and backend URL
- Restores from snapshot instead when a snapshot exists

Recommended contents for a real deployment:
- world template files for the play world
- any required datapacks or vanilla configuration
- plugin configuration defaults that are safe to clone
