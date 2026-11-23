# Laboratório de carga e escala

Painel local em Go, na porta **18085**, com assets próprios separados em `public/`.
Executa fora do ECS para não alterar sua própria capacidade ao observar as tarefas.

## Iniciar

```powershell
pwsh scripts/start-ministack.ps1 -LoadTest
```

Acesse http://localhost:18085. O script constrói as aplicações e reaplica suas tarefas ECS;
há interrupção breve das APIs. Use em desenvolvimento. O override
`docker-compose.loadtest.yml` define scanner EICAR com latência de 2 s, falha zero,
timeout da saga de 300 s e redução da escala após 30 s sem mensagens.
O mínimo/máximo continuam em 2/6 tarefas, com alvo de cinco mensagens por tarefa.

Para voltar ao perfil normal, pare o painel e reaplique a configuração padrão:

```powershell
docker compose -f docker-compose.ministack.yml -f docker-compose.loadtest.yml stop loadtest
pwsh scripts/start-ministack.ps1
```

`pwsh scripts/stop-ministack.ps1` também para o painel antes de encerrar o ambiente.

## Executar um ensaio

1. Espere aparecer **Ao vivo**, sem erros de infraestrutura.
2. Escolha a taxa inicial, teto, incremento, duração de cada etapa e concorrência máxima.
3. Clique em **Iniciar teste**. Perfil inicial: 1 a 6 req/s, incremento 1, 20 s por etapa:
   420 uploads em dois minutos. Um ensaio menor: 1 a 4 req/s, etapas de 10 s (100 uploads).
4. Observe a fila aumentar, o `desiredCount` mudar e novas tarefas entrarem em execução.
5. Ao encerrar os envios, espere o processamento e a fila drenarem. Depois de 30 s o
   controlador deve solicitar retorno para duas tarefas. A coleta continua após o teste terminar.
6. Exporte o JSON antes de iniciar outro teste ou reiniciar o painel.

**Parar envios** cancela o agendamento. Requisições já em andamento terminam, e os vídeos
aceitos continuam sendo acompanhados e limpos. Não é necessário encerrar os contêineres.
Só há um ensaio ativo por painel. Limites: 20 req/s, 64 requisições simultâneas,
1.500 uploads e dez minutos de envio. A coleta retém as últimas 600 amostras em memória.

## O que é exercitado

O gerador chama `POST /videos` na API de vídeo do ECS, usando uploads sintéticos de 2 KB,
com título/chave `loadtest-<ensaio>-<sequência>` e usuário interno diferente por upload.
Isso evita que a cota de dez vídeos encerre a carga antes de exercitar o scanner.
O cenário passa por vídeo, S3, SNS/SQS, quota e scanner. Web e importer são monitorados,
mas não recebem navegação ou importações YouTube neste perfil.

O retorno 202 mede aceitação HTTP; não significa scan concluído. O painel consulta apenas
os IDs devolvidos aos seus uploads. Ao detectar `IN_REVIEW`, reprova o vídeo com motivo
de limpeza, exercitando compensação, liberação de cota e notificação. Os objetos são
removidos; linhas SQL e notificações dos usuários de teste permanecem como evidência.
Não há exclusão global, purge de filas nem acesso direto ao banco de outro serviço.

Os arquivos não são vídeos reproduzíveis. A latência EICAR simulada cria trabalho pendente,
mas não representa uso de CPU de antivírus real nem banda de uploads grandes. O alvo é
o comportamento da fila e da escala. Usuários de teste não são contas criadas no web.

## Métricas

- Taxa planejada, tentativas iniciadas e respostas HTTP 202 por segundo.
- Falhas HTTP/transporte, envios não realizados por limite de concorrência e falhas da saga.
- p95 HTTP das tentativas; p95 observado até revisão/limpeza, com polling a cada quatro segundos.
- Mensagens esperando/em processamento e tamanho da DLQ do scanner, via API SQS.
- Tarefas desejadas, em execução e pendentes dos seis serviços, via API ECS.
- CPU, memória e bytes de rede acumulados por contêiner, via Docker Engine API.
- CPU/memória agregadas por serviço, gráficos históricos e eventos de mudança de réplicas.

CPU de 100% equivale a um núcleo. A memória exclui cache inativo quando disponível.
As métricas de rede são contadores desde o início de cada contêiner, não taxa em bytes/s.
O painel filtra a rede `streamhub-ministack`, incluindo infraestrutura e o próprio gerador.
A coleta ocorre aproximadamente a cada quatro segundos, sem CloudWatch.
Falhas de coleta ficam visíveis; dados ausentes não devem ser interpretados como consumo zero.

A confirmação de revisão/limpeza não espera as filas de notificação e cota drenarem.
Uploads com erro de transporte podem ter sido aceitos pelo backend sem devolver o ID;
nesses casos o painel não consegue garantir a limpeza automática daquele objeto.
Se restarem IDs pendentes após dez minutos de observação, eles são mantidos no estado
exportado e um novo ensaio fica bloqueado até investigar/reiniciar o painel.

O gerador compartilha CPU, memória e rede do Docker Desktop com o sistema testado;
os números não representam capacidade de produção. O controlador é o `scaler.py`
existente, que chama ECS UpdateService; o painel observa sua decisão e não escala tarefas.

## Endpoints do painel

| Método | URI (host :18085 / contêiner :8085) | Função |
|---|---|---|
| GET | `/` | Interface visual |
| GET | `/app.js`, `/app.css` | Assets locais |
| GET | `/health` | Saúde do processo |
| GET | `/api/state` | Última amostra, histórico e ensaio |
| GET | `/api/export` | Download JSON dos resultados |
| POST | `/api/start` | Iniciar perfil JSON |
| POST | `/api/stop` | Interromper novos envios |

POSTs exigem `X-Loadtest-Request: 1`. O serviço fica ligado somente a 127.0.0.1 no host;
não o publique na internet. O socket Docker fornece acesso privilegiado ao daemon mesmo
quando montado com `:ro`; o código do painel usa apenas operações GET de observação.
O alvo e o endpoint aceitos pelo binário ficam restritos ao MiniStack local.

## Testes automatizados

```powershell
docker build --target go-test -f services/tests/Dockerfile services
```

Inclui limites do perfil, identificação de usuários/chaves, distinção entre HTTP aceito e
falha, limpeza dos IDs próprios, cancelamento antes do envio e cálculo de CPU/reset de contador.
O módulo usa interfaces para observação e cliente HTTP injetado no gerador.
