$ErrorActionPreference = 'Stop'

function Import-EnvFile {
    param([string]$Path)

    if (!(Test-Path $Path)) {
        return
    }

    Get-Content $Path | ForEach-Object {
        if ($_ -match '^\s*#' -or $_ -match '^\s*$') { return }
        $pair = $_ -split '=', 2
        if ($pair.Length -eq 2) {
            [System.Environment]::SetEnvironmentVariable($pair[0], $pair[1])
        }
    }
}

$root = Split-Path -Parent $PSScriptRoot
Import-EnvFile (Join-Path $root 'config\orchestrator.env')
Import-EnvFile (Join-Path $root 'config\node-agent.env')

$legacyEnvFile = Join-Path $root '.env'
if (Test-Path $legacyEnvFile) {
    Write-Warning 'Loading legacy .env file. Prefer config\orchestrator.env and config\node-agent.env.'
    Import-EnvFile $legacyEnvFile
}

$orchestratorExe = Join-Path $root 'services\orchestrator\orchestrator.exe'
$nodeAgentExe = Join-Path $root 'services\node-agent\node-agent.exe'

if (!(Test-Path $orchestratorExe) -or !(Test-Path $nodeAgentExe)) {
    throw 'Build outputs missing. Run scripts\build-all.ps1 first.'
}

Start-Process -FilePath $orchestratorExe -WorkingDirectory (Join-Path $root 'services\orchestrator')
Start-Sleep -Seconds 2
Start-Process -FilePath $nodeAgentExe -WorkingDirectory (Join-Path $root 'services\node-agent')
Write-Host 'Orchestrator and node agent started using config\orchestrator.env and config\node-agent.env.'
