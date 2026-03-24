$ErrorActionPreference = 'Stop'

function Resolve-ToolPath {
    param(
        [string]$Command,
        [string[]]$Fallbacks = @()
    )

    $resolved = Get-Command $Command -ErrorAction SilentlyContinue
    if ($null -ne $resolved) {
        return $resolved.Source
    }

    foreach ($candidate in $Fallbacks) {
        if ([string]::IsNullOrWhiteSpace($candidate)) {
            continue
        }
        if (Test-Path $candidate) {
            return $candidate
        }
    }

    throw "Could not find required tool: $Command"
}

function Read-EnvFile {
    param([string]$Path)

    $values = @{}
    if (!(Test-Path $Path)) {
        return $values
    }

    Get-Content $Path | ForEach-Object {
        if ($_ -match '^\s*#' -or $_ -match '^\s*$') { return }
        $pair = $_ -split '=', 2
        if ($pair.Length -eq 2) {
            $values[$pair[0].Trim()] = $pair[1].Trim()
        }
    }

    return $values
}

function Write-EnvFile {
    param(
        [string]$Path,
        [string]$Title,
        [array]$RequiredEntries,
        [array]$OptionalEntries,
        [hashtable]$Values
    )

    $lines = @(
        "# $Title",
        "",
        "# REQUIRED CHANGES"
    )
    foreach ($entry in $RequiredEntries) {
        if ($entry.Comment) {
            $lines += "# $($entry.Comment)"
        }
        $lines += "$($entry.Key)=$($Values[$entry.Key])"
    }

    $lines += ""
    $lines += "# OPTIONAL CHANGES"
    foreach ($entry in $OptionalEntries) {
        if ($entry.Comment) {
            $lines += "# $($entry.Comment)"
        }
        $lines += "$($entry.Key)=$($Values[$entry.Key])"
    }

    Set-Content -Path $Path -Value ($lines -join [Environment]::NewLine)
}

function Needs-Prompt {
    param([string]$Value)

    if ([string]::IsNullOrWhiteSpace($Value)) {
        return $true
    }

    $trimmed = $Value.Trim()
    return $trimmed -like 'change-me*' -or
        $trimmed -like 'replace-me*' -or
        $trimmed -like 'C:/path/to/*' -or
        $trimmed -eq 'unset'
}

function Prompt-Value {
    param(
        [string]$Label,
        [string]$CurrentValue,
        [string]$DefaultValue,
        [scriptblock]$Validator = $null,
        [string]$ValidationMessage = 'Invalid value.'
    )

    $candidate = $CurrentValue
    if (!(Needs-Prompt $candidate)) {
        return $candidate
    }

    while ($true) {
        $displayDefault = $DefaultValue
        if ([string]::IsNullOrWhiteSpace($displayDefault)) {
            $displayDefault = ''
        }

        $inputValue = if ($displayDefault -eq '') {
            Read-Host "$Label"
        } else {
            Read-Host "$Label [$displayDefault]"
        }

        if ([string]::IsNullOrWhiteSpace($inputValue)) {
            $inputValue = $DefaultValue
        }

        if ($null -eq $Validator -or (& $Validator $inputValue)) {
            return $inputValue
        }

        Write-Warning $ValidationMessage
    }
}

function Parse-PortFromAddress {
    param([string]$Address, [int]$Fallback)

    if ([string]::IsNullOrWhiteSpace($Address)) {
        return $Fallback
    }

    if ($Address -match ':(\d+)$') {
        return [int]$Matches[1]
    }

    return $Fallback
}

function Import-EnvMap {
    param([hashtable]$Values)

    foreach ($entry in $Values.GetEnumerator()) {
        [System.Environment]::SetEnvironmentVariable($entry.Key, $entry.Value)
    }
}

function Test-PortAvailable {
    param([int]$Port)

    try {
        $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, $Port)
        $listener.Start()
        $listener.Stop()
        return $true
    }
    catch {
        return $false
    }
}

function Wait-ForPort {
    param(
        [string]$Address,
        [int]$Port,
        [int]$TimeoutSeconds = 90
    )

    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        try {
            $client = [System.Net.Sockets.TcpClient]::new()
            $async = $client.BeginConnect($Address, $Port, $null, $null)
            if ($async.AsyncWaitHandle.WaitOne(1000) -and $client.Connected) {
                $client.EndConnect($async)
                $client.Close()
                return $true
            }
            $client.Close()
        }
        catch {
        }
        Start-Sleep -Seconds 1
    }
    return $false
}

function Get-LogText {
    param([string]$Path)

    if (!(Test-Path $Path)) {
        return ''
    }

    $content = Get-Content $Path -Raw -ErrorAction SilentlyContinue
    if ($null -eq $content) {
        return ''
    }

    return $content.Trim()
}

function Wait-ForServiceReady {
    param(
        [System.Diagnostics.Process]$Process,
        [string]$Name,
        [string]$Address,
        [int]$Port,
        [string]$StdoutLog,
        [string]$StderrLog,
        [int]$TimeoutSeconds = 90
    )

    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        if ($Process.HasExited) {
            $stdout = Get-LogText $StdoutLog
            $stderr = Get-LogText $StderrLog
            $details = @()
            if ($stdout -ne '') {
                $details += "stdout:`n$stdout"
            }
            if ($stderr -ne '') {
                $details += "stderr:`n$stderr"
            }
            $detailText = if ($details.Count -gt 0) { "`n`n" + ($details -join "`n`n") } else { '' }
            throw "$Name exited before it became ready.$detailText"
        }

        if (Wait-ForPort -Address $Address -Port $Port -TimeoutSeconds 1) {
            return
        }
    }

    $stdout = Get-LogText $StdoutLog
    $stderr = Get-LogText $StderrLog
    $details = @()
    if ($stdout -ne '') {
        $details += "stdout:`n$stdout"
    }
    if ($stderr -ne '') {
        $details += "stderr:`n$stderr"
    }
    $detailText = if ($details.Count -gt 0) { "`n`n" + ($details -join "`n`n") } else { '' }
    throw "$Name did not become ready in time.$detailText"
}

function Stop-StartedProcesses {
    param([System.Collections.IEnumerable]$Processes)

    foreach ($process in $Processes) {
        if ($null -eq $process) {
            continue
        }
        try {
            if (!$process.HasExited) {
                Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
            }
        }
        catch {
        }
    }
}

function Ensure-Directory {
    param([string]$Path)

    if (!(Test-Path $Path)) {
        New-Item -ItemType Directory -Path $Path | Out-Null
    }
}

function Write-TextFile {
    param([string]$Path, [string]$Content)

    Ensure-Directory (Split-Path -Parent $Path)
    Set-Content -Path $Path -Value $Content
}

function Start-LogTailWindow {
    param(
        [string]$Title,
        [string[]]$Paths
    )

    $powershellPath = Resolve-ToolPath -Command 'powershell' -Fallbacks @(
        "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
    )

    $escapedTitle = $Title.Replace("'", "''")
    $quotedPaths = ($Paths | ForEach-Object { "'" + $_.Replace("'", "''") + "'" }) -join ', '
    $command = @"

	`$Host.UI.RawUI.WindowTitle = '$escapedTitle'
	`$paths = @($quotedPaths)
	foreach (`$path in `$paths) {
	    if (!(Test-Path `$path)) {
	        New-Item -ItemType File -Path `$path -Force | Out-Null
	    }
	}
	Write-Host 'Tailing logs:'
	`$paths | ForEach-Object { Write-Host (' - ' + `$_) }
	Get-Content -Path `$paths -Tail 40 -Wait
"@

    Start-Process -FilePath $powershellPath -ArgumentList @('-NoExit', '-Command', $command) | Out-Null
}

function New-RandomSecret {
    return ([guid]::NewGuid().ToString('N') + [guid]::NewGuid().ToString('N'))
}

function Ensure-BuiltArtifacts {
    param([string]$Root)

    $required = @(
        (Join-Path $Root 'services\orchestrator\orchestrator.exe'),
        (Join-Path $Root 'services\node-agent\node-agent.exe'),
        (Join-Path $Root 'plugins\hub-server\target\hub-server-0.1.0-SNAPSHOT.jar'),
        (Join-Path $Root 'plugins\plot-server\target\plot-server-0.1.0-SNAPSHOT.jar'),
        (Join-Path $Root 'plugins\velocity-proxy\target\velocity-proxy-0.1.0-SNAPSHOT.jar')
    )

    $missing = $required | Where-Object { !(Test-Path $_) }
    if ($missing.Count -eq 0) {
        return
    }

    Write-Host 'Some build outputs are missing. Running scripts\build-all.ps1 first...'
    & (Join-Path $Root 'scripts\build-all.ps1')
}

$root = Split-Path -Parent $PSScriptRoot
$configDir = Join-Path $root 'config'
Ensure-Directory $configDir

Ensure-BuiltArtifacts -Root $root

$javaPath = Resolve-ToolPath -Command 'java' -Fallbacks @(
    'C:\Program Files\Java\jdk-21\bin\java.exe',
    'C:\Program Files\Eclipse Adoptium\jdk-21.0.0.0-hotspot\bin\java.exe'
)

$orchestratorPath = Join-Path $configDir 'orchestrator.env'
$nodeAgentPath = Join-Path $configDir 'node-agent.env'
$devLaunchPath = Join-Path $configDir 'dev-launch.env'

$orchestratorRequired = @(
    @{ Key = 'DCS_DATABASE_URL'; Default = 'postgres://postgres:postgres@localhost:5432/dcs?sslmode=disable'; Prompt = 'PostgreSQL connection string' },
    @{ Key = 'DCS_PROXY_SHARED_SECRET'; Default = (New-RandomSecret); Prompt = 'Orchestrator proxy shared secret' },
    @{ Key = 'DCS_NODE_SHARED_SECRET'; Default = (New-RandomSecret); Prompt = 'Orchestrator node shared secret' }
)
$orchestratorOptional = @(
    @{ Key = 'DCS_HTTP_ADDR'; Default = ':8080' },
    @{ Key = 'DCS_DATA_DIR'; Default = './storage' },
    @{ Key = 'DCS_DEFAULT_PLOT_TEMPLATE'; Default = 'default' },
    @{ Key = 'DCS_MIN_IDLE_MINUTES'; Default = '5' },
    @{ Key = 'DCS_PUBLIC_BASE_URL'; Default = 'http://localhost:8080' },
    @{ Key = 'DCS_STORAGE_BACKEND'; Default = 'filesystem' }
)

$orchestratorValues = Read-EnvFile $orchestratorPath
foreach ($entry in $orchestratorRequired) {
    $orchestratorValues[$entry.Key] = Prompt-Value -Label $entry.Prompt -CurrentValue $orchestratorValues[$entry.Key] -DefaultValue $entry.Default
}
foreach ($entry in $orchestratorOptional) {
    if ([string]::IsNullOrWhiteSpace($orchestratorValues[$entry.Key])) {
        $orchestratorValues[$entry.Key] = $entry.Default
    }
}
Write-EnvFile -Path $orchestratorPath -Title 'Dynamic Coding Servers - Orchestrator service' -RequiredEntries $orchestratorRequired -OptionalEntries $orchestratorOptional -Values $orchestratorValues

$orchestratorPort = Parse-PortFromAddress -Address $orchestratorValues['DCS_HTTP_ADDR'] -Fallback 8080
$defaultOrchestratorUrl = "http://localhost:$orchestratorPort"

$nodeAgentRequired = @(
    @{ Key = 'DCS_ORCHESTRATOR_URL'; Default = $defaultOrchestratorUrl; Prompt = 'Node agent orchestrator URL' },
    @{ Key = 'DCS_NODE_SHARED_SECRET'; Default = $orchestratorValues['DCS_NODE_SHARED_SECRET']; Prompt = 'Node agent shared secret' },
    @{ Key = 'DCS_NODE_NAME'; Default = 'local-node'; Prompt = 'Node agent name' },
    @{ Key = 'DCS_NODE_ADDR'; Default = 'http://localhost:8090'; Prompt = 'Node agent advertised address' },
    @{ Key = 'DCS_PAPER_JAR_PATH'; Default = 'C:/path/to/paper.jar'; Prompt = 'Paper jar path for plot servers'; Validator = { param($v) Test-Path $v }; ValidationMessage = 'Paper jar path does not exist.' }
)
$nodeAgentOptional = @(
    @{ Key = 'DCS_NODE_CAPACITY_MB'; Default = '8192' },
    @{ Key = 'DCS_NODE_WORK_DIR'; Default = './runtime/node-local' },
    @{ Key = 'DCS_JAVA_PATH'; Default = $javaPath },
    @{ Key = 'DCS_PLOT_SERVER_MEMORY_MB'; Default = '1024' },
    @{ Key = 'DCS_TEMPLATE_ROOT'; Default = './templates/plots' },
    @{ Key = 'DCS_PLOT_PLUGIN_JAR'; Default = './plugins/plot-server/target/plot-server-0.1.0-SNAPSHOT.jar' },
    @{ Key = 'DCS_NODE_HEARTBEAT_SECONDS'; Default = '10' },
    @{ Key = 'DCS_NODE_CLAIM_SECONDS'; Default = '3' },
    @{ Key = 'DCS_NODE_PORT_BASE'; Default = '25580' },
    @{ Key = 'DCS_NODE_PORT_MAX'; Default = '25680' }
)

$nodeAgentValues = Read-EnvFile $nodeAgentPath
foreach ($entry in $nodeAgentRequired) {
    $validator = if ($entry.ContainsKey('Validator')) { $entry.Validator } else { $null }
    $message = if ($entry.ContainsKey('ValidationMessage')) { $entry.ValidationMessage } else { 'Invalid value.' }
    $nodeAgentValues[$entry.Key] = Prompt-Value -Label $entry.Prompt -CurrentValue $nodeAgentValues[$entry.Key] -DefaultValue $entry.Default -Validator $validator -ValidationMessage $message
}
foreach ($entry in $nodeAgentOptional) {
    if ([string]::IsNullOrWhiteSpace($nodeAgentValues[$entry.Key])) {
        $nodeAgentValues[$entry.Key] = $entry.Default
    }
}
Write-EnvFile -Path $nodeAgentPath -Title 'Dynamic Coding Servers - Node agent' -RequiredEntries $nodeAgentRequired -OptionalEntries $nodeAgentOptional -Values $nodeAgentValues

$devLaunchRequired = @(
    @{ Key = 'DCS_DEV_VELOCITY_JAR_PATH'; Default = 'C:/path/to/velocity.jar'; Prompt = 'Velocity jar path'; Validator = { param($v) Test-Path $v }; ValidationMessage = 'Velocity jar path does not exist.' },
    @{ Key = 'DCS_DEV_HUB_PAPER_JAR_PATH'; Default = $nodeAgentValues['DCS_PAPER_JAR_PATH']; Prompt = 'Paper jar path for the Hub server'; Validator = { param($v) Test-Path $v }; ValidationMessage = 'Hub Paper jar path does not exist.' }
)
$devLaunchOptional = @(
    @{ Key = 'DCS_DEV_JAVA_PATH'; Default = $javaPath },
    @{ Key = 'DCS_DEV_PROXY_HOST'; Default = '0.0.0.0' },
    @{ Key = 'DCS_DEV_PROXY_PORT'; Default = '25565' },
    @{ Key = 'DCS_DEV_HUB_HOST'; Default = '127.0.0.1' },
    @{ Key = 'DCS_DEV_HUB_PORT'; Default = '25566' },
    @{ Key = 'DCS_DEV_HUB_SERVER_NAME'; Default = 'hub' },
    @{ Key = 'DCS_DEV_PROXY_MOTD'; Default = 'Dynamic Coding Servers Dev Proxy' },
    @{ Key = 'DCS_DEV_HUB_MOTD'; Default = 'Dynamic Coding Servers Dev Hub' },
    @{ Key = 'DCS_DEV_PROXY_CHANNEL'; Default = 'dynamiccodingservers:main' }
)

$devLaunchValues = Read-EnvFile $devLaunchPath
foreach ($entry in $devLaunchRequired) {
    $devLaunchValues[$entry.Key] = Prompt-Value -Label $entry.Prompt -CurrentValue $devLaunchValues[$entry.Key] -DefaultValue $entry.Default -Validator $entry.Validator -ValidationMessage $entry.ValidationMessage
}
foreach ($entry in $devLaunchOptional) {
    if ([string]::IsNullOrWhiteSpace($devLaunchValues[$entry.Key])) {
        $devLaunchValues[$entry.Key] = $entry.Default
    }
}
Write-EnvFile -Path $devLaunchPath -Title 'Dynamic Coding Servers - Local dev launcher' -RequiredEntries $devLaunchRequired -OptionalEntries $devLaunchOptional -Values $devLaunchValues

$proxyPort = [int]$devLaunchValues['DCS_DEV_PROXY_PORT']
$hubPort = [int]$devLaunchValues['DCS_DEV_HUB_PORT']
if (!(Test-PortAvailable -Port $proxyPort)) {
    throw "Proxy port $proxyPort is already in use."
}
if (!(Test-PortAvailable -Port $hubPort)) {
    throw "Hub port $hubPort is already in use."
}

$runtimeRoot = Join-Path $root 'runtime\dev'
$logsDir = Join-Path $runtimeRoot 'logs'
$hubDir = Join-Path $runtimeRoot 'hub'
$velocityDir = Join-Path $runtimeRoot 'velocity'
Ensure-Directory $logsDir
Ensure-Directory (Join-Path $hubDir 'plugins')
Ensure-Directory (Join-Path $velocityDir 'plugins')
Ensure-Directory (Join-Path $hubDir 'plugins\DynamicCodingHub')
Ensure-Directory (Join-Path $velocityDir 'plugins\dynamiccodingvelocity')

$hubPluginJar = Join-Path $root 'plugins\hub-server\target\hub-server-0.1.0-SNAPSHOT.jar'
$velocityPluginJar = Join-Path $root 'plugins\velocity-proxy\target\velocity-proxy-0.1.0-SNAPSHOT.jar'
Copy-Item $hubPluginJar (Join-Path $hubDir 'plugins\hub-server-0.1.0-SNAPSHOT.jar') -Force
Copy-Item $velocityPluginJar (Join-Path $velocityDir 'plugins\velocity-proxy-0.1.0-SNAPSHOT.jar') -Force

$backendBaseUrl = $orchestratorValues['DCS_PUBLIC_BASE_URL']
if ([string]::IsNullOrWhiteSpace($backendBaseUrl)) {
    $backendBaseUrl = $defaultOrchestratorUrl
}

$hubConfigContent = @"
backendBaseUrl: $backendBaseUrl
proxyChannel: $($devLaunchValues['DCS_DEV_PROXY_CHANNEL'])
plotTemplate: $($orchestratorValues['DCS_DEFAULT_PLOT_TEMPLATE'])
joinPollTicks: 20
joinPollAttempts: 30
"@
Write-TextFile -Path (Join-Path $hubDir 'plugins\DynamicCodingHub\config.yml') -Content $hubConfigContent

$velocityPluginConfig = @"
backendBaseUrl=$backendBaseUrl
hubServerName=$($devLaunchValues['DCS_DEV_HUB_SERVER_NAME'])
proxyChannel=$($devLaunchValues['DCS_DEV_PROXY_CHANNEL'])
"@
Write-TextFile -Path (Join-Path $velocityDir 'plugins\dynamiccodingvelocity\config.properties') -Content $velocityPluginConfig

$hubProperties = @"
server-ip=$($devLaunchValues['DCS_DEV_HUB_HOST'])
server-port=$hubPort
motd=$($devLaunchValues['DCS_DEV_HUB_MOTD'])
online-mode=false
spawn-protection=0
difficulty=peaceful
allow-nether=false
enable-command-block=false
view-distance=6
simulation-distance=4
pvp=false
enforce-secure-profile=false
sync-chunk-writes=false
"@
Write-TextFile -Path (Join-Path $hubDir 'server.properties') -Content $hubProperties
Write-TextFile -Path (Join-Path $hubDir 'eula.txt') -Content "eula=true"

$velocityConfig = @"
config-version = "2.7"
bind = "$($devLaunchValues['DCS_DEV_PROXY_HOST']):$proxyPort"
motd = "$($devLaunchValues['DCS_DEV_PROXY_MOTD'])"
show-max-players = 500
online-mode = false
force-key-authentication = false
player-info-forwarding-mode = "none"
forwarding-secret-file = "forwarding.secret"
announce-forge = false
kick-existing-players = false
ping-passthrough = "DISABLED"
enable-player-address-logging = true

[servers]
$($devLaunchValues['DCS_DEV_HUB_SERVER_NAME']) = "$($devLaunchValues['DCS_DEV_HUB_HOST']):$hubPort"
try = ["$($devLaunchValues['DCS_DEV_HUB_SERVER_NAME'])"]

[forced-hosts]

[advanced]
compression-threshold = 256
compression-level = -1
login-ratelimit = 3000
connection-timeout = 5000
read-timeout = 30000
haproxy-protocol = false
tcp-fast-open = false
bungee-plugin-message-channel = true
show-ping-requests = false
failover-on-unexpected-server-disconnect = true
announce-proxy-commands = true
log-player-connections = true
accepts-transfers = false
"@
Write-TextFile -Path (Join-Path $velocityDir 'velocity.toml') -Content $velocityConfig
Write-TextFile -Path (Join-Path $velocityDir 'forwarding.secret') -Content (New-RandomSecret)

$orchestratorExe = Join-Path $root 'services\orchestrator\orchestrator.exe'
$nodeAgentExe = Join-Path $root 'services\node-agent\node-agent.exe'
$javaRuntime = $devLaunchValues['DCS_DEV_JAVA_PATH']
if (!(Test-Path $javaRuntime) -and !(Get-Command $javaRuntime -ErrorAction SilentlyContinue)) {
    $javaRuntime = $javaPath
}

$startedProcesses = New-Object System.Collections.Generic.List[System.Diagnostics.Process]

$orchestratorStdoutLog = Join-Path $logsDir 'orchestrator.log'
$orchestratorStderrLog = Join-Path $logsDir 'orchestrator.err.log'
$nodeAgentStdoutLog = Join-Path $logsDir 'node-agent.log'
$nodeAgentStderrLog = Join-Path $logsDir 'node-agent.err.log'
$hubStdoutLog = Join-Path $logsDir 'hub.log'
$hubStderrLog = Join-Path $logsDir 'hub.err.log'
$velocityStdoutLog = Join-Path $logsDir 'velocity.log'
$velocityStderrLog = Join-Path $logsDir 'velocity.err.log'

foreach ($logPath in @(
    $orchestratorStdoutLog,
    $orchestratorStderrLog,
    $nodeAgentStdoutLog,
    $nodeAgentStderrLog,
    $hubStdoutLog,
    $hubStderrLog,
    $velocityStdoutLog,
    $velocityStderrLog
)) {
    Write-TextFile -Path $logPath -Content ''
}

Start-LogTailWindow -Title 'DCS Orchestrator Logs' -Paths @($orchestratorStdoutLog, $orchestratorStderrLog)
Start-LogTailWindow -Title 'DCS Node Agent Logs' -Paths @($nodeAgentStdoutLog, $nodeAgentStderrLog)
Start-LogTailWindow -Title 'DCS Hub Logs' -Paths @($hubStdoutLog, $hubStderrLog)
Start-LogTailWindow -Title 'DCS Velocity Logs' -Paths @($velocityStdoutLog, $velocityStderrLog)

try {
    Import-EnvMap $orchestratorValues
    $orchestratorProcess = Start-Process -FilePath $orchestratorExe -WorkingDirectory (Join-Path $root 'services\orchestrator') -RedirectStandardOutput $orchestratorStdoutLog -RedirectStandardError $orchestratorStderrLog -PassThru
    $startedProcesses.Add($orchestratorProcess) | Out-Null
    Wait-ForServiceReady -Process $orchestratorProcess -Name 'Orchestrator' -Address '127.0.0.1' -Port $orchestratorPort -StdoutLog $orchestratorStdoutLog -StderrLog $orchestratorStderrLog -TimeoutSeconds 30

    Import-EnvMap $nodeAgentValues
    $nodeAgentProcess = Start-Process -FilePath $nodeAgentExe -WorkingDirectory (Join-Path $root 'services\node-agent') -RedirectStandardOutput $nodeAgentStdoutLog -RedirectStandardError $nodeAgentStderrLog -PassThru
    $startedProcesses.Add($nodeAgentProcess) | Out-Null
    Start-Sleep -Seconds 2
    if ($nodeAgentProcess.HasExited) {
        $stdout = Get-LogText $nodeAgentStdoutLog
        $stderr = Get-LogText $nodeAgentStderrLog
        throw "Node agent exited immediately.`n`nstdout:`n$stdout`n`nstderr:`n$stderr"
    }

    $hubJarPath = $devLaunchValues['DCS_DEV_HUB_PAPER_JAR_PATH']
    $hubProcess = Start-Process -FilePath $javaRuntime -ArgumentList ('-jar "{0}" nogui' -f $hubJarPath) -WorkingDirectory $hubDir -RedirectStandardOutput $hubStdoutLog -RedirectStandardError $hubStderrLog -PassThru
    $startedProcesses.Add($hubProcess) | Out-Null
    Wait-ForServiceReady -Process $hubProcess -Name 'Hub server' -Address $devLaunchValues['DCS_DEV_HUB_HOST'] -Port $hubPort -StdoutLog $hubStdoutLog -StderrLog $hubStderrLog -TimeoutSeconds 300

    $velocityJarPath = $devLaunchValues['DCS_DEV_VELOCITY_JAR_PATH']
    $velocityProcess = Start-Process -FilePath $javaRuntime -ArgumentList ('-jar "{0}"' -f $velocityJarPath) -WorkingDirectory $velocityDir -RedirectStandardOutput $velocityStdoutLog -RedirectStandardError $velocityStderrLog -PassThru
    $startedProcesses.Add($velocityProcess) | Out-Null
    Wait-ForServiceReady -Process $velocityProcess -Name 'Velocity proxy' -Address '127.0.0.1' -Port $proxyPort -StdoutLog $velocityStdoutLog -StderrLog $velocityStderrLog -TimeoutSeconds 120
}
catch {
    Stop-StartedProcesses -Processes $startedProcesses
    throw
}

$pidFile = Join-Path $runtimeRoot 'pids.txt'
$pidContent = @(
    "orchestrator=$($orchestratorProcess.Id)",
    "node-agent=$($nodeAgentProcess.Id)",
    "hub=$($hubProcess.Id)",
    "velocity=$($velocityProcess.Id)"
)
Set-Content -Path $pidFile -Value ($pidContent -join [Environment]::NewLine)

Write-Host ''
Write-Host 'Bare-bones local dev stack is running.'
Write-Host "Proxy host: localhost"
Write-Host "Proxy port: $proxyPort"
Write-Host "Connect to: localhost:$proxyPort"
Write-Host ''
Write-Host 'Started processes:'
Write-Host "- Orchestrator PID: $($orchestratorProcess.Id)"
Write-Host "- Node agent PID: $($nodeAgentProcess.Id)"
Write-Host "- Hub PID: $($hubProcess.Id)"
Write-Host "- Velocity PID: $($velocityProcess.Id)"
Write-Host ''
Write-Host 'Logs are in runtime/dev/logs/'