# Testes de integração contra uma stack de desenvolvimento com scanner determinístico.
# Use SCANNER_DRIVER=eicar e SCANNER_LATENCY_MS=0 para o teste de concorrência.
param(
    [string]$VideoUrl = 'http://localhost:8081',
    [string]$QuotaUrl = 'http://localhost:8082',
    [string]$NotificationUrl = 'http://localhost:8083',
    [string]$BrokerUrl = 'http://localhost:15672'
)

$ErrorActionPreference = 'Stop'
$taskUserId = [long](Get-Random -Minimum 100000000 -Maximum 999999998)
$taskFollowerId = $taskUserId + 1
$taskFile = Join-Path ([IO.Path]::GetTempPath()) ('streamhub-' + [guid]::NewGuid() + '.mp4')
[IO.File]::WriteAllBytes($taskFile, [byte[]]::new(1024))
$taskHeaders = @{ 'X-User-Id' = "$taskUserId"; 'X-User-Name' = 'integration-test' }

function Assert-Equal($Actual, $Expected, [string]$Description) {
    if ($Actual -ne $Expected) {
        throw "${Description}: esperado=$Expected, recebido=$Actual"
    }
}

function Wait-For([scriptblock]$Condition, [string]$Description) {
    $deadline = (Get-Date).AddSeconds(60)

    do {
        if (& $Condition) {
            return
        }

        Start-Sleep -Milliseconds 300
    } while ((Get-Date) -lt $deadline)

    throw "Tempo esgotado: $Description"
}

try {
    foreach ($url in @($VideoUrl, $QuotaUrl, $NotificationUrl)) {
        Assert-Equal (Invoke-RestMethod "$url/health").status 'ok' "Health $url"
    }

    $follow = @{ followerId = $taskFollowerId; followeeId = $taskUserId } | ConvertTo-Json
    Invoke-RestMethod -Method Post "$NotificationUrl/follows" -ContentType 'application/json' -Body $follow | Out-Null

    $taskHeaders['Idempotency-Key'] = [guid]::NewGuid().ToString()
    $upload = Invoke-WebRequest -Method Post "$VideoUrl/videos" -Headers $taskHeaders -Form @{
        title = 'Integration video'; file = Get-Item -LiteralPath $taskFile
    }

    Assert-Equal $upload.StatusCode 202 'Upload assíncrono'
    $videoId = ($upload.Content | ConvertFrom-Json).id
    $duplicate = Invoke-RestMethod -Method Post "$VideoUrl/videos" -Headers $taskHeaders -Form @{
        title = 'Duplicate'; file = Get-Item -LiteralPath $taskFile
    }

    Assert-Equal $duplicate.id $videoId 'Idempotência do upload'

    Wait-For { (Invoke-RestMethod "$VideoUrl/videos/$videoId").video.status -eq 'IN_REVIEW' } 'análise de vírus'

    $review = @{ approved = $true; reviewer = 'integration'; reason = '' } | ConvertTo-Json
    Invoke-RestMethod -Method Post "$VideoUrl/videos/$videoId/review" -ContentType 'application/json' -Body $review | Out-Null
    $published = Invoke-RestMethod "$VideoUrl/videos/$videoId"
    Assert-Equal $published.video.status 'PUBLISHED' 'Publicação'

    if (-not $published.playbackUrl) {
        throw 'URL de reprodução ausente'
    }

    Wait-For { @((Invoke-RestMethod "$NotificationUrl/notifications?userId=$taskFollowerId")).Count -eq 1 } 'notificação do seguidor'

    Wait-For { (Invoke-RestMethod "$QuotaUrl/quotas/$taskUserId").used -eq 1 } 'confirmação de cota'

    Write-Host 'PASS: upload, idempotência, scan, revisão, publicação, cota e seguidor.'

    $raceUserId = $taskUserId + 1000000000
    $codes = 1..100 | ForEach-Object -ThrottleLimit 100 -Parallel {
        # curl abre o arquivo para leitura compartilhada; -Form do PowerShell o bloqueia no Windows.
        curl.exe --silent --show-error --output NUL --write-out '%{http_code}' `
            -H "X-User-Id: $using:raceUserId" -H 'X-User-Name: race-test' `
            -F "title=Race $_" -F "file=@$using:taskFile;type=video/mp4" "$using:VideoUrl/videos"

        if ($LASTEXITCODE -ne 0) {
            throw 'Falha de transporte no upload concorrente'
        }
    }

    Assert-Equal @($codes | Where-Object { $_ -eq 202 }).Count 100 'Entradas assíncronas'
    Wait-For {
        $videos = @((Invoke-RestMethod "$VideoUrl/videos?ownerId=$raceUserId"))
        $videos.Count -eq 100 -and @($videos | Where-Object { $_.status -in 'PENDING_QUOTA', 'SCANNING' }).Count -eq 0
    } 'estabilização das 100 requisições'

    $videos = @((Invoke-RestMethod "$VideoUrl/videos?ownerId=$raceUserId"))
    Assert-Equal @($videos | Where-Object status -eq 'IN_REVIEW').Count 10 'Reservas aceitas'
    Assert-Equal @($videos | Where-Object status -eq 'REJECTED_QUOTA').Count 90 'Reservas recusadas'
    Assert-Equal (Invoke-RestMethod "$QuotaUrl/quotas/$raceUserId").used 10 'Cota sob concorrência'
    $reject = @{ approved = $false; reviewer = 'integration'; reason = 'Limpeza do teste' } | ConvertTo-Json

    foreach ($video in ($videos | Where-Object status -eq 'IN_REVIEW')) {
        Invoke-RestMethod -Method Post "$VideoUrl/videos/$($video.id)/review" -ContentType 'application/json' -Body $reject | Out-Null
    }

    Wait-For { (Invoke-RestMethod "$QuotaUrl/quotas/$raceUserId").used -eq 0 } 'liberação das reservas'

    Write-Host 'PASS: F5 (100 requisições, 10 reservas, 90 rejeições) e compensação.'

    $auth = @{ Authorization = 'Basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes('streamhub:streamhub')) }

    $messageId = [guid]::NewGuid().ToString()
    $duplicateUser = $raceUserId + 1000000000
    $event = @{
        messageId = $messageId; correlationId = [guid]::NewGuid().ToString(); type = 'VideoPublished'; version = 1
        occurredAt = (Get-Date).ToUniversalTime().ToString('o')
        payload = @{ videoId = [guid]::NewGuid().ToString(); ownerId = $duplicateUser; ownerName = 'integration'; title = 'F3' }
    } | ConvertTo-Json -Depth 4 -Compress

    1..5 | ForEach-Object {
        $body = @{ properties = @{ delivery_mode = 2 }; routing_key = 'VideoPublished'; payload = $event; payload_encoding = 'string' } | ConvertTo-Json
        Invoke-RestMethod -Method Post "$BrokerUrl/api/exchanges/%2F/events/publish" -Headers $auth -ContentType 'application/json' -Body $body | Out-Null
    }

    Wait-For { @((Invoke-RestMethod "$NotificationUrl/notifications?userId=$duplicateUser")).Count -eq 1 } 'notificação idempotente'

    Start-Sleep -Seconds 2
    Assert-Equal @((Invoke-RestMethod "$NotificationUrl/notifications?userId=$duplicateUser")).Count 1 'F3'
    Write-Host 'PASS: F3 (cinco entregas, uma notificação).'
} finally {
    Remove-Item -LiteralPath $taskFile -ErrorAction SilentlyContinue
}
