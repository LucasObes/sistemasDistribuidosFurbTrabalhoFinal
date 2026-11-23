# F3: entrega duplicada. Publica a MESMA mensagem VideoPublished (mesmo messageId) 5 vezes.
# Esperado: o dono recebe só 1 notificação; nos logs aparece "duplicate ... ignored".
#   pwsh scripts/f3-duplicates.ps1 [-OwnerId 1]
param([long]$OwnerId = 1)

$ErrorActionPreference = 'Stop'
$auth = @{ Authorization = 'Basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes('streamhub:streamhub')) }

$videoId = [guid]::NewGuid().ToString()
$envelope = @{
    messageId     = [guid]::NewGuid().ToString()
    correlationId = $videoId
    type          = 'VideoPublished'
    version       = 1
    occurredAt    = (Get-Date).ToUniversalTime().ToString('o')
    payload       = @{ videoId = $videoId; ownerId = $OwnerId; ownerName = 'f3-test'; title = "Teste de duplicata $($videoId.Substring(0,8))" }
} | ConvertTo-Json -Compress

function Count-Notifications {
    @((Invoke-RestMethod "http://localhost:8083/notifications?userId=$OwnerId") |
        Where-Object { $_.message -like "*$($videoId.Substring(0,8))*" }).Count
}

1..5 | ForEach-Object {
    $body = @{ properties = @{ delivery_mode = 2; content_type = 'application/json' }; routing_key = 'VideoPublished'; payload = $envelope; payload_encoding = 'string' } | ConvertTo-Json
    $r = Invoke-RestMethod -Method Post -Uri 'http://localhost:15672/api/exchanges/%2F/events/publish' -Headers $auth -Body $body -ContentType 'application/json'
    Write-Host "envio $_ -> routed=$($r.routed)"
}

Start-Sleep -Seconds 3
Write-Host "Notificações geradas para o usuário $OwnerId com este vídeo: $(Count-Notifications) (esperado: 1)" -ForegroundColor Green
Write-Host "Veja: docker compose logs notification | Select-String duplicate"
