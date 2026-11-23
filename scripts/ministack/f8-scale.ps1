# F8: escala horizontal. Sobe 3 tarefas ECS do scanner e envia vários vídeos.
# Esperado: os scans se dividem entre as réplicas e cada vídeo passa uma única vez por IN_REVIEW.
#   pwsh scripts/ministack/f8-scale.ps1 [-Videos 15]
param([int]$Videos = 15)

. "$PSScriptRoot/_common.ps1"

Write-Step 'Escalando o scanner para 3 tarefas ECS'
Invoke-Infra provision.py scale scanner 3 | Write-Host
Write-Host "Contêineres do scanner: $((Get-TaskContainers scanner).Count)"

# Até 10 vídeos por usuário (cota): distribui entre usuários diferentes.
$users = 1..([math]::Ceiling($Videos / 10)) | ForEach-Object { New-TestUserId }

$start = (Get-Date).ToUniversalTime().ToString('o')
$ids = 1..$Videos | ForEach-Object { Send-TestVideo $users[($_ - 1) % $users.Count] "F8 escala $_" }

Write-Host "$Videos vídeos enviados"

Wait-For { -not ($ids | Where-Object { (Get-Video $_).status -in 'PENDING_QUOTA', 'SCANNING' }) } 'fim dos scans' 180

Write-Step 'Scans por réplica (scannerId gravado na linha do tempo)'
$list = ($ids | ForEach-Object { "'$_'" }) -join ','
Invoke-Sql video "SELECT substring(note FROM '\((.*)\)') AS replica, count(*) AS scans FROM video_history WHERE status = 'IN_REVIEW' AND video_id IN ($list) GROUP BY 1 ORDER BY 1"

Write-Step 'Efeito duplicado? (vídeos com mais de uma transição para IN_REVIEW)'
Invoke-Sql video "SELECT count(*) AS duplicados FROM (SELECT video_id FROM video_history WHERE status = 'IN_REVIEW' AND video_id IN ($list) GROUP BY 1 HAVING count(*) > 1) d"

$users | ForEach-Object { Reset-TestVideos $_ }

Write-Host "Limpeza feita. O controlador de escala volta o scanner a 2 tarefas após o período ocioso (desde $start)."
