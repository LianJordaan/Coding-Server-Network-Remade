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

$root = Split-Path -Parent $PSScriptRoot
$go = Resolve-ToolPath -Command 'go' -Fallbacks @(
    'C:\Program Files\Go\bin\go.exe',
    'C:\Go\bin\go.exe',
    "$env:LOCALAPPDATA\Programs\Go\bin\go.exe"
)
$maven = Resolve-ToolPath -Command 'mvn' -Fallbacks @(
    'C:\Program Files\apache-maven-3.9.14\bin\mvn.cmd',
    'C:\Program Files\Apache Maven\bin\mvn.cmd',
    "$env:ProgramFiles\Apache\maven\bin\mvn.cmd"
)
$javaHomeCandidates = @(
    'C:\Program Files\Java\jdk-21',
    'C:\Program Files\Eclipse Adoptium\jdk-21.0.0.0-hotspot'
)
foreach ($candidate in $javaHomeCandidates) {
    if (Test-Path (Join-Path $candidate 'bin\javac.exe')) {
        $env:JAVA_HOME = $candidate
        break
    }
}
if ([string]::IsNullOrWhiteSpace($env:JAVA_HOME)) {
    throw 'Could not find Java 21 JDK. Set JAVA_HOME or install a Java 21 JDK.'
}
$env:Path = (Join-Path $env:JAVA_HOME 'bin') + ';' + (Split-Path -Parent $go) + ';' + (Split-Path -Parent $maven) + ';' + $env:Path

Push-Location $root
try {
    Write-Host 'Building orchestrator'
    Push-Location "$root\services\orchestrator"
    & $go mod tidy
    & $go build -o orchestrator.exe ./cmd/orchestrator
    Pop-Location

    Write-Host 'Building node agent'
    Push-Location "$root\services\node-agent"
    & $go mod tidy
    & $go build -o node-agent.exe ./cmd/node-agent
    Pop-Location

    Write-Host 'Building plugins'
    Push-Location "$root\plugins"
    & $maven -DskipTests package
    Pop-Location

    Write-Host 'Build complete'
}
finally {
    Pop-Location
}
