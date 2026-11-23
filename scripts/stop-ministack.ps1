# Encerra o modo MiniStack: painel de carga, controlador de escala, tarefas ECS, PostgreSQL do RDS
# e o próprio MiniStack. Os volumes (dados) são preservados.
#   pwsh scripts/stop-ministack.ps1
# Para subir de novo: docker compose -f docker-compose.ministack.yml up -d
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path $PSScriptRoot -Parent)

try {
    docker info --format '{{.ServerVersion}}' *> $null

    if ($LASTEXITCODE -ne 0) {
        Write-Host 'O Docker não está rodando: os contêineres do StreamHub já estão parados. Nada a fazer.'

        return
    }

    $compose = @('-f', 'docker-compose.ministack.yml', '-f', 'docker-compose.loadtest.yml')

    docker compose @compose stop loadtest autoscaler

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar o painel de carga e o controlador de escala' }

    $ministack = docker compose @compose ps -q --status running ministack

    if ($ministack) {
        # Zera os services ECS e marca o RDS como parado no emulador.
        docker compose @compose run --rm --no-deps provision python provision.py stop

        if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar os recursos gerenciados pelo MiniStack' }
    }

    # As tarefas ECS e o PostgreSQL do RDS são contêineres criados pelo MiniStack, fora do Compose.
    $leftovers = @(docker ps -q --filter 'name=ministack-ecs-') +
        @(docker ps -q --filter 'label=ministack=rds' --filter 'label=db_id=streamhub')

    foreach ($id in $leftovers) {
        docker stop $id | Out-Null

        if ($LASTEXITCODE -ne 0) { throw "Falha ao parar o contêiner $id" }
    }

    docker compose @compose stop ministack

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao parar o MiniStack' }

    Write-Host 'Ambiente MiniStack parado. Volumes preservados; para subir de novo: docker compose -f docker-compose.ministack.yml up -d'
}
finally {
    Pop-Location
}
