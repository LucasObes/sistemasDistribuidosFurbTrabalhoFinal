# F3: mensagem duplicada. Publica o MESMO VideoPublished (mesmo messageId) 5 vezes no tópico SNS.
# Esperado: o dono recebe 1 notificação; o inbox registra o messageId e ignora as repetições.
#   pwsh scripts/ministack/f3-duplicates.ps1
. "$PSScriptRoot/_common.ps1"

$owner = New-TestUserId
$videoId = [guid]::NewGuid().ToString()
$envelope = New-Envelope 'VideoPublished' $videoId @{
    videoId = $videoId; ownerId = $owner; ownerName = 'f3-test'; title = "Teste de duplicata $($videoId.Substring(0, 8))"
}

$messageId = ($envelope | ConvertFrom-Json).messageId

Write-Step "Publicando 5x o messageId $messageId (VideoPublished → notification e quota)"

1..5 | ForEach-Object {
    Publish-Event 'VideoPublished' $envelope
    Write-Host "envio $_ ok"
}

Wait-For { (Get-Notifications $owner).Count -ge 1 } 'notificação do dono'

Start-Sleep -Seconds 5
Write-Result "Notificações geradas para o usuário ${owner}: $((Get-Notifications $owner).Count) (esperado: 1)"

Write-Step 'Inbox do notification (processed_messages)'
Invoke-Sql notification "SELECT message_id, processed_at FROM processed_messages WHERE message_id = '$messageId'"

Write-Step 'Logs de duplicata ignorada'
Get-TaskLogs notification $messageId
