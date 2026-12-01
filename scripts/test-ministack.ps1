# Executa escritas de teste somente na stack MiniStack local.
$ErrorActionPreference = 'Stop'
$taskUserId = [long](Get-Random -Minimum 100000000 -Maximum 999999998)
$taskFollowerId = $taskUserId + 1
$taskFile = Join-Path ([IO.Path]::GetTempPath()) ('streamhub-' + [guid]::NewGuid() + '.mp4')
[IO.File]::WriteAllBytes($taskFile, [byte[]]::new(1024))
$videoUrl = 'http://localhost:18081'
$quotaUrl = 'http://localhost:18082'
$notificationUrl = 'http://localhost:18083'

function Wait-For([scriptblock]$Condition, [string]$Description) {
    $deadline = (Get-Date).AddSeconds(90)

    do {
        if (& $Condition) { return }

        Start-Sleep -Milliseconds 300
    } while ((Get-Date) -lt $deadline)

    throw "Tempo esgotado: $Description"
}

try {
    $follow = @{ followerId = $taskFollowerId; followeeId = $taskUserId } | ConvertTo-Json
    Invoke-RestMethod -Method Post "$notificationUrl/follows" -ContentType 'application/json' -Body $follow | Out-Null
    $headers = @{ 'X-User-Id' = "$taskUserId"; 'X-User-Name' = 'ministack-test'; 'Idempotency-Key' = [guid]::NewGuid().ToString() }

    $upload = Invoke-WebRequest -Method Post "$videoUrl/videos" -Headers $headers -Form @{
        title = 'MiniStack integration'; file = Get-Item -LiteralPath $taskFile
    }

    if ($upload.StatusCode -ne 202) { throw 'Upload deve retornar 202' }

    $videoId = ($upload.Content | ConvertFrom-Json).id
    $duplicate = Invoke-RestMethod -Method Post "$videoUrl/videos" -Headers $headers -Form @{
        title = 'Duplicate'; file = Get-Item -LiteralPath $taskFile
    }

    if ($duplicate.id -ne $videoId) { throw 'Upload duplicado criou outro vídeo' }

    Wait-For { (Invoke-RestMethod "$videoUrl/videos/$videoId").video.status -eq 'IN_REVIEW' } 'reserva e scan via SNS/SQS'

    $review = @{ approved = $true; reviewer = 'ministack-test'; reason = '' } | ConvertTo-Json
    Invoke-RestMethod -Method Post "$videoUrl/videos/$videoId/review" -ContentType 'application/json' -Body $review | Out-Null
    $published = Invoke-RestMethod "$videoUrl/videos/$videoId"

    if ($published.video.status -ne 'PUBLISHED') { throw 'Publicação não concluída' }

    $media = Invoke-WebRequest $published.playbackUrl

    if ($media.RawContentLength -ne 1024) { throw 'Objeto S3 diverge do upload' }

    Wait-For { @((Invoke-RestMethod "$notificationUrl/notifications?userId=$taskFollowerId")).Count -eq 1 } 'fanout para notificação'

    Wait-For { (Invoke-RestMethod "$quotaUrl/quotas/$taskUserId").used -eq 1 } 'fanout para cota'

    Write-Host 'PASS: RDS, upload 202, idempotência HTTP, S3, scanner ECS e eventos Go/C# via SNS/SQS.'
}
finally {
    Remove-Item -LiteralPath $taskFile -ErrorAction SilentlyContinue
}
