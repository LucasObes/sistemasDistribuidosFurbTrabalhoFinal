<?php
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

$user = require_login();

if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    $target = (int)($_POST['userId'] ?? 0);
    if (($_POST['action'] ?? '') === 'follow') {
        [$status] = call_service('notification', 'POST', '/follows', ['followerId' => $user['id'], 'followeeId' => $target]);
    } else {
        [$status] = call_service('notification', 'DELETE', "/follows?followerId={$user['id']}&followeeId=$target");
    }
    if ($status === 0) flash('Serviço de notificações indisponível, tente de novo.');
    redirect('/users');
}

$users = db()->query('SELECT id, username FROM users ORDER BY username')->fetchAll();
[$status, $following] = call_service('notification', 'GET', '/follows?followerId=' . $user['id']);
$following = $following ?? [];

page_start('Usuários');
?>
<h2>Usuários</h2>
<p>Siga alguém para receber uma notificação quando ele publicar um vídeo.</p>
<?php if ($status !== 200): ?><p><mark>Serviço de notificações indisponível.</mark></p><?php endif; ?>
<table>
    <tbody>
    <?php foreach ($users as $u): if ((int)$u['id'] === $user['id']) continue;
        $isFollowing = in_array((int)$u['id'], $following, true); ?>
        <tr>
            <td><?= e($u['username']) ?></td>
            <td style="text-align:right">
                <form method="post" style="margin:0">
                    <input type="hidden" name="userId" value="<?= (int)$u['id'] ?>">
                    <input type="hidden" name="action" value="<?= $isFollowing ? 'unfollow' : 'follow' ?>">
                    <button type="submit" class="<?= $isFollowing ? 'secondary' : '' ?>" style="width:auto; margin:0; padding:.2rem .8rem">
                        <?= $isFollowing ? 'Deixar de seguir' : 'Seguir' ?>
                    </button>
                </form>
            </td>
        </tr>
    <?php endforeach; ?>
    </tbody>
</table>
<?php page_end();
