# F1: compensação. O antivírus falha em 100% dos casos (SCANNER_FAIL_RATE=1).
# Esperado: vídeo REJECTED/SCAN_ERROR, arquivo apagado do staging (S3), cota devolvida e dono notificado.
#   pwsh scripts/ministack/f1-compensation.ps1
. "$PSScriptRoot/_common.ps1"

Write-Step 'Scanner com taxa de falha de 100% (troca só o service ECS do scanner)'
Set-ServiceEnv scanner 'SCANNER_FAIL_RATE=1'

try {
    $user = New-TestUserId

    Write-Step "Upload do usuário $user"
    $id = Send-TestVideo $user 'F1 compensação'
    Write-Host "videoId=$id (status inicial PENDING_QUOTA, resposta 202)"

    Wait-For { (Get-Quota $user).used -eq 1 -or (Get-Video $id).status -ne 'PENDING_QUOTA' } 'reserva de cota'

    Wait-For { (Get-Video $id).status -eq 'REJECTED' } 'rejeição pela falha do antivírus'

    $video = Get-Video $id
    Write-Result "Vídeo: status=$($video.status) reason=$($video.reason) detail=$($video.detail)"

    Wait-For { (Get-Quota $user).used -eq 0 } 'devolução da cota'

    Write-Result "Cota do usuário: used=$((Get-Quota $user).used) (reservada e depois devolvida)"

    Wait-For { (Get-Notifications $user).Count -ge 1 } 'notificação do dono'

    Write-Result "Notificação: $((Get-Notifications $user)[0].message)"

    Write-Result "Arquivo ainda no staging (S3)? $(Test-StagedObject "$id.mp4") (esperado: False)"

    Write-Step 'Linha do tempo da saga (banco video, RDS)'
    Invoke-Sql video "SELECT status, note, created_at FROM video_history WHERE video_id = '$id' ORDER BY id"
}
finally {
    Write-Step 'Restaurando o scanner (SCANNER_FAIL_RATE=0)'
    Set-ServiceEnv scanner 'SCANNER_FAIL_RATE=0'
}
