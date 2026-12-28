# Send a SyncTeX forward-search request to the running bookokrat instance over
# its Windows named pipe (\\.\pipe\bookokrat-stx-<stem>-<hash>), like an editor
# would. Used by the `@win shell` lines in vhs_tests/tapes/pdf_synctex.tape.
#
# Usage: powershell -NoProfile -ExecutionPolicy Bypass -File synctex_forward.ps1 <line> <col> <file>
param(
    [Parameter(Mandatory = $true, Position = 0)][int]$Line,
    [Parameter(Mandatory = $true, Position = 1)][int]$Column,
    [Parameter(Mandatory = $true, Position = 2)][string]$File
)
$ErrorActionPreference = 'Stop'
try {
    $pipe = [System.IO.Directory]::GetFiles('\\.\pipe\') |
        Where-Object { $_ -like '*bookokrat-stx-*' } |
        Select-Object -First 1
    if (-not $pipe) {
        Write-Error 'bookokrat SyncTeX pipe not found'
        exit 1
    }
    $name = $pipe -replace '^\\\\\.\\pipe\\', ''
    $client = New-Object System.IO.Pipes.NamedPipeClientStream('.', $name, [System.IO.Pipes.PipeDirection]::InOut)
    $client.Connect(3000)
    try {
        $msg = "forward $Line $Column $File`n"
        $bytes = [System.Text.Encoding]::UTF8.GetBytes($msg)
        $client.Write($bytes, 0, $bytes.Length)
        $client.Flush()
        Start-Sleep -Milliseconds 50
    } finally {
        $client.Dispose()
    }
} catch {
    Write-Output ("synctex_forward: " + $_.Exception.Message)
    exit 1
}
