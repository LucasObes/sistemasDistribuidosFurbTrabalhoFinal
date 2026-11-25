# Comandos úteis para demonstrar o fluxo de um vídeo

Execute os comandos no **PowerShell**, na raiz do projeto. Todos os comandos abaixo são de consulta: não alteram registros nem arquivos no S3.

Vídeo utilizado: **MiniStack integration** — `3b04e02b-343a-41f9-9306-6afa699fc236`.

## 1. Preparar as variáveis

Define o ID usado nas consultas e localiza os contêineres do PostgreSQL/RDS e do serviço de vídeo. Execute este bloco antes dos demais, na mesma sessão do PowerShell. Se os contêineres forem recriados, execute novamente.

```powershell
$videoId = '3b04e02b-343a-41f9-9306-6afa699fc236'
$rdsContainer = docker ps -q --filter label=ministack=rds
$videoContainer = docker ps -q --filter ancestor=streamhub-ministack/video:dev
```

## 2. Consultar o vídeo pela API

Faz uma requisição HTTP GET ao serviço de vídeo, na porta **18081**, e apresenta a resposta em JSON. Permite conferir o status e os dados do vídeo sem acessar o banco diretamente.

```powershell
Invoke-RestMethod "http://localhost:18081/videos/$videoId" | ConvertTo-Json -Depth 10
```

## 3. Consultar o registro no banco

Executa uma consulta SQL no banco `video`, dentro do contêiner PostgreSQL/RDS. Mostra ID, título, status, chave do arquivo, avaliador e data da última atualização. Serve para comprovar que o estado está persistido.

```powershell
docker exec $rdsContainer psql -U postgres -d video -c "SELECT id, title, status, storage_key, reviewed_by, updated_at FROM videos WHERE id='$videoId';"
```

## 4. Consultar o histórico da saga

Lista os registros da tabela `video_history` relacionados ao vídeo. Permite mostrar as transições registradas durante o processamento, incluindo o retorno manual para revisão. A consulta não define uma ordem de exibição.

```powershell
docker exec $rdsContainer psql -U postgres -d video -c "SELECT * FROM video_history WHERE video_id='$videoId';"
```

## 5. Consultar o arquivo na quarentena — bucket staging

Usa o cliente S3 configurado no projeto para listar objetos cujo nome começa com o ID informado. O comando roda no contêiner `autoscaler`, que possui as dependências e a configuração de acesso ao MiniStack.

Enquanto o vídeo estiver em revisão, o arquivo deve estar em `staging`. Um resultado `[]` significa que não foi encontrado nenhum objeto com esse prefixo nesse bucket.

```powershell
docker compose exec -T autoscaler python -c "from provision import client; print(client('s3').list_objects_v2(Bucket='staging', Prefix='$videoId').get('Contents', []))"
```

## 6. Consultar o arquivo publicado — bucket videos

Lista os objetos com o prefixo do vídeo no bucket `videos`. Após a aprovação e publicação, o arquivo deve aparecer aqui e deixar de existir em `staging`.

```powershell
docker compose exec -T autoscaler python -c "from provision import client; print(client('s3').list_objects_v2(Bucket='videos', Prefix='$videoId').get('Contents', []))"
```

## 7. Obter a URL temporária de prévia

Consulta o endpoint de prévia, que devolve uma URL temporária para o arquivo em quarentena. Funciona quando o vídeo está em `IN_REVIEW`; em outro estado, a API responde com conflito HTTP 409. Este comando obtém a URL, mas não abre o player.

```powershell
Invoke-RestMethod "http://localhost:18081/videos/$videoId/preview" | ConvertTo-Json
```

## 8. Procurar o vídeo nos logs

Lê os logs das últimas 24 horas do contêiner atual do serviço de vídeo e mostra somente as linhas que contêm o ID. Útil para localizar registros de processamento e publicação. Logs de contêineres anteriores não aparecem nesta consulta.

```powershell
docker logs --since 24h $videoContainer 2>&1 | Select-String -SimpleMatch $videoId
```

## 9. Acompanhar os logs do vídeo ao vivo

Exibe as últimas 100 linhas e continua acompanhando novos logs, filtrando pelo ID do vídeo. Deixe aberto durante a aprovação para observar os registros gerados. Encerre com **Ctrl+C**; isso não interrompe o serviço.

```powershell
docker logs --follow --tail 100 $videoContainer 2>&1 | Select-String -SimpleMatch $videoId
```

## 10. Listar contêineres, estados e portas

Mostra os contêineres em execução, seus nomes, estados e mapeamentos de portas. Ajuda a identificar as tarefas ECS criadas pelo MiniStack e conferir quais serviços estão ativos.

```powershell
docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}"
```

## 11. Acompanhar o consumo dos contêineres

Exibe CPU, memória, tráfego de rede e outras métricas dos contêineres em execução. Útil durante testes de carga para acompanhar o consumo de cada serviço. Encerre com **Ctrl+C**.

```powershell
docker stats
```

## Sequência sugerida para a demonstração

1. Execute a preparação das variáveis.
2. Consulte o vídeo pela API e pelo banco: antes da aprovação, o status esperado é `IN_REVIEW`.
3. Consulte os dois buckets: antes da aprovação, o arquivo deve estar em `staging`, e a consulta ao bucket `videos` deve retornar `[]`.
4. Abra os logs ao vivo em outro terminal, preparando as variáveis também nesse terminal.
5. Acesse <http://localhost:18080/review> com a conta de avaliador e aprove o vídeo.
6. Repita as consultas da API, banco e buckets: o status esperado passa a ser `PUBLISHED`, o arquivo aparece em `videos` e sai de `staging`.
7. Consulte o histórico da saga para mostrar os estados registrados.

O vídeo foi colocado manualmente em revisão a pedido do usuário. Esse preparo reutiliza um registro existente e não representa uma nova execução completa da saga desde o upload. O status observado dependerá das ações realizadas após esse preparo.
