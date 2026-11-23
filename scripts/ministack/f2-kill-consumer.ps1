# F2: serviço morre no meio. O scanner demora 10 s; a réplica que começou o scan é morta com docker kill.
# Esperado: a mensagem sem confirmação reaparece no SQS (visibilidade de 30 s), outra réplica
# analisa e o vídeo avança uma única vez para IN_REVIEW.
#   pwsh scripts/ministack/f2-kill-consumer.ps1
. "$PSScriptRoot/_common.ps1"

Write-Step 'Scanner lento (SCANNER_LATENCY_MS=10000) para dar tempo de matar a réplica'
Set-ServiceEnv scanner 'SCANNER_LATENCY_MS=10000'

try {
    $user = New-TestUserId
    $id = Send-TestVideo $user 'F2 consumidor morto'
    Write-Host "videoId=$id"

    $victim = $null
    Wait-For {
        $script:victim = Get-TaskContainers scanner | Where-Object {
            docker logs --since 2m $_ 2>&1 | Select-String "msg=scanning .*videoId=$id"
        } | Select-Object -First 1
        [bool]$script:victim
    } 'início do scan' 60

    Write-Step "Réplica $($victim.Substring(0, 12)) começou o scan: docker kill"
    docker kill $victim | Out-Null

    Write-Host 'Aguardando a reentrega (a mensagem volta quando a visibilidade de 30 s expira)...'
    Wait-For { (Get-Video $id).status -ne 'SCANNING' } 'scan concluído por outra réplica' 120

    $video = Get-Video $id
    Write-Result "Vídeo: status=$($video.status) (esperado: IN_REVIEW)"

    Write-Step 'Linha do tempo: uma única transição para IN_REVIEW, feita por outra réplica'
    Invoke-Sql video "SELECT status, note, created_at FROM video_history WHERE video_id = '$id' ORDER BY id"
    Reset-TestVideos $user
}
finally {
    Write-Step 'Restaurando o scanner (SCANNER_LATENCY_MS=2000)'
    Set-ServiceEnv scanner 'SCANNER_LATENCY_MS=2000'
}
