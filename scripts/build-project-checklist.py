"""Gera o checklist técnico em output/pdf usando ReportLab."""
from pathlib import Path
from xml.sax.saxutils import escape

from reportlab.lib import colors
from reportlab.lib.pagesizes import A4
from reportlab.lib.styles import ParagraphStyle
from reportlab.lib.units import mm
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.platypus import (
    Flowable, KeepTogether, PageBreak, Paragraph, SimpleDocTemplate, Spacer, Table, TableStyle,
)

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "output/pdf/Checklist_StreamHub_URLs_e_Requisitos.pdf"
pdfmetrics.registerFont(TTFont("Body", "C:/Windows/Fonts/arial.ttf"))
pdfmetrics.registerFont(TTFont("BodyBold", "C:/Windows/Fonts/arialbd.ttf"))
pdfmetrics.registerFontFamily("Body", normal="Body", bold="BodyBold")
NAVY = colors.HexColor("#15334A")
TEAL = colors.HexColor("#087F83")
GRAY = colors.HexColor("#536576")
STYLES = {
    "body": ParagraphStyle("body", fontName="Body", fontSize=9, leading=12.2, spaceAfter=6, textColor=NAVY),
    "small": ParagraphStyle("small", fontName="Body", fontSize=8, leading=10.5, spaceAfter=4, textColor=GRAY),
    "cell": ParagraphStyle("cell", fontName="Body", fontSize=8.2, leading=10.7, textColor=NAVY, splitLongWords=True),
    "head": ParagraphStyle("head", fontName="BodyBold", fontSize=8.3, leading=11, textColor=colors.white),
    "title": ParagraphStyle("title", fontName="BodyBold", fontSize=21, leading=25, spaceAfter=12, textColor=NAVY),
    "section": ParagraphStyle("section", fontName="BodyBold", fontSize=12, leading=16, spaceBefore=9, spaceAfter=7, textColor=TEAL),
}

STORY = []


class Check(Flowable):
    def __init__(self, checked=False):
        super().__init__()
        self.checked = checked
        self.width = self.height = 10

    def draw(self):
        self.canv.setStrokeColor(TEAL if self.checked else GRAY)
        self.canv.setLineWidth(0.8)
        self.canv.rect(0, 0, 8, 8)

        if self.checked:
            self.canv.line(1.5, 4, 3.5, 2)
            self.canv.line(3.5, 2, 7, 6.5)


def p(text, style="body"):
    return Paragraph(escape(text).replace("\n", "<br/>"), STYLES[style])


def text(value, style="body"):
    STORY.append(p(value, style))


def section(value):
    text(value, "section")


def page(title, intro):
    if STORY:
        STORY.append(PageBreak())

    text(title, "title")
    text(intro)


def table(headers, rows, widths):
    data = [[p(" " if h == "OK" else h, "head") for h in headers]]
    data += [[cell if isinstance(cell, Flowable) else p(str(cell), "cell") for cell in row] for row in rows]
    result = Table(data, colWidths=[width * mm for width in widths], repeatRows=1, hAlign="LEFT")
    result.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, 0), NAVY),
        ("VALIGN", (0, 0), (-1, -1), "TOP"),
        ("LEFTPADDING", (0, 0), (-1, -1), 6),
        ("RIGHTPADDING", (0, 0), (-1, -1), 6),
        ("TOPPADDING", (0, 0), (-1, -1), 6),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 6),
        ("ROWBACKGROUNDS", (0, 1), (-1, -1), [colors.HexColor("#F0F5F8"), colors.white]),
        ("LINEBELOW", (0, 0), (-1, 0), 0.5, NAVY),
    ]))
    STORY.append(result)
    STORY.append(Spacer(1, 5))


def item(label, detail="", checked=False):
    content = p(label + ("\n" + detail if detail else ""))
    row = Table([[Check(checked), content]], colWidths=[7 * mm, 167 * mm])
    row.setStyle(TableStyle([
        ("VALIGN", (0, 0), (-1, -1), "TOP"),
        ("LEFTPADDING", (0, 0), (-1, -1), 0),
        ("TOPPADDING", (0, 0), (-1, -1), 3),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 4),
    ]))
    STORY.append(KeepTogether(row))


page("StreamHub\nChecklist técnico do projeto", "Sistemas Distribuídos - FURB | Referência: 22/11/2026")
text("Inventário das rotas e portas configuradas, arquitetura implementada e verificações restantes do trabalho. Endereços representam a configuração versionada; IPs RDS e URLs assinadas variam em execução.")
section("Como usar")
text("Caixa marcada: implementação identificada ou teste concluído, conforme a descrição. Caixa vazia: ação de validação ou entrega ainda a concluir. Nos inventários de rotas, as caixas ficam vazias para permitir a conferência manual; isso não significa que a rota esteja ausente.")
section("Portas e endereços base")
table(["Componente", "Local: host / porta interna", "MiniStack: host / porta interna"], [
    ["Web Yii2", "http://localhost:8080 / 80", "http://localhost:18080 / 80"],
    ["Vídeo Go", "http://localhost:8081 / 8081", "http://localhost:18081 / 8081"],
    ["Cota C#", "http://localhost:8082 / 8082", "http://localhost:18082 / 8082"],
    ["Notificação C#", "http://localhost:8083 / 8083", "http://localhost:18083 / 8083"],
    ["Importação Go", "http://localhost:8084 / 8084", "http://localhost:18084 / 8084"],
    ["Scanner Go", "http://scanner:8090 (rede interna)", "8090 por tarefa; sem porta no host"],
    ["RabbitMQ", "amqp://rabbitmq:5672; host :5672", "Não utilizado neste modo"],
    ["RabbitMQ UI", "http://localhost:15672 / 15672", "Não utilizado neste modo"],
    ["PostgreSQL", "postgres:5432; host localhost:5432", "Endpoint RDS dinâmico; SQL interno :5432"],
    ["APIs AWS emuladas", "Somente com override S3: :4566", "http://localhost:4566 / 4566"],
], [35, 70, 69])
text("A porta 80 é interna ao contêiner web. O scanner não publica 8090 no host. No RDS, use o Endpoint.Address e Endpoint.Port retornados por DescribeDBInstances; 4566 não é porta SQL. Os dois modos MiniStack não podem ocupar 4566 simultaneamente.", "small")
section("Início e acesso")
item("Local (RabbitMQ): docker compose -f docker-compose.local.yml up --build", "Aplicação em localhost:8080.", True)
item("AWS local (padrão e modo da defesa): docker compose up --build", "Um único comando constrói as imagens, sobe o MiniStack, provisiona S3, SNS/SQS, RDS e ECS e inicia o controlador de escala. Aplicação em localhost:18080; acesso de demonstração: admin/admin. Atalho: pwsh scripts/start-ministack.ps1.", True)
item("Parada AWS local: pwsh scripts/stop-ministack.ps1", "Preserva volumes e encerra tarefas ECS e o PostgreSQL real.", True)

page("01 / Rotas da interface", "Para cada URI abaixo, use http://localhost:8080 no modo local ou http://localhost:18080 no MiniStack. Ambos encaminham ao Apache na porta interna 80.")
table(["OK", "Método", "URI e parâmetros", "Finalidade / acesso"], [
    [Check(), "GET / POST", "/", "Tela de login e autenticação."],
    [Check(), "GET / POST", "/register", "Cadastro de usuário."],
    [Check(), "POST", "/logout", "Encerrar sessão; autenticado."],
    [Check(), "GET", "/home", "Meus vídeos e cota; autenticado."],
    [Check(), "POST", "/upload", "Upload multipart: title, file; resposta JSON; autenticado."],
    [Check(), "GET / POST", "/review", "Lista e decisão: videoId, decision, reason; avaliador."],
    [Check(), "GET", "/videos?status=<status>", "Lista geral e filtro de status; avaliador."],
    [Check(), "GET / POST", "/stream?id=<videoId>", "Player; POST segue/deixa de seguir com sessão."],
    [Check(), "GET / POST", "/page/stream?id=<videoId>", "Alias do mesmo player."],
    [Check(), "GET / POST", "/import", "Formulário YouTube: url e title; autenticado."],
    [Check(), "GET / POST", "/users", "Usuários e ações de seguir; autenticado."],
    [Check(), "GET / POST", "/notifications", "Notificações e marcar como lidas; autenticado."],
    [Check(), "GET", "/api?action=my-videos", "Polling HTML/JSON dos vídeos e cota; autenticado."],
    [Check(), "GET", "/api?action=my-imports", "Polling HTML/JSON das importações; autenticado."],
    [Check(), "GET", "/health", "Health check público do web."],
    [Check(), "GET", "/health.php", "Alias de compatibilidade do health check."],
], [8, 24, 66, 76])
section("Conferências da interface")
text("Front controller físico: /index.php, nas mesmas portas do web. As rotas apresentadas são as pretty URLs configuradas; arquivos estáticos não exigem sessão.", "small")
item("Validar sessão, permissões e CSRF", "POSTs da interface usam token CSRF. Um visitante só pode reproduzir vídeo publicado; o dono pode consultar seu vídeo. Revisão e lista geral exigem avaliador.")
item("Validar aliases e parâmetros inválidos", "As URLs seguem urlManager com parsing estrito. Não presumir que /auth/login, /video/index ou outras rotas internas Yii2 estejam publicadas.")
item("Validar saída de erro e polling quando uma API cai", "Conferir mensagens na interface, resposta HTTP e retomada do polling.")
text("Fonte: services/web/src/config/web.php e controllers Auth, Video, Import, Social, Feed, Health e Base.", "small")

page("02 / APIs Go e mídia", "Vídeo: localhost:8081 (local) ou localhost:18081 (MiniStack), porta interna 8081. Importer: localhost:8084 ou localhost:18084, porta interna 8084. Todas as bases usam http://.")
table(["OK", "Método", "URI", "Contrato principal"], [
    [Check(), "POST", "/videos", "Multipart title/file. Headers X-User-Id e X-User-Name. Idempotency-Key opcional. 202 com id/statusUrl."],
    [Check(), "GET", "/videos?ownerId=<id>&status=<status>", "Lista vídeos; filtros opcionais."],
    [Check(), "GET", "/videos/<id>", "Vídeo/status; playbackUrl quando publicado."],
    [Check(), "GET", "/videos/<id>/preview", "URL de quarentena; somente status IN_REVIEW. Permissão do avaliador é aplicada no web."],
    [Check(), "POST", "/videos/<id>/review", "JSON: approved, reason, reviewer. Rejeição exige reason."],
    [Check(), "GET", "/health", "Vídeo: verifica acesso ao banco."],
    [Check(), "GET", "/media/<bucket>/<key>?exp=<unix>&sig=<hmac>", "Somente STORAGE_DRIVER=local. URL assinada, expiração e Range para o player."],
    [Check(), "POST", "/imports", "JSON: url, title opcional. Headers de usuário; 202 com id/status/statusUrl."],
    [Check(), "GET", "/imports?ownerId=<id>", "Últimas 50 importações; filtro opcional."],
    [Check(), "GET", "/imports/<id>", "Estado/progresso da importação."],
    [Check(), "GET", "/health", "Importer: verifica acesso ao banco."],
], [8, 20, 66, 80])
section("Scanner")
item("GET http://scanner:8090/health (somente rede interna)", "Cada réplica oferece o health check na porta 8090. No ECS, o endereço da tarefa varia. O serviço processa mensagens; não recebe uploads por HTTP.")
section("Limites de acesso")
text("As APIs internas confiam nos headers enviados pelo web. A exposição de suas portas em desenvolvimento não implementa autenticação/autorização de produção. Não há Swagger/OpenAPI publicado no código atual.")
text("PORT permite alterar a escuta Go de video/importer; o mapeamento de portas, os clientes e os health checks também precisam acompanhar a alteração.", "small")
text("Fonte: services/video/api.go e main.go; services/importer/api.go e main.go; services/scanner/main.go; services/libs/go/storage/local.go.", "small")

page("03 / APIs C# e infraestrutura local", "Cota: http://localhost:8082 ou http://localhost:18082, porta interna 8082. Notificação: http://localhost:8083 ou http://localhost:18083, porta interna 8083.")
table(["OK", "Serviço", "Método / URI", "Finalidade"], [
    [Check(), "quota", "GET /quotas/<userId>", "Cota usada e limite; userId numérico."],
    [Check(), "quota", "GET /health", "Conectividade PostgreSQL."],
    [Check(), "notification", "POST /follows", "JSON: followerId, followeeId."],
    [Check(), "notification", "DELETE /follows?followerId=<id>&followeeId=<id>", "Deixar de seguir."],
    [Check(), "notification", "GET /follows?followerId=<id>", "IDs dos usuários seguidos."],
    [Check(), "notification", "GET /notifications?userId=<id>", "Lista de notificações."],
    [Check(), "notification", "POST /notifications/read?userId=<id>", "Marcar notificações como lidas."],
    [Check(), "notification", "GET /health", "Conectividade PostgreSQL."],
], [8, 26, 82, 58])
section("RabbitMQ: modo local")
item("amqp://rabbitmq:5672/", "Conexão entre contêineres; no host: amqp://localhost:5672/. Exchange events, routing key = type; exchange dlx para falhas.")
item("http://localhost:15672/", "Interface de administração; API de gerenciamento também usa 15672.")
item("POST /api/exchanges/%2F/events/publish", "Na base localhost:15672; usado pelos testes F3/F4 para republicar envelopes. Exige autenticação Basic.")
item("GET /api/queues/%2F/<fila>", "Na base localhost:15672; inspeciona filas/DLQs nos scripts. %2F representa o virtual host /.")
section("Banco por serviço")
text("URI SQL local: postgresql://<usuario>:<senha>@localhost:5432/<banco>. Entre contêineres, host postgres:5432. No MiniStack, substituir host/porta pelo endpoint RDS retornado; não há porta SQL fixa publicada pelo Compose.")
item("Bancos accounts, video, quota, notification e importer", "Um usuário proprietário por banco. Scanner não possui banco. O web guarda contas; sessões PHP ficam em arquivos runtime/sessions.", True)
item("DSN web: pgsql:host=<host>;port=<porta>;dbname=accounts", "Go usa DATABASE_URL em formato PostgreSQL URI; C# usa connection string Npgsql.", True)
text("Fontes: endpoints C#, HealthEndpoints.cs, docker-compose.local.yml, infra/postgres/init.sql e scripts F3/F4.", "small")

page("04 / Recursos MiniStack e suas URIs", "Base externa: http://localhost:4566. Base entre contêineres: http://ministack:4566. S3, SNS, SQS, RDS e ECS usam a mesma porta de API, com operações e protocolos próprios de cada SDK.")
item("GET /_ministack/health", "Health check do emulador, na porta 4566. Não confundir com /health dos aplicativos.")
item("S3: s3://staging/<key> e s3://videos/<key>", "Quarentena e mídia publicada. URIs s3:// são identificadores de objetos, sem porta própria.", True)
item("S3 HTTP: http://localhost:4566/<bucket>/<key>?X-Amz-...", "URLs assinadas para preview/reprodução; o query string é gerado pelo SDK. Dentro da rede, usar ministack:4566.")
item("SNS: arn:aws:sns:us-east-1:000000000000:streamhub-<Tipo>", "Tópico por tipo: QuotaRequested, QuotaReserved, QuotaRejected, ScanRequested, VideoScanned, VideoPublished, VideoRejected e ImportRequested. ARN não é URL e não tem porta.", True)
item("SQS: http://ministack:4566/000000000000/<fila>", "Formato de referência; GetQueueUrl é a fonte do endereço efetivo. Filas: quota-events, video-events, notification-events, scanner-scan-requested e importer-import-requested.", True)
item("SQS DLQs: <fila>-dlq", "Cinco filas de erro, na mesma porta 4566. Nomes lógicos com pontos são convertidos em hífens no adaptador. Redrive configurado com maxReceiveCount=4.", True)
item("RDS: instância streamhub", "DescribeDBInstances via API :4566 devolve Endpoint.Address/Port para acesso SQL real. Um PostgreSQL com cinco bancos e usuários separados.", True)
item("ECS: cluster streamhub", "Services web, video, quota, notification, importer e scanner. Task definitions streamhub-<serviço>. API de gestão :4566; aplicativos mantêm suas próprias portas.", True)
item("ECS: http://host.docker.internal:18081 a :18084", "Endereços usados pelas tarefas locais para chamar as APIs publicadas no host. O acesso do navegador usa localhost.", True)
item("Provisionamento e controlador de escala: sem endpoint HTTP", "Ferramentas de infraestrutura. O controlador consulta SQS e chama UpdateService no ECS.", True)
section("Checklist de operação")
item("Confirmar health e sete tarefas executando", "Cinco serviços com uma tarefa, mais scanner com duas; /health 18080 a 18084 respondendo após o compose único. Não contar o número de filas/tópicos como categorias de nuvem diferentes.", True)
item("Trocar configuração de um service sem reprovisionar tudo", "python scripts/demo/set_env.py <serviço> CHAVE=valor registra nova revisão da task definition. O scanner troca por deploy contínuo, sem brigar com o controlador de escala.", True)
item("Testar escala automática de 2 até 6 scanners e retorno", "Controlador próprio (não é Application Auto Scaling/CloudWatch nativo). validado com scripts/demo/load_test.py (3 uploads/s por 30 s): subiu de 2 para 6 tarefas e voltou a 2 após 60 s de fila vazia.", True)
text("Fonte: docker-compose.yml; infra/ministack/provision.py, scaler.py e README.md; adaptadores sqs.go e SqsBus.cs.", "small")

page("05 / Assets e dependências externas", "As URIs locais abaixo usam as bases do web: http://localhost:8080 ou http://localhost:18080. Porta interna 80. Não são APIs de negócio.")
table(["OK", "URI local (GET)", "Função"], [
    [Check(), "/css/app.css", "CSS próprio."],
    [Check(), "/js/constants/http-status.js", "Constantes HTTP compartilhadas."],
    [Check(), "/js/components/polling.js", "Polling reutilizável."],
    [Check(), "/js/components/player.js", "Inicialização do Video.js."],
    [Check(), "/js/pages/videos.js", "Upload e atualização da lista."],
    [Check(), "/js/pages/imports.js", "Atualização das importações."],
    [Check(), "/assets/<hash>/jquery.js", "Publicado pelo YiiAsset; hash dinâmico."],
    [Check(), "/assets/<hash>/yii.js", "Integração Yii2/CSRF; hash dinâmico."],
], [8, 91, 75])
section("Saídas externas em tempo de execução")
item("HTTPS / porta 443: Pico CSS", "https://cdn.jsdelivr.net/npm/@picocss/pico@2.1.1/css/pico.min.css")
item("HTTPS / porta 443: Video.js", "https://vjs.zencdn.net/8.10.0/video-js.css\nhttps://vjs.zencdn.net/8.10.0/video.min.js")
item("YouTube: HTTPS 443 ou HTTP 80 conforme a URL informada", "Hosts aceitos: youtube.com, www.youtube.com, m.youtube.com, music.youtube.com e youtu.be. A reprodução/download pode consultar CDNs e subdomínios dinâmicos pelo yt-dlp.")
item("ClamAV opcional: tcp://clamav:3310", "Somente SCANNER_DRIVER=clamav. O adapter existe; nenhum serviço clamd é provisionado pelos Compose atuais. random/eicar não usam essa porta.")
section("Alcance do inventário")
text("Inclui rotas de execução, protocolos internos, recursos AWS e assets consumidos pelo aplicativo. Não enumera URLs transitórias de pacotes, registries, mirrors ou downloads de build: elas dependem de Composer, Go, NuGet, apt e das imagens base. Por exemplo, o build do importer consulta GitHub por HTTPS 443 para obter yt-dlp.")
text("URLs assinadas, IDs, hashes de assets, IPs de tarefas e endpoints RDS são valores dinâmicos. Os modelos acima documentam essas famílias de URI sem inventar um endereço fixo.", "small")
text("Fonte: AssetBundles Yii2, services/web/src/public, services/importer/api.go e Dockerfile, scanner/engine/engine.go.", "small")

page("06 / Implementação e requisitos R1-R6", "Conferência contra o documento original Trabalho Final - Quarta.docx. Ter código implementado não substitui a demonstração de falhas exigida pelo professor.")
section("Implementado")
item("Seis microsserviços em três linguagens", "PHP/Yii2; Go (video, scanner, importer); C# (quota, notification). Pelo menos três serviços são coordenados por eventos.", True)
item("Saga com compensação e evento com vários interessados", "Fluxo: cota > scan > revisão. Rejeição libera cota e remove staging. VideoPublished/VideoRejected chegam a quota e notification.", True)
item("Quatro categorias no modo MiniStack", "Mensageria SNS/SQS, banco RDS, objetos S3 e computação ECS; sem DynamoDB.", True)
item("Contratos, isolamento e contêineres", "Envelope com messageId/correlationId/type/version/occurredAt/payload, JSON Schemas, bancos próprios, Dockerfiles e health checks.", True)
item("Manutenibilidade e interface", "DI explícita, stores/handlers, interfaces de provedores, Yii2/PSR-12, jQuery via YiiAsset, assets separados e constantes de status.", True)
section("Requisitos centrais: ações para concluir a validação")
item("R1 - Fechar idempotência de todos os consumidores", "Video, quota e notification têm inbox/efeito/outbox transacionais. Importer não registra messageId em inbox e pode repetir downloads concorrentes; definir claim/guarda e testar. Scanner sem estado pode repetir scan: justificar o tratamento dos efeitos persistentes.")
item("R2 - Demonstrar cota sob concorrência", "UPDATE condicional. F5 no MiniStack: 100 uploads simultâneos, exatamente 10 reservas e 90 REJECTED_QUOTA; quota used=10 no RDS.", True)
item("R3 - Confirmar API 202 e consulta posterior", "Implementado em vídeo/importação. Upload 202 e polling/status de vídeo foram validados no MiniStack. Falta demonstrar importação real completa.")
item("R4 - Demonstrar concorrência e ordenação", "F8 no MiniStack: 9 scans divididos entre 3 tarefas e nenhum vídeo com duas transições para IN_REVIEW. Ordenação: só o video muda o estado e toda transição confere o estado esperado; a F7 mostra o descarte de um resultado fora de ordem.", True)
item("R5 - Demonstrar dependência instável por ambiente", "SCANNER_LATENCY_MS e SCANNER_FAIL_RATE por variável de ambiente. SCANNER_LATENCY_JITTER_MS sorteia o tempo de análise (padrão 2 s ± 1,5 s). Modo MiniStack inicia com eicar e troca em execução com scripts/demo/set_env.py (F1).", True)
item("R6 - Demonstrar reconexão no modo escolhido", "F6 no MiniStack: broker fora da rede por 30 s, consumidores reconectaram sozinhos e o outbox drenou, sem reiniciar aplicativos. Chamadas AWS em Go têm prazo de resposta para não pendurar em conexão morta.", True)
text("Fontes: documento original; saga.go, repository.go do importer, Messaging.cs, postgres.go, engines.go e adapters de broker. Histórico: testes das etapas anteriores desta conversa; não substitui evidência versionada.", "small")

page("07 / Falhas obrigatórias F1-F8", "Deixar cada caixa marcada somente após repetir o cenário no ambiente da defesa e guardar logs, correlationId, estado SQL/objetos e resultado esperado. O professor pode escolher qualquer cenário e pedir uma falha surpresa.")
item("F1 - Compensação com 100% de falhas", "scripts/demo/f1_compensation.py. Validado no local e no MiniStack: REJECTED/SCAN_ERROR, objeto removido do S3, cota reservada e devolvida, dono notificado e linha do tempo da saga no RDS.", True)
item("F2 - Matar consumidor no meio do trabalho", "scripts/demo/f2_kill_consumer.py. Validado: docker kill na tarefa que iniciou o scan; a mensagem reapareceu após a visibilidade (10 s), outra réplica analisou e houve uma única transição para IN_REVIEW.", True)
item("F3 - Republicar o mesmo messageId cinco vezes", "scripts/demo/f3_duplicates.py. Validado via RabbitMQ e via SNS: uma notificação, uma linha no inbox e quatro logs de duplicata ignorada.", True)
item("F4 - Mensagem venenosa", "scripts/demo/f4_poison.py. Validado: attempt=1..4 em cerca de 10 s, chegada às DLQs notification-events-dlq e quota-events-dlq e processamento normal de uma mensagem válida posterior.", True)
item("F5 - Corrida de 100 requisições para 10 vagas", "scripts/demo/f5_concurrency.py. Validado: exatamente 10 reservas e 90 REJECTED_QUOTA.", True)
item("F6 - Broker indisponível por 30 segundos", "scripts/demo/f6_broker_down.py. MiniStack: o emulador sai da rede; local: docker compose -f docker-compose.local.yml stop rabbitmq; aplicativos e RDS continuam. Validado: revisão aceita na queda, VideoRejected no outbox, drenagem na volta, cota devolvida e dono notificado. Parar o contêiner do MiniStack remove as tarefas ECS e o RDS (queda da região inteira); a recuperação com o mesmo compose up foi validada com os dados intactos.", True)
item("F7 - Resposta após expiração", "scripts/demo/f7_late_response.py. Validado: timeout de 3 s com o scanner congelado (docker pause); REJECTED/SCAN_TIMEOUT com compensação e resultado tardio descartado pela guarda de estado.", True)
item("F8 - Réplicas dividindo carga", "scripts/demo/f8_scale.py. Nos dois modos o scanner sobe para 3 réplicas, que dividem 9 scans, e volta a 2. Nenhum efeito duplicado no banco.", True)
section("Evidências mínimas por cenário")
item("Registrar procedimento, horário, IDs e estado antes/depois", "Capturar logs dos serviços, filas/DLQs, contagem de linhas e objetos. Guardar os resultados com o roteiro de demonstração.")
item("Ensaiar a previsão da falha surpresa", "Explicar previamente o que acontece se video, quota, scanner ou notification cair e qual mecanismo recupera o fluxo.")

page("08 / Pendências, bônus e evidências", "Priorizar requisitos obrigatórios antes dos bônus. Datas constam do documento: defesa em 25/11/2026 e código em Git público em 02/12/2026.")
section("Obrigatório: ajustes e conferências restantes")
item("Subir o modo MiniStack com um único docker compose up", "docker compose up --build: serviços de imagem constroem as seis imagens e o provision só roda depois deles. Validado em instalação limpa.", True)
item("Parametrizar completamente o provisionamento", "Perfil do scanner e timeout da saga vêm do compose e mudam em execução (scripts/demo/set_env.py). REGION, CLUSTER, PREFIX, portas e rotas continuam fixos no provision.py; o scaler também fixa a fila.")
item("Fechar R1/importer", "Importer não registra messageId em inbox e pode repetir downloads concorrentes; a Idempotency-Key evita vídeo duplicado. Justificar a limitação ou adicionar claim/guarda. A F7 foi validada no MiniStack.")
item("Recriar o ambiente do zero em instalação limpa", "Validado no modo MiniStack (volumes novos, RDS, filas e tarefas criados pelo compose único). O modo RabbitMQ não foi rechecado em boot limpo.")
item("Atualizar diagrama, registro e justificativas", "README com diagrama do modo SNS/SQS + RDS + S3 + ECS e tabela de categorias de nuvem com justificativas. Falta confirmar o registro do tema com o professor e a visibilidade pública do repositório.")
text("Somente se houver migração para nuvem pública: configurar alerta de orçamento antes do primeiro deploy e destruir recursos após a apresentação. Essas ações não se aplicam ao MiniStack local.", "small")
section("Bônus opcionais: até 0,2 cada; máximo +1,0")
item("OpenTelemetry ponta a ponta", "Não implementado; correlationId em logs não equivale a tracing distribuído.")
item("IaC com Terraform, Bicep, Pulumi ou CDK", "Scripts Python/PowerShell recriam recursos, mas não comprovam o bônus de uma dessas ferramentas de IaC.")
item("Autoescala por fila", "Controlador local (2 a 6 scanners, pelo tamanho da fila SQS). Demonstrado com scripts/demo/load_test.py e monitor.py: 2 > 6 > 2.", True)
item("CQRS com modelo de leitura separado", "Não implementado; separar classes de leitura/escrita no mesmo modelo não basta. DynamoDB foi adiado por decisão do projeto.")
item("Duas versões de um evento convivendo", "Envelope possui version; ainda não há demonstração v1/v2 compatível.")

page("09 / Validações e fontes", "Registro do alcance desta revisão. As caixas marcadas abaixo se referem a verificações executadas; as falhas F1-F8 exigem evidências específicas adicionais.")
section("Concluído nesta revisão de espaçamento")
item("Verificação de espaçamento do código próprio", "scripts/check-spacing.py sem pendências; inclui PHP, Go, C#, JS, CSS, PowerShell e Python versionados, excluindo dependências e gerados.", True)
item("Go: testes com detector de corridas e go vet", "Quatro módulos: libs/go, video, scanner e importer; execução Docker após os ajustes.", True)
item("C#: testes existentes", "Seis testes aprovados no alvo dotnet-test, incluindo handlers e escopos de DI.", True)
item("PHP: estilo e testes existentes", "PSR-12 aprovado; 28 testes, 73 asserções no contêiner Composer (PHP 8.5.13). O Dockerfile da aplicação usa PHP 8.3.", True)
item("Sintaxe de scripts", "Python compilado (roteiros F1-F8 em scripts/demo); PowerShell analisado pelo parser. gofmt aplicado aos arquivos Go.", True)
section("Ensaios F1-F8 no MiniStack (22/11/2026)")
item("Bateria completa sobre o build final", "python scripts/demo/run_all.py e run_all.py: F1-F8 aprovados nos dois modos, cada um com a checagem de sobrevivência (serviços saudáveis, filas e outbox vazios, novo upload completo); test-ministack.ps1 aprovado.", True)
item("Correções encontradas pelos ensaios", "Prazo de resposta nas chamadas AWS em Go e exclusão do staging com prazo (uma conexão morta segurava a transação); devolução da mensagem SQS no desligamento; long poll curto; deploy contínuo do scanner sem zerar o service; hostname do MiniStack não fixado.", True)
section("Concluído na integração MiniStack anterior")
item("Fluxo de vídeo com Go e C# via SNS/SQS", "Upload 202, idempotência HTTP, scan, revisão/publicação, download S3, confirmação de cota e notificação.", True)
item("Parada, retomada e dados persistentes", "Retomada testada; objetos S3 preservados. Estado conferido: seis services ECS, scanner com duas tarefas e dez filas SQS incluindo DLQs.", True)
text("Teste de carga (load_test.py, 3/s por 30 s): local 90/90 aceitos, HTTP p95 39 ms; MiniStack 90/90 em revisão, HTTP p95 76 ms, pipeline p95 16 s, escala 2 > 6.", "small")
section("Fontes para atualização do checklist")
text("Requisito primário: enunciado do professor (Trabalho Final - Quarta.docx). A proposta de ideia é contexto; o documento original define os critérios de avaliação.", "small")
text("Configuração: docker-compose.yml (MiniStack), docker-compose.local.yml, docker-compose.aws.yml, infra/postgres/init.sql, infra/rabbitmq/definitions.json, infra/ministack/provision.py e scaler.py.", "small")
text("Rotas: services/web/src/config/web.php e controllers; services/video/api.go/main.go; services/importer/api.go/main.go; services/scanner/main.go; endpoints C# e HealthEndpoints.cs; assets Yii2.", "small")
text("Evidências e limitações: scripts/demo (F1-F8, run_all, set_env, monitor e load_test), scripts/test-backends.ps1, test-ministack.ps1; services/BACKEND.md; README.md; infra/ministack/README.md; contratos em contracts/.", "small")
text("Infraestrutura: https://ministack.org/docs/configuration e https://ministack.org/docs/limitations. O sucesso da emulação não comprova paridade completa com a AWS real.", "small")


def footer(canvas, document):
    canvas.saveState()
    canvas.setStrokeColor(TEAL)
    canvas.setLineWidth(1)
    canvas.line(18 * mm, 281 * mm, 192 * mm, 281 * mm)
    canvas.setFont("BodyBold", 8)
    canvas.setFillColor(GRAY)
    canvas.drawString(18 * mm, 284 * mm, "STREAMHUB / CHECKLIST DE IMPLEMENTAÇÃO E VALIDAÇÃO")
    canvas.setFont("Body", 8)
    canvas.drawString(18 * mm, 11 * mm, "22/11/2026 | Configuração local e MiniStack | FURB")
    canvas.drawRightString(192 * mm, 11 * mm, f"{document.page}")
    canvas.restoreState()


OUTPUT.parent.mkdir(parents=True, exist_ok=True)
document = SimpleDocTemplate(str(OUTPUT), pagesize=A4, rightMargin=18 * mm, leftMargin=18 * mm,
    topMargin=23 * mm, bottomMargin=19 * mm, title="StreamHub - URLs, portas e requisitos",
    author="Projeto StreamHub", subject="Checklist técnico de implementação e validação")
document.build(STORY, onFirstPage=footer, onLaterPages=footer)
print(OUTPUT)
