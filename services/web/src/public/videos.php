<?php
// Visão do avaliador: todos os vídeos da plataforma, de qualquer usuário e status.
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

require_reviewer();

$filter = $_GET['status'] ?? '';
if (!isset(STATUS_LABELS[$filter])) {
    $filter = '';
}
[$status, $all] = call_service('video', 'GET', '/videos');
$all = $status === 200 ? $all : [];
$counts = array_count_values(array_column($all, 'status'));
$videos = $filter ? array_filter($all, fn($v) => $v['status'] === $filter) : $all;

page_start('Todos os vídeos');
?>
<h2>Todos os vídeos</h2>
<?php if ($status !== 200): ?>
    <article>Serviço de vídeo indisponível no momento.</article>
<?php endif; ?>

<p>
    <a href="/videos" <?= $filter === '' ? 'aria-current="page"' : '' ?>>Todos (<?= count($all) ?>)</a>
    <?php foreach (STATUS_LABELS as $key => [$label]): if (empty($counts[$key])) continue; ?>
        · <a href="/videos?status=<?= $key ?>" <?= $filter === $key ? 'aria-current="page"' : '' ?>><?= e($label) ?> (<?= $counts[$key] ?>)</a>
    <?php endforeach; ?>
</p>

<div class="overflow-auto">
<table class="striped">
    <thead>
        <tr><th>Título</th><th>Dono</th><th>Enviado</th><th>Tamanho</th><th>Status</th><th>Revisor</th><th></th></tr>
    </thead>
    <tbody>
    <?php foreach ($videos as $v): ?>
        <tr>
            <td><?= e($v['title']) ?></td>
            <td><?= e($v['ownerName']) ?></td>
            <td><?= e(date('d/m H:i', strtotime($v['createdAt']))) ?></td>
            <td><?= number_format($v['sizeBytes'] / 1048576, 1, ',', '.') ?> MB</td>
            <td><?= status_badge($v) ?></td>
            <td><?= e($v['reviewedBy'] ?? '') ?></td>
            <td>
                <?php if ($v['status'] === 'PUBLISHED'): ?>
                    <a href="/stream?id=<?= e($v['id']) ?>">Assistir</a>
                <?php elseif ($v['status'] === 'IN_REVIEW'): ?>
                    <a href="/review">Revisar</a>
                <?php endif; ?>
            </td>
        </tr>
    <?php endforeach; ?>
    <?php if (!$videos): ?>
        <tr><td colspan="7">Nenhum vídeo.</td></tr>
    <?php endif; ?>
    </tbody>
</table>
</div>
<?php
page_end();
