param([switch]$LoadTest)

$ErrorActionPreference = 'Stop'
$composeFiles = @('-f', 'docker-compose.ministack.yml')

if ($LoadTest) {
    $composeFiles += @('-f', 'docker-compose.loadtest.yml')
}

Push-Location (Split-Path $PSScriptRoot -Parent)

try {
    foreach ($service in @('web', 'video', 'scanner', 'quota', 'notification', 'importer')) {
        docker build -t "streamhub-ministack/${service}:dev" -f "services/$service/Dockerfile" services

        if ($LASTEXITCODE -ne 0) { throw "Falha ao construir $service" }
    }

    docker compose @composeFiles up -d --build ministack

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar MiniStack' }

    $instanceId = docker compose @composeFiles ps -q ministack
    $instanceHost = docker inspect $instanceId --format '{{.Config.Hostname}}'
    $databases = @(docker ps -aq --filter 'label=ministack=rds' --filter 'label=db_id=streamhub' --filter "label=ministack.instance=${instanceHost}:4566")

    foreach ($databaseId in $databases) {
        docker start $databaseId | Out-Null

        if ($LASTEXITCODE -ne 0) { throw 'Falha ao retomar contêiner PostgreSQL do RDS' }
    }

    docker compose @composeFiles run --rm --build provision

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao provisionar MiniStack' }

    docker compose @composeFiles up -d --no-deps --build autoscaler

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar controlador de escala' }

    if ($LoadTest) {
        docker compose @composeFiles up -d --no-deps --build loadtest

        if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar painel de carga' }

        Write-Host 'Painel de carga: http://localhost:18085'
    }
}
finally {
    Pop-Location
}
