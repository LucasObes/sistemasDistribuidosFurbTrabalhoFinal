# Monitor visual da aplicação

## Iniciar

Com o Docker e a aplicação funcionando, execute na raiz do projeto:

```powershell
pwsh scripts/start-monitor.ps1
```

Abra <http://127.0.0.1:18085>. Mantenha esse terminal aberto; **Ctrl+C** encerra somente o monitor. O script prepara um ambiente Python em `tmp/monitor-venv` e instala `boto3` se necessário, sem alterar o Python global.

Para outra porta:

```powershell
pwsh scripts/start-monitor.ps1 -Port 18086
```

Para o modo alternativo RabbitMQ:

```powershell
pwsh scripts/start-monitor.ps1 -Local
```

O monitor roda na máquina que hospeda o Docker, fora dos serviços ECS, e escuta somente em `127.0.0.1`. Não requer rebuild da aplicação. Não inicia testes, publica mensagens, confirma mensagens, altera configurações ou reconecta redes. Os acessos SQL são executados em modo somente leitura e têm limite de tempo.

## Executar testes enquanto acompanha

Abra outro PowerShell na raiz do projeto. O ambiente virtual do monitor também pode executar os roteiros:

```powershell
tmp/monitor-venv/Scripts/python.exe scripts/demo/f1_compensation.py
```

Troque pelo cenário desejado, um por vez:

| Cenário | Script | Evidência no painel |
|---|---|---|
| F1 | `scripts/demo/f1_compensation.py` | Scanner com taxa de falha 1, vídeo rejeitado por erro, cota devolvida e notificação. |
| F2 | `scripts/demo/f2_kill_consumer.py` | Contêiner parado/substituído, reentrega e histórico do scan concluído por outra réplica. |
| F3 | `scripts/demo/f3_duplicates.py` | Logs de duplicatas ignoradas, inbox e notificação. O evento usa um vídeo sintético que não aparece como upload real. |
| F4 | `scripts/demo/f4_poison.py` | Tentativas, erros de payload e crescimento das DLQs; processamento continua. |
| F5 | `scripts/demo/f5_concurrency.py` | Pico de consumo e filas, vídeos com `REJECTED_QUOTA` e cota no limite durante o teste. |
| F6 | `scripts/demo/f6_broker_down.py` | MiniStack desconectado da rede, falhas de publicação, outbox acumulado e posterior drenagem. |
| F7 | `scripts/demo/f7_late_response.py` | Scanner pausado, timeout, rejeição e log de resultado tardio descartado. |
| F8 | `scripts/demo/f8_scale.py` | Mudança de réplicas desejadas no ECS e scans distribuídos. O roteiro solicita escala manual. |

Exemplo para rodar a suíte completa:

```powershell
tmp/monitor-venv/Scripts/python.exe scripts/demo/run_all.py
```

Para observar o autoscaling pela fila, execute o gerador de carga e acompanhe fila, ECS e CPU:

```powershell
tmp/monitor-venv/Scripts/python.exe scripts/demo/load_test.py --rate 3 --duration 60
```

No modo RabbitMQ, acrescente `--local` aos roteiros. A aprovação de cada teste continua sendo determinada pelas asserções do próprio roteiro, não pela cor de um cartão no monitor.

## O que aparece

- Saúde HTTP de web, video, quota, notification e importer; saúde do scanner pelo Docker.
- Contêineres das aplicações e infraestrutura, pausas, paradas, substituições e redes.
- Configurações relevantes à demonstração: taxa de falha/infecção e prazo de scan, sem exibir todas as variáveis de ambiente.
- ECS: réplicas desejadas, executando e pendentes, consultadas pela API local.
- Filas principais, mensagens em processamento e DLQs.
- Curvas de prontas, processamento e DLQ das últimas 120 coletas.
- Outbox pendente e total de registros inbox por banco, além de cotas dos autores dos últimos 20 vídeos e notificações recentes.
- S3: quantidade de objetos e tamanho em `staging` e `videos`, limitado a 10 mil objetos por bucket. No modo local, indica storage em volume.
- Últimos 30 vídeos atualizados, com ID completo, usuário, estado e motivo.
- CPU, memória, rede e I/O por contêiner via `docker stats`.
- Linha do tempo com mudanças observadas, transições da saga e logs relevantes. Filtre por ID, serviço ou mensagem; marque “Só alertas” para reduzir o ruído.

“Pausar exibição” congela apenas a tela. O processo continua coletando dados e retoma a apresentação das amostras quando solicitado.

## Como interpretar indisponibilidade

Cada fonte é consultada independentemente e tem seu horário. Uma fonte que falha mantém a última amostra, acompanhada do erro e do horário do último sucesso; seus valores antigos não devem ser lidos como atuais. Contagens indisponíveis não devem ser interpretadas como zero.

No F6 do MiniStack, o host ainda pode acessar a porta 4566 enquanto as tarefas ECS perderam a rede. Portanto, filas podem continuar legíveis pelo monitor enquanto os serviços registram falhas e acumulam outbox. O indicador de rede e os logs mostram essa diferença. O S3 também fica inacessível para as tarefas durante esse cenário.

O sistema pode estar saudável com DLQs não vazias após o F4. A DLQ é a evidência da falha isolada; não equivale automaticamente à indisponibilidade de toda a aplicação.

## Limites

É observabilidade amostral para demonstração, não um sistema completo de tracing ou um teste automatizado. A coleta tem alvo de três segundos, mas operações Docker e fontes lentas podem alongar o ciclo; o navegador consulta o estado a cada dois segundos. Estados que duram menos que uma amostra podem não aparecer nos cartões. Transições persistidas são consultadas pelo histórico da saga.

A linha do tempo guarda até 250 eventos em memória e não persiste ao reiniciar. O histórico da saga busca os últimos 60 registros por coleta; um pico maior pode ocultar transições intermediárias. Os logs são filtrados, limitados às últimas 40 linhas por contêiner em uma janela de 20 segundos; logs mais antigos e grandes picos podem ficar de fora. Contêineres encerrados ficam elegíveis por dois minutos; a busca considera até 150 contêineres recentes. O estado inicial não gera retroativamente eventos para todo o histórico antigo.

O painel mostra evidências observadas, sem declarar automaticamente que “F1 passou” ou atribuir causalidade a um cenário. Para comprovar idempotência de um messageId específico ou ausência de duplicação, use também as consultas e as asserções descritas em [VALIDACAO-CENARIOS-FALHA.md](VALIDACAO-CENARIOS-FALHA.md).

## Linux e execução direta

Com Python 3 e as dependências instaladas, execute no host Docker:

```bash
python3 scripts/demo/dashboard.py
```

Em um servidor remoto, acesse por um túnel SSH para a porta local do monitor, por exemplo `ssh -L 18085:127.0.0.1:18085 usuario@servidor`, e abra `http://127.0.0.1:18085` no seu computador.

Para coletar um diagnóstico JSON sem subir a interface:

```powershell
tmp/monitor-venv/Scripts/python.exe scripts/demo/dashboard.py --once
```

Uma coleta com fontes indisponíveis ainda produz JSON; confira `groups.<fonte>.error` e os erros internos de cada banco. Esse comando não é uma aprovação automática de saúde.

## Verificar o código do monitor

```powershell
python scripts/demo/test_dashboard.py
python scripts/check-spacing.py
```

Os testes cobrem retenção de dados quando uma fonte falha, recuperação, deduplicação de eventos observados, detecção de pausa/rede/DLQ, limite da linha do tempo, identificação de tarefas ECS e endpoint HTTP sem operações de escrita.

Arquivos: `scripts/demo/dashboard.py` (servidor/estado), `scripts/demo/observability/collector.py` (consultas) e `scripts/demo/observability/public/` (HTML, CSS e JavaScript separados). O monitor de terminal existente, `scripts/demo/monitor.py`, continua disponível.

## Validação realizada em 24/11/2026

- Seis testes automatizados do monitor passaram.
- Todas as dez fontes de coleta responderam sem erro no MiniStack em execução.
- O F3 foi executado com o painel ligado: cinco publicações, um registro inbox para o messageId, uma notificação e quatro duplicatas ignoradas; a checagem de sobrevivência também passou.
- O navegador exibiu as quatro duplicatas na linha do tempo e permitiu filtrar pelo messageId, pausar e retomar a exibição, sem erros JavaScript observados.
- O verificador de espaçamento não encontrou pendências.

As evidências transitórias em `output/validation/` ficam fora do Git. A validação inicial do painel executou o F3; isso não representa aprovação automática dos demais cenários.
