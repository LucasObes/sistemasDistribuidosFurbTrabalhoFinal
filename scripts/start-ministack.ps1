# Sobe o modo MiniStack. Equivale a: docker compose up -d --build
#   pwsh scripts/start-ministack.ps1
# Teste de carga e roteiros de falha: python scripts/demo/load_test.py (ver scripts/demo).
$ErrorActionPreference = 'Stop'
$composeFiles = @('-f', 'docker-compose.yml')

Push-Location (Split-Path $PSScriptRoot -Parent)

try {
    # Constrói as imagens, inicia o MiniStack, provisiona S3/SNS/SQS/RDS/ECS e o controlador de escala.
    docker compose @composeFiles up -d --build

    if ($LASTEXITCODE -ne 0) { throw 'Falha ao iniciar o ambiente MiniStack' }

    Write-Host 'Aplicação: http://localhost:18080 (admin/admin)'
}
finally {
    Pop-Location
}
