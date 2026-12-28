# PowerShell helper for add-env.bat: create scripts\.env.<instance> from .env.example.
# - Non-interactive: copy template, auto-assign DB_HTTP_ADDR to a free port (from 18765).
# - Interactive (-Interactive 1): prompt for DB_TYPE/DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_SCHEMA/
#   DB_HTTP_ADDR/DB_HTTP_TOKEN/DB_READ_ONLY; auto-assign port by default.
# NOTE: keep this file ASCII-only (Windows PowerShell 5 reads non-BOM scripts as ANSI).
param(
    [string]$Instance,
    [string]$Interactive = "0",
    [string]$ScriptDir
)

$ErrorActionPreference = "Stop"

if (-not $ScriptDir) { $ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path }
$ScriptDir = $ScriptDir.TrimEnd('\', '/')

$templatePath = [System.IO.Path]::Combine($ScriptDir, ".env.example")
$targetPath = [System.IO.Path]::Combine($ScriptDir, ".env.$Instance")

if (-not [System.IO.File]::Exists($templatePath)) {
    Write-Error "Template not found: $templatePath"
    exit 1
}
if ([System.IO.File]::Exists($targetPath)) {
    Write-Error "$targetPath already exists."
    exit 1
}

# Collect DB_HTTP_ADDR values already used by existing .env / .env.* files (excluding .env.example).
$usedAddrs = @{}
$envFiles = [System.IO.Directory]::GetFiles($ScriptDir, ".env*")
foreach ($f in $envFiles) {
    $name = [System.IO.Path]::GetFileName($f)
    if ($name -eq ".env.example") { continue }
    if (-not [System.IO.File]::Exists($f)) { continue }
    $text = [System.IO.File]::ReadAllText($f, [System.Text.Encoding]::UTF8)
    foreach ($line in ($text -split "`r?`n")) {
        if ($line -match "^\s*DB_HTTP_ADDR\s*=\s*(\S+)") {
            $usedAddrs[$Matches[1].ToLower()] = $true
        }
    }
}

# Also collect ports currently listened on by any process (e.g. other instances outside this dir).
$listeningPorts = @{}
try {
    $props = [System.Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties()
    foreach ($ep in $props.GetActiveTcpListeners()) {
        $listeningPorts[$ep.Port] = $true
    }
} catch { }

# Find the first free port for host 127.0.0.1, starting at 18765.
$freeAddr = $null
for ($p = 18765; $p -lt 18865; $p++) {
    if ($listeningPorts.ContainsKey($p)) { continue }
    $addr = "127.0.0.1:$p"
    if (-not $usedAddrs.ContainsKey($addr)) { $freeAddr = $addr; break }
}
if (-not $freeAddr) {
    Write-Error "Could not find a free HTTP address in 127.0.0.1:18765-18864."
    exit 1
}

function Read-Default([string]$prompt, [string]$default) {
    $answer = Read-Host -Prompt "$prompt [$default]"
    if ([string]::IsNullOrWhiteSpace($answer)) { return $default }
    return $answer.Trim()
}

# Read template with UTF-8 encoding (avoid Windows PowerShell default GBK).
$content = [System.IO.File]::ReadAllText($templatePath, [System.Text.Encoding]::UTF8)

function Set-EnvValue([string]$text, [string]$key, [string]$value) {
    $pattern = "(?m)^[ \t]*" + [regex]::Escape($key) + "[ \t]*=[^\r\n]*"
    $safeValue = $value -replace '\$', '$$$$'
    $replacement = "$key=$safeValue"
    if ([regex]::IsMatch($text, $pattern)) {
        return [regex]::Replace($text, $pattern, $replacement)
    }
    return $text.TrimEnd() + "`r`n" + "$key=$value`r`n"
}

$dbType = "dm"
$dbHost = "127.0.0.1"
$dbPort = ""
$dbUser = "SYSDBA"
$dbPassword = ""
$dbSchema = ""
$httpAddr = $freeAddr
$httpToken = "change_me_token"
$readOnly = "false"

if ($Interactive -eq "1") {
    Write-Host "Configuring new environment: .env.$Instance"
    Write-Host "Press Enter to accept the default value shown in brackets."
    $dbType = Read-Default "DB_TYPE (dm/mysql/postgres/oracle/sqlite)" $dbType
    $dbHost = Read-Default "DB_HOST" $dbHost
    $dbPort = Read-Default "DB_PORT (empty = use default for DB_TYPE)" ""
    $dbUser = Read-Default "DB_USER" $dbUser
    $dbPassword = Read-Default "DB_PASSWORD" $dbPassword
    $dbSchema = Read-Default "DB_SCHEMA (or database name)" $dbSchema
    $httpAddr = Read-Default "DB_HTTP_ADDR" $httpAddr
    $httpToken = Read-Default "DB_HTTP_TOKEN" $httpToken
    $readOnly = Read-Default "DB_READ_ONLY (true/false)" $readOnly
}

$content = Set-EnvValue $content "DB_TYPE" $dbType
$content = Set-EnvValue $content "DB_HOST" $dbHost
if (-not [string]::IsNullOrWhiteSpace($dbPort)) {
    $content = Set-EnvValue $content "DB_PORT" $dbPort
}
$content = Set-EnvValue $content "DB_USER" $dbUser
if (-not [string]::IsNullOrWhiteSpace($dbPassword)) {
    $content = Set-EnvValue $content "DB_PASSWORD" $dbPassword
}
if (-not [string]::IsNullOrWhiteSpace($dbSchema)) {
    $content = Set-EnvValue $content "DB_SCHEMA" $dbSchema
}
$content = Set-EnvValue $content "DB_HTTP_ADDR" $httpAddr
$content = Set-EnvValue $content "DB_HTTP_TOKEN" $httpToken
$content = Set-EnvValue $content "DB_READ_ONLY" $readOnly

$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText($targetPath, $content, $utf8NoBom)

Write-Host "[INFO] Created $targetPath"
Write-Host "[INFO] DB_HTTP_ADDR=$httpAddr"
if ($Interactive -ne "1") {
    Write-Host "[TIP] Edit $targetPath to set DB_TYPE/DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_SCHEMA (or rerun with -i)."
}
Write-Host "[TIP] Start it: scripts\start-http.bat $Instance"
