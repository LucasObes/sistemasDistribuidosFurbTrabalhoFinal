# Teste de carga e autoescala

| | |
|---|---|
| **Objetivo** | Mostrar o sistema sob carga contínua: a API segue respondendo 202 rápido, a fila absorve o pico e o scanner escala sozinho pelo tamanho da fila |
| **Requisitos envolvidos** | R3 (API assíncrona), R4 (consumidores concorrentes), bônus de autoescala |
| **Roteiro** | [`scripts/demo/load_test.py`](../../scripts/demo/load_test.py) |
| **Duração** | `--duration` (padrão 60 s) + término das sagas + ~60 s de redução das réplicas no MiniStack (≈ 2,5 a 3 min no total) |

## A ideia

O upload é assíncrono: o `video` grava o arquivo, enfileira o trabalho e responde **202** na hora. O passo lento
(antivírus, 2 s ± 1,5 s por análise) fica atrás da fila `scanner-scan-requested`. Quando a carga passa da capacidade
das réplicas, a fila cresce. Um controlador de escala lê o tamanho da fila e ajusta o número de tarefas ECS do
scanner.

## Como funciona o roteiro

1. **Envio:** um laço envia `--rate` uploads por segundo durante `--duration` segundos. Os arquivos são pequenos e
   cada usuário de teste envia no máximo 10, para a cota nunca barrar.
2. **Acompanhamento:** uma thread segue cada vídeo até o fim da saga e reprova os que chegam à revisão (limpeza, que
   devolve a cota).
3. **Painel a cada 3 s:** envios, respostas 202 e erros, latência HTTP p95, fila do scanner (prontas, em processo e
   DLQ), réplicas e status das sagas concluídas.
4. **Redução (só MiniStack):** depois das sagas, o painel continua até o controlador voltar o scanner a 2 réplicas
   (60 s seguidos de fila vazia). `--skip-scale-in` pula essa espera.
5. **Resumo:** vazão, latência p50/p95, pico da fila e pico de réplicas.

## O controlador de escala (MiniStack)

[`infra/ministack/scaler.py`](../../infra/ministack/scaler.py) roda no contêiner `autoscaler` e, a cada 10 s:

```text
backlog   = mensagens prontas + mensagens em processamento (fila scanner-scan-requested)
desejadas = clamp(ceil(backlog / 5), mínimo 2, máximo 6)
sobe      : imediatamente, se desejadas > desiredCount atual
desce     : volta para 2 só depois de 60 s seguidos com a fila vazia
```

A redução espera a fila ficar vazia por 60 s para evitar oscilação (sobe e desce a cada rajada). O ECS do
MiniStack cria e remove os contêineres das tarefas. Os parâmetros vêm do `docker-compose.yml`
(`SCANNER_MIN_TASKS`, `SCANNER_MAX_TASKS`, `SCANNER_BACKLOG_PER_TASK`, `SCANNER_SCALE_IN_SECONDS`).

É um controlador próprio, simples: no MiniStack, as métricas SQS do CloudWatch e o Application Auto Scaling têm
limitações. Na AWS real, o equivalente seria uma política de *target tracking* sobre a métrica da fila.

No modo `--local` não há autoescala: as 2 réplicas são fixas e, com carga acima da capacidade, a fila cresce e parte
dos vídeos expira (`SCAN_TIMEOUT`).

## Como rodar

```powershell
python scripts/demo/load_test.py                                 # 3 uploads/s por 60 s
python scripts/demo/load_test.py --rate 5 --duration 90          # mais carga
python scripts/demo/load_test.py --skip-scale-in                 # não espera a redução
python scripts/demo/load_test.py --local                         # stack RabbitMQ (sem autoescala)

# Para a fila crescer mais rápido: análise mais lenta
python scripts/demo/set_env.py scanner SCANNER_LATENCY_MS=6000
```

Rodar de novo antes da redução já começa com mais réplicas; espere o painel mostrar 2 réplicas ou use o
`monitor.py` para conferir.

## O que observar

- `http_p95` continua em dezenas de milissegundos, mesmo com a fila crescendo: o cliente não espera o antivírus.
- `fila scanner: prontas` sobe quando a carga passa da capacidade das réplicas.
- `réplicas` sobe de 2 até 6 no pico e volta a 2 depois da redução.
- `dlq` permanece 0: nenhuma mensagem se perde sob carga.
- Os status das sagas mostram `IN_REVIEW` (e eventuais `REJECTED/VIRUS_FOUND` ou `SCAN_TIMEOUT`).

## Como conferir no sistema

```powershell
# Filas, réplicas e CPU ao vivo (segundo terminal)
python scripts/demo/monitor.py --cpu

# Decisões do controlador de escala
docker compose logs -f autoscaler
```

- Local: http://localhost:15672 > Queues > `scanner.scan-requested` (gráfico de taxa).

## Para a apresentação

- **Por que escalar pela fila e não pela CPU?** O scanner passa a maior parte do tempo esperando a análise
  (simulada). A fila mede diretamente o trabalho atrasado, que é o que importa para o usuário.
- **Por que 5 mensagens por tarefa?** Com ~2 s por análise, 5 mensagens são ~10 s de atraso por réplica: um valor
  aceitável para a quarentena.
