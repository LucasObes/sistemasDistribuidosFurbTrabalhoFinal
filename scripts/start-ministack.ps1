# Sobe o modo MiniStack. Equivale a: docker compose -f docker-compose.ministack.yml up -d --build
# Com -LoadTest, inclui o painel de carga (http://localhost:18085) e o perfil de escala rápida.
#   pwsh scripts/start-ministack.ps1 [-LoadTest]
param([switch]$LoadTest)

$ErrorActionPreference = 'Stop'
$composeFiles = @('-f', 'docker-compose.ministack.yml')

if ($LoadTest) {
    $composeFiles += @('-f', 'docker-compose.loadtest.yml')
}

Push-Location (Split-Path $PSScriptRoot -Parent)

try {
    # Constrói as imagens, inicia o MiniStack, provisiona S3/SNS/SQS/RDS/ECS e o controlador de escala.
    docker compose @composeFiles up -d --build

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar o ambiente MiniStack' }

    Write-Host 'Aplicação: http://localhost:18080 (admin/admin)'

    if ($LoadTest) {
        Write-Host 'Painel de carga: http://localhost:18085'
    }
}
finally {
    Pop-Location
}
