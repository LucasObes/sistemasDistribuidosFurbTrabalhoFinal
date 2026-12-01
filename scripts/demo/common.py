"""Funções compartilhadas pelos roteiros de falha (F1–F8) e pelo teste de carga.

Cada roteiro:
  1. provoca a falha de verdade (troca configuração, mata réplica, derruba o broker...);
  2. confere o comportamento esperado, imprimindo [OK] ou [FALHOU] em cada verificação;
  3. desfaz a falha (sempre, mesmo se algo der errado: bloco try/finally);
  4. roda a checagem de sobrevivência: o sistema tem que continuar funcionando depois da falha.

Termina com código 0 se tudo passou e 1 caso contrário.
"""
import json
import os
import random
import sys
import time
import uuid
from datetime import datetime, timezone

# Cores ANSI no terminal do Windows.

if os.name == "nt":
    os.system("")

CYAN, GREEN, RED, YELLOW, RESET = "\033[36m", "\033[32m", "\033[31m", "\033[33m", "\033[0m"
failures = 0


def step(text):
    print(f"\n{CYAN}==> {text}{RESET}", flush=True)


def info(text):
    print(f"    {text}", flush=True)


def check(ok, text):
    """Uma verificação do roteiro. Uma falha não interrompe: o roteiro segue e termina com código 1."""
    global failures

    if ok:
        print(f"  {GREEN}[OK]{RESET}     {text}", flush=True)
    else:
        failures += 1
        print(f"  {RED}[FALHOU]{RESET} {text}", flush=True)

    return ok


def wait_for(condition, description, seconds=120):
    """Repete a condição até ela ser verdadeira ou o tempo acabar. Erro no meio (ex.: serviço caído) conta como 'ainda não'."""
    deadline = time.monotonic() + seconds

    while time.monotonic() < deadline:
        try:
            if condition():
                return True
        except Exception:
            pass

        time.sleep(0.5)

    print(f"    {YELLOW}tempo esgotado ({seconds} s) aguardando: {description}{RESET}", flush=True)

    return False


def new_user_id():
    """Usuário de teste novo a cada execução: cota zerada e nenhuma notificação antiga."""
    return random.randint(100_000_000, 999_999_999)


def envelope(event_type, correlation_id, payload, message_id=None):
    """Envelope comum de toda mensagem (contracts/envelope.schema.json)."""
    return json.dumps({
        "messageId": message_id or str(uuid.uuid4()),
        "correlationId": correlation_id,
        "type": event_type,
        "version": 1,
        "occurredAt": datetime.now(timezone.utc).isoformat(),
        "payload": payload,
    })


def survival_check(env):
    """Depois de cada falha o sistema tem que continuar inteiro: serviços de pé, nada preso e um upload novo completando a saga."""
    step("Checagem de sobrevivência: o sistema continua funcionando?")
    check(wait_for(env.healthy, "serviços saudáveis", 180),
          "todos os serviços respondem /health e o scanner tem as réplicas esperadas")
    check(wait_for(lambda: env.backlog() == 0, "filas principais vazias", 180),
          "nenhuma mensagem presa nas filas principais")
    check(wait_for(lambda: env.pending_outbox() == 0, "outbox drenado", 120),
          "nenhum evento pendente no outbox de video, quota, notification e importer")

    user = new_user_id()
    video_id = env.upload(user, "checagem de sobrevivência")
    wait_for(lambda: env.video(video_id)["status"] not in ("PENDING_QUOTA", "SCANNING"), "fim do scan", 120)
    video = env.video(video_id)
    # No modo local o antivírus sorteia vírus em 10% dos casos: REJECTED por VIRUS_FOUND também é a saga funcionando.
    ok = video["status"] == "IN_REVIEW" or (video["status"] == "REJECTED" and video.get("reason") == "VIRUS_FOUND")
    check(ok, f"upload novo completou a saga ({video['status']})")
    env.reject_test_videos(user)
    check(wait_for(lambda: env.quota(user)["used"] == 0, "cota devolvida", 60), "a compensação devolveu a cota do upload de teste")


def finish(env, name):
    """Roda a checagem de sobrevivência e encerra o processo com o código de saída do roteiro."""

    try:
        survival_check(env)
    except Exception as error:
        check(False, f"checagem de sobrevivência: {error}")

    if failures:
        print(f"\n{RED}{name}: {failures} verificação(ões) falharam{RESET}", flush=True)
        sys.exit(1)

    print(f"\n{GREEN}{name}: comportamento esperado confirmado e sistema saudável{RESET}", flush=True)
