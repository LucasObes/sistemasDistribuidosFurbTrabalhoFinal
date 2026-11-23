# F4: mensagem venenosa. Publica um VideoPublished com payload inválido e um corpo que nem é JSON.
# Esperado: cada consumidor tenta 4x (logs "attempt=") e a mensagem vai para a DLQ; uma mensagem
# válida publicada logo depois é processada normalmente.
#   pwsh scripts/ministack/f4-poison.ps1
. "$PSScriptRoot/_common.ps1"

$dlqs = 'notification-events-dlq', 'quota-events-dlq'

function Get-DlqCounts {
    $counts = Get-QueueCounts
    $dlqs | ForEach-Object { $counts[$_].visible }
}

$before = Get-DlqCounts
Write-Step "DLQs antes: $($dlqs[0])=$($before[0])  $($dlqs[1])=$($before[1])"

$invalid = New-Envelope 'VideoPublished' 'x' @{ title = 'sem videoId nem ownerId' }

Publish-Event 'VideoPublished' $invalid
Publish-Event 'VideoPublished' 'isto não é json {{{'
Write-Host 'Publicadas 2 mensagens venenosas (cada uma chega a notification e quota)'

$owner = New-TestUserId
$videoId = [guid]::NewGuid().ToString()
Publish-Event 'VideoPublished' (New-Envelope 'VideoPublished' $videoId @{
    videoId = $videoId; ownerId = $owner; ownerName = 'f4-test'; title = 'mensagem válida depois das venenosas'
})

Write-Host 'Publicada 1 mensagem válida logo em seguida'

Wait-For { (Get-Notifications $owner).Count -eq 1 } 'processamento da mensagem válida' 60
Write-Result 'A mensagem válida foi processada: a fila não travou'

Wait-For {
    $now = Get-DlqCounts
    $now[0] -ge $before[0] + 2 -and $now[1] -ge $before[1] + 2
} 'chegada das venenosas às DLQs' 120

$after = Get-DlqCounts
Write-Result "DLQs depois: $($dlqs[0])=$($after[0])  $($dlqs[1])=$($after[1])  (cada uma +2)"

Write-Step 'Tentativas registradas nos logs'
Get-TaskLogs notification 'attempt=' '5m' | Select-Object -Last 8
