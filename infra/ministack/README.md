# AWS local com MiniStack

Este ambiente separado preserva a stack padrão com PostgreSQL/RabbitMQ. Não requer conta AWS.
Requer Docker Desktop com contêineres Linux e PowerShell 7. O provisionador Python é uma ferramenta
de infraestrutura; os serviços continuam em PHP, Go e C#.

```powershell
pwsh scripts/start-ministack.ps1
```

O script constrói as seis imagens, inicia o MiniStack e provisiona:

- S3: buckets `staging` e `videos`, com persistência dos objetos.
- RDS PostgreSQL: instância `streamhub`, com banco/usuário próprio para cada serviço.
- SNS: tópico `streamhub-<TipoDoEvento>` por evento do contrato.
- SQS: cinco filas, cada uma com DLQ, long polling e redrive após quatro recebimentos.
  Nomes lógicos com ponto são convertidos para hífen no adaptador (ex.: `quota.events` →
  `quota-events`), respeitando nomes válidos da AWS. DLQs usam o sufixo `-dlq`.
- ECS: cluster `streamhub`, seis services e duas tarefas iniciais do scanner.
- Controlador local: scanner entre duas e seis tarefas, alvo de cinco mensagens por tarefa.
  Consulta atributos SQS a cada dez segundos. Reduz para duas após cinco minutos sem mensagens
  pendentes nem em processamento. A métrica inclui mensagens em processamento.

Aplicação: http://localhost:18080 (admin/admin). APIs: vídeo 18081, cota 18082,
notificações 18083 e importação 18084. MiniStack: localhost:4566. Essa porta não pode estar
ocupada pelo override antigo `docker-compose.aws.yml`.

Os SDKs usam `AWS_ENDPOINT_URL=http://ministack:4566`. O endpoint público S3 é
`http://localhost:4566`, para o navegador acessar URLs assinadas. Credenciais `test` são exclusivamente
locais. O provisionador recusa endpoints diferentes. Os bancos usam o endpoint SQL retornado pelo
RDS; a porta 4566 é somente para a API de gerenciamento.

## Limites locais

O MiniStack recebe o socket Docker para criar contêineres RDS e ECS. Os dados ficam em volumes
Docker; não são migrados da stack padrão. Estado do emulador é persistido no encerramento normal.
Use o script de parada para encerrar recursos criados fora do Compose:

```powershell
pwsh scripts/stop-ministack.ps1
```

Apenas `docker compose down` não garante parar tarefas ECS e o PostgreSQL criado pelo RDS.
Como `StopDBInstance` no emulador não encerra o processo PostgreSQL, o script também para
o contêiner identificado pelos labels da instância MiniStack atual; o início retoma esse contêiner.
Não use `down -v` para manter os volumes. O script de inicialização também serve para reaplicar
configuração e reconstruir imagens; a troca das tarefas HTTP tem interrupção breve.

As APIs usam portas fixas e uma réplica neste ambiente. O scanner não publica portas e pode
escalar. O web usa sessão em arquivo; múltiplas réplicas exigiriam sessão compartilhada. Uma
implantação real deve usar balanceamento, descoberta de serviços, task roles e segredos apropriados.
As APIs internas continuam confiando nos headers de usuário, conforme o modo local do projeto.

O controlador de escala é próprio: não simula integralmente Application Auto Scaling/CloudWatch.
As métricas SQS no CloudWatch e os disparos das políticas possuem limitações no MiniStack.
Mensagens usam entrega ao menos uma vez: inbox/outbox e guardas transacionais permanecem essenciais.
O adaptador renova a invisibilidade a cada 20 segundos, por mais 60 segundos, enquanto trabalha;
falha de renovação cancela o handler. Consumo é sequencial por consumidor; réplicas fornecem paralelismo.
Falhas deixam a mensagem disponível após o timeout, até o redrive para DLQ.

Na AWS real, os SDKs podem usar a cadeia padrão de credenciais e endpoints normais, mas este
provisionador é intencionalmente local. A implantação real exige infraestrutura própria.

## Verificação

```powershell
docker compose -f docker-compose.ministack.yml logs autoscaler
docker compose -f docker-compose.ministack.yml run --rm --no-deps provision python -c "from provision import client; print(client('ecs').describe_services(cluster='streamhub', services=['scanner']))"
```

O teste de integração em `scripts/test-ministack.ps1` valida upload, análise, publicação,
download S3, cota e notificação, envolvendo os adaptadores Go e C#.

Documentação: https://ministack.org/docs/configuration e https://ministack.org/docs/limitations.
