# F6: broker fora do ar. Corta a rede do MiniStack por 30 s: SNS/SQS (e o S3) ficam inacessíveis
# para os serviços, que continuam rodando no ECS com o banco no RDS.
#
# Por que não "docker compose stop ministack": o MiniStack também emula o ECS e o RDS e, ao parar,
# remove as tarefas e o PostgreSQL que criou. Seria uma queda da "região" inteira, não do broker.
# (Recuperação de uma queda total: docker compose -f docker-compose.ministack.yml up -d.)
#
# Durante a queda, um vídeo em revisão é reprovado: a transação grava VideoRejected no outbox, que
# não consegue publicar. Quando a rede volta, os consumidores reconectam sozinhos, o outbox drena,
# a cota é devolvida e o dono é notificado.
#   pwsh scripts/ministack/f6-broker-down.ps1 [-DownSeconds 30]
param([int]$DownSeconds = 30)

. "$PSScriptRoot/_common.ps1"

$network = 'streamhub-ministack'
$ministack = docker compose -f $ComposeFile ps -q ministack

$user = New-TestUserId
$id = Send-TestVideo $user 'F6 broker fora do ar'

Wait-For { (Get-Video $id).status -eq 'IN_REVIEW' } 'vídeo chegar à revisão'

Write-Host "videoId=$id em IN_REVIEW; cota used=$((Get-Quota $user).used)"

Write-Step "Broker fora do ar: MiniStack desconectado da rede $network"
docker network disconnect $network $ministack

try {
    $body = @{ approved = $false; reason = 'reprovado com o broker fora'; reviewer = 'f6' } | ConvertTo-Json

    Invoke-RestMethod -Method Post -ContentType 'application/json; charset=utf-8' -Body $body "$VideoUrl/videos/$id/review" | Out-Null
    Write-Result "Revisão aceita com o broker fora: status=$((Get-Video $id).status)"

    Write-Step 'Eventos aguardando no outbox do video (não publicados)'
    Invoke-Sql video "SELECT type, created_at, published_at FROM outbox WHERE published_at IS NULL"

    Write-Host "Aguardando $DownSeconds s com o broker fora..."
    Start-Sleep -Seconds $DownSeconds
}
finally {
    Write-Step 'Broker de volta: reconectando o MiniStack à rede'
    docker network connect --alias ministack $network $ministack
}

Wait-For { (Get-Quota $user).used -eq 0 } 'cota devolvida após a volta do broker' 120
Wait-For { (Get-Notifications $user).Count -ge 1 } 'notificação do dono' 120
Write-Result "Cota used=$((Get-Quota $user).used); notificação: $((Get-Notifications $user)[0].message)"

Write-Step 'Outbox drenado'
Invoke-Sql video "SELECT count(*) AS pendentes FROM outbox WHERE published_at IS NULL"

Write-Step 'Falhas de conexão e reconexão nos logs'
'video', 'scanner', 'quota', 'notification' | ForEach-Object {
    Get-TaskLogs $_ 'broker connection lost' '3m' | Select-Object -Last 1
}

Get-TaskLogs video 'outbox relay' '3m' | Select-Object -Last 1
