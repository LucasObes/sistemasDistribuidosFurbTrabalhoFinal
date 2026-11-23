# F5: corrida pelo recurso escasso. 100 uploads simultâneos do MESMO usuário (cota = 10).
# Esperado: exatamente 10 reservas; os outros 90 terminam em REJECTED_QUOTA.
#   pwsh scripts/ministack/f5-concurrency.ps1 [-Count 100]
param([int]$Count = 100)

. "$PSScriptRoot/_common.ps1"

$user = New-TestUserId
$file = Join-Path ([IO.Path]::GetTempPath()) 'streamhub-f5.mp4'
[IO.File]::WriteAllBytes($file, [byte[]]::new(64KB))

Write-Step "Enviando $Count uploads em paralelo para o usuário $user"
$url = "$VideoUrl/videos"
$codes = 1..$Count | ForEach-Object -ThrottleLimit $Count -Parallel {
    curl.exe -s -o NUL -w '%{http_code}' -H "X-User-Id: $using:user" -H 'X-User-Name: f5-test' `
        -F "title=f5 $_" -F "file=@$using:file;type=video/mp4" $using:url
}
Remove-Item $file
$codes | Group-Object | ForEach-Object { Write-Host "HTTP $($_.Name): $($_.Count)" }

Wait-For {
    $videos = Get-Videos $user
    $videos.Count -eq $Count -and -not ($videos | Where-Object status -eq 'PENDING_QUOTA')
} 'decisão de cota para todos os uploads' 180

$videos = Get-Videos $user
$rejected = @($videos | Where-Object status -eq 'REJECTED_QUOTA').Count
$quota = Get-Quota $user

Write-Step 'Status dos vídeos'
$videos | Group-Object status | ForEach-Object { Write-Host "  $($_.Name): $($_.Count)" }
Write-Result "Reservas: $($Count - $rejected) (limite: $($quota.limit))   rejeitados por cota: $rejected (esperado: $($Count - $quota.limit))"

Write-Step 'Banco quota (RDS): reservas do usuário'
Invoke-Sql quota "SELECT used, quota_limit, (SELECT count(*) FROM reservations WHERE user_id = $user) AS reservas FROM quotas WHERE user_id = $user"

# Limpeza: reprova os vídeos de teste que chegaram à revisão (a compensação devolve a cota).
Wait-For { -not (Get-Videos $user | Where-Object status -eq 'SCANNING') } 'fim dos scans' 180
Reset-TestVideos $user
Write-Host 'Limpeza: vídeos de teste reprovados.'
