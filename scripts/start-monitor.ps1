# Inicia o painel passivo; dependências ficam em um ambiente virtual dentro de tmp.
param(
    [switch]$Local,
    [ValidateRange(1, 65535)][int]$Port = 18085
)

$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path $PSScriptRoot -Parent
$monitorPython = Join-Path $projectRoot 'tmp/monitor-venv/Scripts/python.exe'

Push-Location $projectRoot

try {
    if (-not (Test-Path -LiteralPath $monitorPython)) {
        python -m venv tmp/monitor-venv

        if ($LASTEXITCODE -ne 0) {
            throw 'Não foi possível criar o ambiente Python do monitor.'
        }
    }

    if (-not $Local) {
        & $monitorPython -c "import importlib.util, sys; sys.exit(0 if importlib.util.find_spec('boto3') else 1)"

        if ($LASTEXITCODE -ne 0) {
            & $monitorPython -m pip install -r scripts/demo/requirements.txt

            if ($LASTEXITCODE -ne 0) {
                throw 'Não foi possível instalar as dependências do monitor.'
            }
        }
    }

    $monitorArguments = @('scripts/demo/dashboard.py', '--port', $Port)

    if ($Local) {
        $monitorArguments += '--local'
    }

    $env:PYTHONUTF8 = '1'
    & $monitorPython @monitorArguments
}
finally {
    Pop-Location
}
