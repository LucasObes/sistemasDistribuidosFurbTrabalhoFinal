"""Troca variáveis de ambiente de um serviço para provocar falhas na mão durante a demo.

Uso
  python scripts/demo/set_env.py [--local] <serviço> VAR=valor [VAR=valor ...]

Exemplos
  python scripts/demo/set_env.py scanner SCANNER_FAIL_RATE=1          antivírus sempre com erro
  python scripts/demo/set_env.py scanner SCANNER_LATENCY_MS=8000       análise lenta (fila cresce)
  python scripts/demo/set_env.py video SCAN_TIMEOUT_SECONDS=6

Para voltar ao padrão:
  - MiniStack: rode de novo com os valores padrão (ex.: SCANNER_FAIL_RATE=0); cada troca é uma nova
    revisão da task definition, aplicada pelo ECS sem reiniciar os outros serviços;
  - local (--local): docker compose -f docker-compose.local.yml up -d <serviço> (volta aos valores padrão).
"""
import sys

from environments import from_args

args = [arg for arg in sys.argv[1:] if not arg.startswith("--")]

if len(args) < 2 or not all("=" in arg for arg in args[1:]):
    sys.exit(__doc__)

env = from_args()
service = args[0]
variables = dict(arg.split("=", 1) for arg in args[1:])
env.set_env(service, **variables)
print(f"{service} atualizado: " + " ".join(args[1:]))
