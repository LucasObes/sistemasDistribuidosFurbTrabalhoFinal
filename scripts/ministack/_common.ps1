# Funções compartilhadas pelos roteiros de falha do modo MiniStack (PowerShell 7).
# Uso: . "$PSScriptRoot/_common.ps1" no início de cada roteiro.
$ErrorActionPreference = 'Stop'
$Root = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$ComposeFile = Join-Path $Root 'docker-compose.ministack.yml'
$VideoUrl = 'http://localhost:18081'
$QuotaUrl = 'http://localhost:18082'
$NotificationUrl = 'http://localhost:18083'
# Nenhuma chamada HTTP do roteiro espera para sempre (ex.: durante a F6).
$PSDefaultParameterValues['Invoke-RestMethod:TimeoutSec'] = 60
$PSDefaultParameterValues['Invoke-WebRequest:TimeoutSec'] = 60

function Write-Step([string]$Text) {
    Write-Host "`n==> $Text" -ForegroundColor Cyan
}

function Write-Result([string]$Text) {
    Write-Host $Text -ForegroundColor Green
}

# Executa provision.py ou tools.py no contêiner de infraestrutura (boto3), na rede do MiniStack.
function Invoke-Infra {
    param([Parameter(Mandatory)][string]$Script, [Parameter(ValueFromRemainingArguments)][string[]]$Arguments)

    $output = docker compose -f $ComposeFile run --rm --no-deps -T provision python $Script @Arguments

    if ($LASTEXITCODE -ne 0) { throw "Falha ao executar $Script $Arguments" }

    $output
}

function ConvertTo-Base64([string]$Text) {
    [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Text))
}

# Troca variáveis de ambiente de um service ECS (nova revisão da task definition).
function Set-ServiceEnv([string]$Service, [string[]]$Assignments) {
    Write-Host "Configurando ${Service}: $($Assignments -join ' ')"
    Invoke-Infra provision.py set $Service @Assignments | Write-Host
}

function Get-QueueCounts {
    Invoke-Infra tools.py queues | ConvertFrom-Json -AsHashtable
}

function Test-StagedObject([string]$Key) {
    (Invoke-Infra tools.py exists staging $Key | ConvertFrom-Json) -eq $true
}

# Publica um envelope no tópico SNS do tipo informado (chega a todas as filas assinantes).
function Publish-Event([string]$Type, [string]$Body) {
    Invoke-Infra tools.py publish $Type (ConvertTo-Base64 $Body) | Out-Null
}

function New-Envelope([string]$Type, [string]$CorrelationId, [hashtable]$Payload) {
    @{
        messageId     = [guid]::NewGuid().ToString()
        correlationId = $CorrelationId
        type          = $Type
        version       = 1
        occurredAt    = (Get-Date).ToUniversalTime().ToString('o')
        payload       = $Payload
    } | ConvertTo-Json -Compress -Depth 5
}

function Wait-For([scriptblock]$Condition, [string]$Description, [int]$Seconds = 120) {
    $deadline = (Get-Date).AddSeconds($Seconds)

    do {
        if (& $Condition) { return }

        Start-Sleep -Milliseconds 500
    } while ((Get-Date) -lt $deadline)

    throw "Tempo esgotado aguardando: $Description"
}

function New-TestUserId {
    [long](Get-Random -Minimum 100000000 -Maximum 999999999)
}

# Envia um arquivo pequeno como vídeo (202 + id). Conteúdo EICAR simula um arquivo infectado.
function Send-TestVideo([long]$UserId, [string]$Title, [string]$Content = 'streamhub teste') {
    $file = Join-Path ([IO.Path]::GetTempPath()) ("streamhub-" + [guid]::NewGuid() + '.mp4')
    [IO.File]::WriteAllText($file, $Content)

    try {
        $headers = @{ 'X-User-Id' = "$UserId"; 'X-User-Name' = "teste-$UserId" }

        $response = Invoke-WebRequest -Method Post "$VideoUrl/videos" -Headers $headers -Form @{
            title = $Title; file = Get-Item -LiteralPath $file
        }

        if ($response.StatusCode -ne 202) { throw "Upload respondeu $($response.StatusCode), esperado 202" }

        ($response.Content | ConvertFrom-Json).id
    }
    finally {
        Remove-Item -LiteralPath $file -ErrorAction SilentlyContinue
    }
}

function Get-Video([string]$Id) {
    (Invoke-RestMethod "$VideoUrl/videos/$Id").video
}

function Get-Videos([long]$UserId) {
    @((Invoke-RestMethod "$VideoUrl/videos?ownerId=$UserId"))
}

function Get-Quota([long]$UserId) {
    Invoke-RestMethod "$QuotaUrl/quotas/$UserId"
}

function Get-Notifications([long]$UserId) {
    @((Invoke-RestMethod "$NotificationUrl/notifications?userId=$UserId"))
}

# Reprova vídeos de teste que ficaram em revisão: a compensação apaga o staging e devolve a cota.
function Reset-TestVideos([long]$UserId) {
    $body = @{ approved = $false; reason = 'vídeo de teste'; reviewer = 'roteiro' } | ConvertTo-Json

    foreach ($video in (Get-Videos $UserId | Where-Object status -eq 'IN_REVIEW')) {
        Invoke-RestMethod -Method Post -ContentType 'application/json; charset=utf-8' -Body $body "$VideoUrl/videos/$($video.id)/review" | Out-Null
    }
}

# Contêineres das tarefas ECS de um serviço (criados pelo MiniStack a partir da imagem local).
function Get-TaskContainers([string]$Service) {
    @(docker ps -q --filter "ancestor=streamhub-ministack/${Service}:dev")
}

function Get-TaskLogs([string]$Service, [string]$Pattern, [string]$Since = '10m') {
    foreach ($container in Get-TaskContainers $Service) {
        docker logs --since $Since $container 2>&1 | Select-String -SimpleMatch $Pattern |
            ForEach-Object { "[$($container.Substring(0, 12))] $_" }
    }
}

# Consulta SQL no PostgreSQL criado pelo RDS do MiniStack (banco de um serviço).
function Invoke-Sql([string]$Database, [string]$Query) {
    $rds = docker ps -q --filter 'label=ministack=rds' --filter 'label=db_id=streamhub' | Select-Object -First 1

    if (-not $rds) { throw 'Contêiner PostgreSQL do RDS não encontrado' }

    docker exec $rds psql -U postgres -d $Database -c $Query
}
