param(
    [string]$SshHost = "root@23.238.22.206",
    [string]$SshKey = "C:\Users\DecisionLinnc\.ssh\create_new_server_ed25519",
    [string]$OutputDir = "dataops\newapi-migration-prod\source"
)

$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force $OutputDir | Out-Null

function Export-Table {
    param([string]$Name, [string]$Query)
    $sql = @"
SET default_transaction_read_only = on;
$Query
"@
    $path = Join-Path $OutputDir "$Name.jsonl"
    $sql | ssh -i $SshKey $SshHost "docker exec -i sub2api-postgres psql -U sub2api -d sub2api -X -q -A -t" |
        Set-Content -LiteralPath $path -Encoding utf8
    if ($LASTEXITCODE -ne 0) { throw "source export failed: $Name" }
    $count = (Get-Content -LiteralPath $path).Count
    Write-Host "$Name rows=$count path=$path"
}

Export-Table "users" "SELECT row_to_json(t)::text FROM users t ORDER BY id;"
Export-Table "groups" "SELECT row_to_json(t)::text FROM groups t ORDER BY id;"
Export-Table "api_keys" "SELECT row_to_json(t)::text FROM api_keys t ORDER BY id;"
Export-Table "user_allowed_groups" "SELECT row_to_json(t)::text FROM user_allowed_groups t ORDER BY user_id, group_id;"
Export-Table "user_group_rate_multipliers" "SELECT row_to_json(t)::text FROM user_group_rate_multipliers t ORDER BY user_id, group_id;"
Export-Table "usage_logs" "SELECT row_to_json(t)::text FROM usage_logs t ORDER BY created_at, id;"
Export-Table "ops_error_logs" "SELECT row_to_json(t)::text FROM ops_error_logs t ORDER BY created_at, id;"

Get-ChildItem -LiteralPath $OutputDir -File |
    Get-FileHash -Algorithm SHA256 |
    Select-Object Path,Hash |
    ConvertTo-Json -Depth 3 |
    Set-Content -LiteralPath (Join-Path $OutputDir "SHA256SUMS.json") -Encoding utf8
