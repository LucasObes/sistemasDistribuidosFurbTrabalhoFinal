# F4: mensagem venenosa. Publica um VideoPublished com payload inválido e um corpo que nem é JSON.
# Esperado: cada consumidor tenta 3x (ver logs "attempt=") e a mensagem vai para a DLQ,
# sem travar a fila.
#   pwsh scripts/f4-poison.ps1
$ErrorActionPreference = 'Stop'
$auth = @{ Authorization = 'Basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes('streamhub:streamhub')) }

$api = 'http://localhost:15672/api'
$dlqs = 'notification.events.dlq', 'quota.events.dlq'

function Dlq-Counts {
    $dlqs | ForEach-Object { "{0}={1}" -f $_, (Invoke-RestMethod "$api/queues/%2F/$_" -Headers $auth).messages } | Join-String -Separator '  '
}

function Publish($payload) {
    $body = @{ properties = @{ delivery_mode = 2 }; routing_key = 'VideoPublished'; payload = $payload; payload_encoding = 'string' } | ConvertTo-Json
    Invoke-RestMethod -Method Post -Uri "$api/exchanges/%2F/events/publish" -Headers $auth -Body $body -ContentType 'application/json' | Out-Null
}

Write-Host "DLQs antes:  $(Dlq-Counts)"
$invalid = @{
    messageId = [guid]::NewGuid().ToString(); correlationId = 'x'; type = 'VideoPublished'; version = 1
    occurredAt = (Get-Date).ToUniversalTime().ToString('o'); payload = @{ title = 'sem videoId nem ownerId' }
} | ConvertTo-Json -Compress
Publish $invalid
Publish 'isto não é json {{{'
Start-Sleep -Seconds 5
Write-Host "DLQs depois: $(Dlq-Counts)  (cada uma deve ter +2)" -ForegroundColor Green
Write-Host "Logs: docker compose logs notification quota | Select-String 'attempt='"
