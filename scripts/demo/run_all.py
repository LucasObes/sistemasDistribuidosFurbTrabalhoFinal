"""Roda os oito roteiros de falha (F1–F8) em sequência e mostra um resumo.

Uso
  python scripts/demo/run_all.py [--local] [f3 f7 ...]

Sem lista, roda todos. Cada roteiro já termina com a checagem de sobrevivência; o resumo mostra quais
passaram. Código de saída 0 só se todos passaram.
"""
import subprocess
import sys
import time
from pathlib import Path

from common import GREEN, RED, RESET, step

HERE = Path(__file__).resolve().parent
SCENARIOS = sorted(HERE.glob("f[1-8]_*.py"))
flags = [arg for arg in sys.argv[1:] if arg.startswith("--")]
chosen = [arg.lower() for arg in sys.argv[1:] if not arg.startswith("--")]
results = []

for script in SCENARIOS:
    if chosen and script.name.split("_")[0] not in chosen:
        continue

    step(f"Rodando {script.name} {' '.join(flags)}")
    started = time.monotonic()
    code = subprocess.run([sys.executable, str(script), *flags]).returncode
    results.append((script.name, code, time.monotonic() - started))

step("Resumo")

for name, code, seconds in results:
    status = f"{GREEN}[OK]{RESET}    " if code == 0 else f"{RED}[FALHOU]{RESET}"
    print(f"  {status} {name:<22} {seconds:5.0f} s")

sys.exit(1 if any(code for _, code, _ in results) else 0)
