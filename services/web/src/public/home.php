<?php
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

$user = require_login();
[, $quota] = call_service('quota', 'GET', '/quotas/' . $user['id'], timeout: 2);

page_start('Meus vídeos');
?>
<article>
    <h3>Enviar vídeo</h3>
    <form id="upload-form">
        <input name="title" placeholder="Título" required>
        <input name="file" type="file" accept="video/*" required>
        <progress id="progress" value="0" max="100" hidden></progress>
        <button type="submit" id="upload-btn">Enviar</button>
        <small id="upload-msg"></small>
    </form>
    <small>
        Cota: <span id="quota"><?= $quota ? e("{$quota['used']} / {$quota['limit']}") : 'indisponível' ?></span> vídeos.
        Depois do envio o vídeo fica em quarentena: verificação de cota → análise de vírus → revisão humana → publicado.
    </small>
    <p><a href="/import">▶ Importar do YouTube pelo link</a></p>
</article>

<h3>Meus vídeos</h3>
<table>
    <thead><tr><th>Título</th><th>Status</th><th>Enviado em</th><th></th></tr></thead>
    <tbody id="videos"><tr><td colspan="4">Carregando...</td></tr></tbody>
</table>

<script>
const form = document.getElementById('upload-form');
const progress = document.getElementById('progress');
const msg = document.getElementById('upload-msg');
const btn = document.getElementById('upload-btn');

form.addEventListener('submit', (ev) => {
    ev.preventDefault();
    const xhr = new XMLHttpRequest();
    xhr.open('POST', '/upload');
    xhr.upload.onprogress = (e) => { if (e.lengthComputable) progress.value = e.loaded / e.total * 100; };
    xhr.onload = () => {
        btn.disabled = false;
        progress.hidden = true;
        const body = JSON.parse(xhr.responseText || '{}');
        if (xhr.status === 202) {
            msg.textContent = 'Recebido! O vídeo está em análise.';
            form.reset();
            refresh();
        } else {
            msg.textContent = 'Falha no envio: ' + (body.error || xhr.status);
        }
    };
    xhr.onerror = () => { btn.disabled = false; msg.textContent = 'Falha de rede no envio.'; };
    btn.disabled = true;
    progress.hidden = false;
    progress.value = 0;
    msg.textContent = 'Enviando...';
    xhr.send(new FormData(form));
});

// Polling do status: a API responde 202 e o processamento segue em segundo plano.
async function refresh() {
    const res = await fetch('/api?action=my-videos');
    if (!res.ok) return;
    const data = await res.json();
    document.getElementById('videos').innerHTML = data.html;
    if (data.quota) document.getElementById('quota').textContent = data.quota;
}
refresh();
setInterval(refresh, 3000);
</script>
<?php page_end();
