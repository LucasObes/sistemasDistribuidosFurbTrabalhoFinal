"""Painel de terminal: filas, DLQs, réplicas do scanner e CPU, atualizado a cada 3 s.

Deixe rodando num segundo terminal enquanto roda um roteiro de falha ou o teste de carga.

Colunas
  prontas      mensagens esperando um consumidor
  em processo  entregues e ainda sem confirmação (ack / delete); vira "prontas" de novo se o consumidor morrer
  dlq          mensagens que esgotaram as tentativas (veneno)

Uso
  python scripts/demo/monitor.py [--local] [--cpu]
"""
import sys
import time

from environments import MAIN_QUEUES, from_args, run

env = from_args()
show_cpu = "--cpu" in sys.argv


def cpu_table():
    containers = env.app_containers()

    if not containers:
        return []

    output = run("docker", "stats", "--no-stream", "--format", "{{.Name}}|{{.CPUPerc}}|{{.MemUsage}}", *containers, check=False).stdout

    return [line.split("|") for line in output.splitlines() if line]


while True:
    lines = [time.strftime("%H:%M:%S") + f"  {env.name}", "",
             f"  {'fila':<28}{'prontas':>9}{'em processo':>13}{'dlq':>6}"]

    try:
        for name in MAIN_QUEUES:
            ready, in_flight = env.queue(name)
            dead = sum(env.queue(name + ".dlq"))
            lines.append(f"  {name:<28}{ready:>9}{in_flight:>13}{dead:>6}")

        lines += ["", f"  réplicas do scanner: {len(env.scanner_containers())}"]

        if show_cpu:
            lines += ["", f"  {'contêiner':<45}{'CPU':>8}  memória"]
            lines += [f"  {name[-44:]:<45}{cpu:>8}  {memory}" for name, cpu, memory in cpu_table()]
    except Exception as error:
        lines.append(f"  (sem leitura agora: {error})")

    print("\033[2J\033[H" + "\n".join(lines) + "\n\n  Ctrl+C para sair", flush=True)
    time.sleep(3)
