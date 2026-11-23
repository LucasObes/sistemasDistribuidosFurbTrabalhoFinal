# F5: concorrência. 100 uploads simultâneos do MESMO usuário (cota = 10).
# Esperado: exatamente 10 reservas; os outros 90 terminam em REJECTED_QUOTA.
#   pwsh scripts/f5-concurrency.ps1 [-Count 100]
param([int]$Count = 100)

$ErrorActionPreference = 'Stop'
$userId = Get-Random -Minimum 100000 -Maximum 999999   # usuário novo = cota zerada
$file = Join-Path ([IO.Path]::GetTempPath()) 'streamhub-f5.mp4'
[IO.File]::WriteAllBytes($file, [byte[]]::new(64KB))

Write-Host "Enviando $Count uploads em paralelo para o usuário $userId..."
$codes = 1..$Count | ForEach-Object -ThrottleLimit $Count -Parallel {
    curl.exe -s -o NUL -w '%{http_code}' -H "X-User-Id: $using:userId" -H 'X-User-Name: f5-test' `
        -F "title=f5 $_" -F "file=@$using:file;type=video/mp4" http://localhost:8081/videos
}
$codes | Group-Object | ForEach-Object { Write-Host "HTTP $($_.Name): $($_.Count)" }

Start-Sleep -Seconds 5
$videos = Invoke-RestMethod "http://localhost:8081/videos?ownerId=$userId"
Write-Host "`nStatus dos vídeos:"
$videos | Group-Object status | ForEach-Object { Write-Host "  $($_.Name): $($_.Count)" }
$quota = Invoke-RestMethod "http://localhost:8082/quotas/$userId"
$rejected = @($videos | Where-Object status -eq 'REJECTED_QUOTA').Count
# Conta pelas reservas e não por quota.used: vídeos já reprovados (ex.: vírus aleatório) devolvem a cota.
Write-Host "`nReservas: $($Count - $rejected) (limite: $($quota.limit))   rejeitados por cota: $rejected (esperado: $($Count - $quota.limit))" -ForegroundColor Green
Remove-Item $file

# Limpeza: os arquivos de teste não são vídeos de verdade, então reprova os que chegaram à revisão
# (a compensação apaga o staging e devolve a cota), sem poluir a fila de revisão.
$body = @{ approved = $false; reason = 'teste F5 (arquivo inválido)'; reviewer = 'f5-script' } | ConvertTo-Json

for ($i = 0; $i -lt 30; $i++) {
    $mine = @((Invoke-RestMethod "http://localhost:8081/videos?ownerId=$userId"))

    if (-not ($mine | Where-Object status -in 'PENDING_QUOTA', 'SCANNING')) { break }

    Start-Sleep -Seconds 2
}

$pending = @($mine | Where-Object status -eq 'IN_REVIEW')

foreach ($v in $pending) {
    Invoke-RestMethod -Method Post -ContentType 'application/json; charset=utf-8' -Body $body "http://localhost:8081/videos/$($v.id)/review" | Out-Null
}

Write-Host "Limpeza: $($pending.Count) vídeos de teste reprovados."
