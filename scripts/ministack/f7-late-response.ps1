# F7: resposta tardia. O scan demora 15 s, mas a saga só espera 6 s.
# Esperado: o vídeo vai para REJECTED/SCAN_TIMEOUT com compensação; quando o resultado do scan
# chega atrasado, ele é descartado pela guarda de estado e não "ressuscita" o vídeo.
#   pwsh scripts/ministack/f7-late-response.ps1
. "$PSScriptRoot/_common.ps1"

Write-Step 'Timeout da saga em 6 s (video) e antivírus com 15 s de latência (scanner)'
Set-ServiceEnv video 'SCAN_TIMEOUT_SECONDS=6'
Set-ServiceEnv scanner 'SCANNER_LATENCY_MS=15000'

try {
    $user = New-TestUserId
    $id = Send-TestVideo $user 'F7 resposta tardia'
    Write-Host "videoId=$id"

    Wait-For { (Get-Video $id).status -eq 'REJECTED' } 'expiração do scan' 60
    $video = Get-Video $id
    Write-Result "Vídeo: status=$($video.status) reason=$($video.reason)"

    Wait-For { (Get-Quota $user).used -eq 0 } 'devolução da cota'

    Write-Result 'Cota devolvida (compensação)'

    Write-Host 'Aguardando o resultado atrasado do scanner...'
    Wait-For { Get-TaskLogs video "late or duplicate scan result discarded" '2m' | Select-String $id } 'descarte do resultado tardio' 60
    Get-TaskLogs video $id '2m' | Select-Object -Last 4
    Write-Result "Status final: $((Get-Video $id).status) (continua REJECTED)"
}
finally {
    Write-Step 'Restaurando timeout (60 s) e latência (2 s)'
    Set-ServiceEnv video 'SCAN_TIMEOUT_SECONDS=60'
    Set-ServiceEnv scanner 'SCANNER_LATENCY_MS=2000'
}
