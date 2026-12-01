# Interface web do StreamHub

PHP 8.3, Yii2, jQuery, Pico CSS e Video.js. O serviço mantém os endereços públicos anteriores,
incluindo `/home`, `/import`, `/review`, `/stream?id=...`, `/page/stream?id=...` e `/health.php`.

## Organização

```text
src/
  assets/                 AssetBundles: dependências e arquivos de cada página
  commands/               Inicialização idempotente do banco de contas
  config/                 Configuração web/console e registros de DI
  controllers/            HTTP, autorização e coordenação das telas
  helpers/                Apresentação compartilhada de status
  http/                   Transporte cURL, gateway e resposta das APIs
  models/forms/           Validação de entrada
  repositories/           Persistência de contas
  services/               Autenticação e clientes dos microsserviços
  views/                  Templates, layout e partials
  public/
    index.php             Único front controller
    css/app.css           Estilos compartilhados
    js/components/        Polling e inicialização do Video.js
    js/pages/             Upload/listagem e importações
tests/                    Testes de integração MVC, contas e clientes HTTP
```

Controllers e serviços recebem dependências pelo construtor. `HttpClientInterface`,
`ServiceGatewayInterface` e `UserRepositoryInterface` são registrados no container em
`src/config/common.php`. O método estático de identidade exigido pelo Yii2 é o ponto de integração
com o container para restaurar o usuário da sessão. Views não consultam APIs nem bancos.

## Executar

Na raiz do repositório:

```powershell
docker compose up --build
```

O comando sobe o modo padrão (MiniStack, web em http://localhost:18080). Para o modo local com RabbitMQ
(web em http://localhost:8080), use `docker compose -f docker-compose.local.yml up --build`.

O contêiner instala as versões de produção de `composer.lock`, prepara o schema existente e
preserva as contas e hashes de senha atuais. O usuário avaliador `admin/admin` só é criado se não existir.
O Apache publica apenas `src/public`; configurações, vendor e runtime ficam fora da raiz pública.

Endpoints e acesso ao banco usam as mesmas variáveis do compose: `ACCOUNTS_DSN`, `ACCOUNTS_USER`,
`ACCOUNTS_PASSWORD`, `VIDEO_API_URL`, `QUOTA_API_URL`, `NOTIFICATION_API_URL` e `IMPORTER_API_URL`.
`COOKIE_VALIDATION_KEY` pode ser configurada; quando ausente, a inicialização gera uma chave aleatória
no volume `web-runtime`, que também guarda as sessões. Sessões antigas do frontend procedural exigem novo login.

Todos os formulários têm CSRF. Logout e a ação de marcar notificações como lidas usam POST;
abrir a página de notificações não altera seu estado. A autenticação dos microsserviços continua
baseada na rede interna e nos headers existentes; esta migração não adiciona autenticação às APIs Go/C#.

## Validar e manter

Com PHP 8.3 e Composer disponíveis, neste diretório:

```powershell
composer install
composer check-style
composer test
```

O PHPUnit usa SQLite em memória e substitui as APIs externas por um gateway de teste.
É necessário habilitar `pdo_sqlite` para os testes, além das extensões exigidas pelo Composer.
A suíte verifica autenticação, CSRF, autorização de revisão, rotas, renderização, escape de conteúdo,
compatibilidade dos hashes de senha e contratos de chamada das APIs. Ela não substitui os cenários F1–F8.

Use `composer fix-style` para aplicar correções automáticas PSR-12. PHP usa quatro espaços,
UTF-8 e LF, conforme `.editorconfig` e `.gitattributes`. Não versione `vendor`, runtime nem assets publicados.

Status de vídeo e importação são constantes em `helpers/VideoStatus.php` e `helpers/ImportStatus.php`.
Códigos HTTP ficam em `http/HttpStatus.php` e, no navegador, em `public/js/constants/http-status.js`.
Separe atribuições de estruturas de controle com uma linha em branco e mantenha uma linha em branco
após blocos antes da próxima instrução. `else`/`elseif`, `catch`/`finally` e fechamentos externos permanecem juntos.

O `SqlUserRepository` acessa exclusivamente a tabela `users` do banco `accounts`, pertencente ao serviço web.
Esse acesso já existia antes do Yii2; o repository concentra as consultas que ficavam nas páginas PHP.
Os dados de vídeos, cotas, importações e notificações continuam sendo acessados por suas APIs.

Registre JS/CSS com os AssetBundles. `AppAsset` depende de `YiiAsset`, que carrega jQuery local e
a integração CSRF do Yii2. Bundles de upload/importação são exclusivos de suas páginas;
o bundle de Video.js é carregado apenas em reprodução/revisão. Pico CSS e Video.js mantêm CDNs
com versões fixas; jQuery é resolvido pelo Composer. Nenhuma view contém CSS ou JS inline próprio.

O polling espera cada consulta terminar antes de agendar a próxima, pausa consultas em abas ocultas
e interrompe a atualização quando a sessão expira. O upload mantém o indicador de progresso,
libera os controles mesmo após falhas e fecha o bloqueio da sessão antes da chamada longa ao serviço Go.
