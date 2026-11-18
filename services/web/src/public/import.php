<?php
// Importar do YouTube: o web só repassa o link; o importer-service baixa (yt-dlp,
// melhor qualidade) e envia o arquivo ao video-service como um upload normal.
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

$user = require_login();

if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    [$status, $body] = call_service('importer', 'POST', '/imports',
        ['url' => trim($_POST['url'] ?? ''), 'title' => trim($_POST['title'] ?? '')],
        user_headers($user));
    flash(match (true) {
        $status === 202 => 'Importação na fila! Acompanhe o andamento abaixo.',
        $status === 0 => 'Serviço de importação indisponível no momento.',
        default => 'Não foi possível importar: ' . ($body['error'] ?? "erro $status"),
    });
    redirect('/import');
}

page_start('Importar do YouTube');
?>
<article>
    <h3>Importar do YouTube</h3>
    <form method="post">
        <input name="url" type="url" placeholder="https://www.youtube.com/watch?v=..." required>
        <input name="title" placeholder="Título (opcional: usa o do YouTube)">
        <button type="submit">Importar</button>
    </form>
    <small>
        O vídeo é baixado no servidor na melhor qualidade disponível e entra no mesmo fluxo de um envio
        normal: cota → análise de vírus → revisão humana → publicado. Importe apenas conteúdo que você tem direito de publicar.
    </small>
</article>

<h3>Minhas importações</h3>
<table>
    <thead><tr><th>Link</th><th>Título</th><th>Status</th><th>Pedido em</th></tr></thead>
    <tbody id="imports"><tr><td colspan="4">Carregando...</td></tr></tbody>
</table>
<p><a href="/home">← Voltar para Meus vídeos</a></p>

<script>
async function refresh() {
    const res = await fetch('/api?action=my-imports');
    if (res.ok) document.getElementById('imports').innerHTML = (await res.json()).html;
}
refresh();
setInterval(refresh, 2000);
</script>
<?php page_end();
