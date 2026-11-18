<?php
// Página pública do vídeo: /stream?id=<id>. Só mostra vídeos publicados.
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

$id = $_GET['id'] ?? '';
$user = current_user();
[$status, $body] = call_service('video', 'GET', '/videos/' . rawurlencode($id));
$video = $body['video'] ?? null;

if ($user && $video && $_SERVER['REQUEST_METHOD'] === 'POST') {
    $follow = ($_POST['action'] ?? '') === 'follow';
    $path = $follow ? '/follows' : "/follows?followerId={$user['id']}&followeeId={$video['ownerId']}";
    call_service('notification', $follow ? 'POST' : 'DELETE', $path,
        $follow ? ['followerId' => $user['id'], 'followeeId' => $video['ownerId']] : null);
    redirect('/stream?id=' . rawurlencode($id));
}

$isOwner = $user && $video && $video['ownerId'] === $user['id'];
$following = false;
if ($user && $video && !$isOwner) {
    [, $ids] = call_service('notification', 'GET', '/follows?followerId=' . $user['id'], timeout: 2);
    $following = in_array($video['ownerId'], $ids ?? [], true);
}

page_start($video['title'] ?? 'Vídeo', withPlayer: true);

if ($status === 0): ?>
    <article>Serviço de vídeo indisponível no momento. Tente novamente em instantes.</article>
<?php elseif (!$video || ($video['status'] !== 'PUBLISHED' && !$isOwner)): ?>
    <article>Vídeo não encontrado ou ainda não liberado.</article>
<?php elseif ($video['status'] !== 'PUBLISHED'): ?>
    <article>
        <h3><?= e($video['title']) ?></h3>
        <p>Este vídeo ainda não está público: <?= status_badge($video) ?></p>
    </article>
<?php else: ?>
    <h2><?= e($video['title']) ?></h2>
    <video-js id="player" class="vjs-big-play-centered" controls preload="auto">
        <source src="<?= e($body['playbackUrl']) ?>"
                type="<?= e(str_starts_with($video['contentType'], 'video/') ? $video['contentType'] : 'video/mp4') ?>">
    </video-js>
    <script>videojs('player', { fluid: true });</script>
    <p>
        Enviado por <strong><?= e($video['ownerName']) ?></strong>
        <?php if ($user && !$isOwner): ?>
            <form method="post" style="display:inline">
                <input type="hidden" name="action" value="<?= $following ? 'unfollow' : 'follow' ?>">
                <button type="submit" class="<?= $following ? 'secondary' : '' ?>" style="width:auto; padding:.2rem .8rem; margin-left:1rem">
                    <?= $following ? 'Deixar de seguir' : 'Seguir' ?>
                </button>
            </form>
        <?php elseif (!$user): ?>
            · <a href="/?next=<?= e(urlencode('/stream?id=' . $id)) ?>">Entre</a> para seguir este autor.
        <?php endif; ?>
    </p>
<?php endif;
page_end();
