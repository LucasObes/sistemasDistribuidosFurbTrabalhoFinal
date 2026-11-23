# Troca variáveis de ambiente de um service ECS em execução (nova revisão da task definition),
# sem reiniciar os demais serviços. Útil para provocar falhas (R5) ao vivo.
#   pwsh scripts/ministack/set-env.ps1 scanner SCANNER_FAIL_RATE=1 SCANNER_LATENCY_MS=5000
#   pwsh scripts/ministack/set-env.ps1 video SCAN_TIMEOUT_SECONDS=6
param(
    [Parameter(Mandatory)][string]$Service,
    [Parameter(Mandatory, ValueFromRemainingArguments)][string[]]$Assignments
)

. "$PSScriptRoot/_common.ps1"

Set-ServiceEnv $Service $Assignments
