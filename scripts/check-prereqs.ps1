$ErrorActionPreference = 'Stop'

function Find-CommandPath {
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

    return $null
}

$checks = @(
    @{
        Name = 'Java'
        Command = 'java'
        Requirement = 'Java 21+ required for modern Paper/Velocity runtime'
        Fallbacks = @(
            'C:\Program Files\Java\jdk-21\bin\java.exe',
            'C:\Program Files\Eclipse Adoptium\jdk-21.0.0.0-hotspot\bin\java.exe'
        )
    },
    @{
        Name = 'Go'
        Command = 'go'
        Requirement = 'Go 1.22+ required to build orchestrator and node agent'
        Fallbacks = @(
            'C:\Program Files\Go\bin\go.exe',
            'C:\Go\bin\go.exe',
            "$env:LOCALAPPDATA\Programs\Go\bin\go.exe"
        )
    },
    @{
        Name = 'Maven'
        Command = 'mvn'
        Requirement = 'Maven 3.9+ required to build plugins'
        Fallbacks = @(
            'C:\Program Files\apache-maven-3.9.14\bin\mvn.cmd',
            'C:\Program Files\Apache Maven\bin\mvn.cmd',
            "$env:ProgramFiles\Apache\maven\bin\mvn.cmd"
        )
    },
    @{
        Name = 'PostgreSQL'
        Command = 'psql'
        Requirement = 'PostgreSQL client optional but useful for inspection'
        Fallbacks = @()
    }
)

foreach ($check in $checks) {
    $commandPath = Find-CommandPath -Command $check.Command -Fallbacks $check.Fallbacks
    if ($null -eq $commandPath) {
        Write-Host "[missing] $($check.Name): $($check.Requirement)"
        continue
    }
    Write-Host "[ok] $($check.Name): $commandPath"
}
