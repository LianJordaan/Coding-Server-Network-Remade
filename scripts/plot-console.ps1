$ErrorActionPreference = 'Stop'

param(
    [Parameter(Mandatory = $true)]
    [string]$PlotId,
    [Parameter(Mandatory = $true)]
    [string]$LogPath,
    [Parameter(Mandatory = $true)]
    [string]$CommandFile,
    [Parameter(Mandatory = $true)]
    [string]$ExitFile
)

$Host.UI.RawUI.WindowTitle = "DCS Plot $PlotId"

if (!(Test-Path $CommandFile)) {
    New-Item -Path $CommandFile -ItemType File -Force | Out-Null
}

$logOffset = 0L
$inputBuffer = ''

function Write-LogDelta {
    param(
        [string]$Path,
        [ref]$Offset,
        [string]$PromptBuffer
    )

    if (!(Test-Path $Path)) {
        return
    }

    $fileStream = [System.IO.File]::Open($Path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, [System.IO.FileShare]::ReadWrite)
    try {
        if ($fileStream.Length -lt $Offset.Value) {
            $Offset.Value = 0
        }
        if ($fileStream.Length -eq $Offset.Value) {
            return
        }

        $fileStream.Seek($Offset.Value, [System.IO.SeekOrigin]::Begin) | Out-Null
        $reader = New-Object System.IO.StreamReader($fileStream)
        $newText = $reader.ReadToEnd()
        $Offset.Value = $fileStream.Position

        if (![string]::IsNullOrWhiteSpace($newText)) {
            if ($PromptBuffer.Length -gt 0) {
                [Console]::Write("`r")
                [Console]::Write((' ' * ([Console]::WindowWidth - 1)))
                [Console]::Write("`r")
            }
            [Console]::Write($newText)
            if ($PromptBuffer.Length -gt 0) {
                [Console]::Write("> " + $PromptBuffer)
            }
        }
    }
    finally {
        $fileStream.Close()
    }
}

Write-Host "Attached to plot $PlotId."
Write-Host "Type Minecraft console commands and press Enter."
[Console]::Write('> ')

while ($true) {
    if (Test-Path $ExitFile) {
        break
    }

    Write-LogDelta -Path $LogPath -Offset ([ref]$logOffset) -PromptBuffer $inputBuffer

    while ([Console]::KeyAvailable) {
        $key = [Console]::ReadKey($true)
        switch ($key.Key) {
            'Enter' {
                [Console]::WriteLine('')
                $command = $inputBuffer.Trim()
                if ($command.Length -gt 0) {
                    Add-Content -Path $CommandFile -Value $command
                }
                $inputBuffer = ''
                [Console]::Write('> ')
            }
            'Backspace' {
                if ($inputBuffer.Length -gt 0) {
                    $inputBuffer = $inputBuffer.Substring(0, $inputBuffer.Length - 1)
                    [Console]::Write("`b `b")
                }
            }
            default {
                if (![char]::IsControl($key.KeyChar)) {
                    $inputBuffer += $key.KeyChar
                    [Console]::Write($key.KeyChar)
                }
            }
        }
    }

    Start-Sleep -Milliseconds 150
}

[Console]::WriteLine('')
Write-Host 'Plot console closed.'
Start-Sleep -Seconds 1