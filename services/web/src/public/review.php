<?php
// Revisão humana: só vídeos que já passaram na análise de vírus (status IN_REVIEW).
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

$user = require_reviewer();

if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    $approved = ($_POST['decision'] ?? '') === 'approve';
    $reason = trim($_POST['reason'] ?? '');
    if (!$approved && $reason === '') {
        flash('Informe a razão da reprovação.');
        redirect('/review');
    }
    [$status, $body] = call_service('video', 'POST', '/videos/' . rawurlencode($_POST['videoId'] ?? '') . '/review',
        ['approved' => $approved, 'reason' => $reason, 'reviewer' => $user['username']]);
    flash(match (true) {
        $status === 200 => $approved ? 'Vídeo aprovado e publicado.' : 'Vídeo reprovado.',
        $status === 409 => 'Este vídeo já foi revisado.',
        $status === 0 => 'Serviço de vídeo indisponível.',
        default => 'Erro: ' . ($body['error'] ?? $status),
    });
    redirect('/review');
}

[$status, $videos] = call_service('video', 'GET', '/videos?status=IN_REVIEW');

page_start('Revisão', withPlayer: true);
?>
<h2>Fila de revisão</h2>
<?php if ($status !== 200): ?>
    <article>Serviço de vídeo indisponível no momento.</article>
<?php elseif (!$videos): ?>
    <p>Nenhum vídeo aguardando revisão. <a href="/review">Atualizar</a></p>
<?php endif; ?>

<?php foreach ($videos ?? [] as $i => $v):
    [, $preview] = call_service('video', 'GET', '/videos/' . $v['id'] . '/preview'); ?>
    <article>
        <header><strong><?= e($v['title']) ?></strong> · enviado por <?= e($v['ownerName']) ?>
            · <?= e(date('d/m H:i', strtotime($v['createdAt']))) ?></header>
        <?php if (!empty($preview['url'])): ?>
            <video-js id="p<?= $i ?>" controls preload="metadata">
                <source src="<?= e($preview['url']) ?>"
                        type="<?= e(str_starts_with($v['contentType'], 'video/') ? $v['contentType'] : 'video/mp4') ?>">
            </video-js>
            <script>videojs('p<?= $i ?>', { fluid: true });</script>
        <?php else: ?>
            <p>Prévia indisponível.</p>
        <?php endif; ?>
        <form method="post">
            <input type="hidden" name="videoId" value="<?= e($v['id']) ?>">
            <textarea name="reason" placeholder="Razão (obrigatória para reprovar)" rows="2"></textarea>
            <div class="grid">
                <button type="submit" name="decision" value="approve">Aprovado</button>
                <button type="submit" name="decision" value="reject" class="secondary">Reprovado</button>
            </div>
        </form>
    </article>
<?php endforeach;
page_end();
