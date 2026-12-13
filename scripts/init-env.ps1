$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
$envPath = Join-Path $projectRoot '.env'
if (Test-Path -LiteralPath $envPath) { throw '.env already exists; refusing to overwrite' }
function New-RandomHex([int]$Length) {
    $buffer = New-Object byte[] $Length
    $generator = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($buffer) } finally { $generator.Dispose() }
    return [BitConverter]::ToString($buffer).Replace('-', '').ToLowerInvariant()
}
$adminPassword = New-RandomHex 24
$appPassword = New-RandomHex 24
$lines = @(
    "POSTGRES_PASSWORD=$adminPassword"
    "APP_DB_PASSWORD=$appPassword"
    "DATABASE_URL=postgres://notes:$appPassword@db:5432/notes?sslmode=disable"
    "JWT_SECRET=$(New-RandomHex 32)"
    'HTTP_PORT=8080'
    'SECURE_COOKIES=false'
    'RATE_LIMIT_PER_MINUTE=120'
    'APP_IMAGE=markdown-notes:local'
    'ADMIN_LOGINS='
    "GRAFANA_ADMIN_PASSWORD=$(New-RandomHex 24)"
    'GRAFANA_PORT=3000'
    'PROMETHEUS_PORT=9090'
)
[IO.File]::WriteAllText($envPath, ($lines -join "`n") + "`n", [Text.UTF8Encoding]::new($false))
Write-Output 'Created .env with unique secrets.'
