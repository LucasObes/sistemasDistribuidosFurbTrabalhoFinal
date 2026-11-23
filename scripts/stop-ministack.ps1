$ErrorActionPreference = 'Stop'
Push-Location (Split-Path $PSScriptRoot -Parent)

try {
    docker compose -f docker-compose.ministack.yml -f docker-compose.loadtest.yml stop loadtest

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar painel de carga' }

    docker compose -f docker-compose.ministack.yml stop autoscaler

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar controlador de escala' }

    docker compose -f docker-compose.ministack.yml run --rm --no-deps provision python provision.py stop

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar recursos gerenciados pelo MiniStack' }

    # StopDBInstance altera o estado no emulador; encerra também o PostgreSQL real.
    $instanceId = docker compose -f docker-compose.ministack.yml ps -q ministack
    $instanceHost = docker inspect $instanceId --format '{{.Config.Hostname}}'
    $databases = @(docker ps -q --filter 'label=ministack=rds' --filter 'label=db_id=streamhub' --filter "label=ministack.instance=${instanceHost}:4566")

    foreach ($databaseId in $databases) {
        docker stop $databaseId

        if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar contêiner PostgreSQL do RDS' }
    }

    docker compose -f docker-compose.ministack.yml stop ministack

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar MiniStack' }
}
finally {
    Pop-Location
}
