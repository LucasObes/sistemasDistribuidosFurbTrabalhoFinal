<?php
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

$user = require_login();
[$status, $items] = call_service('notification', 'GET', '/notifications?userId=' . $user['id']);
// Marca como lidas depois de buscar, então as novas ainda aparecem destacadas nesta visita.
if ($status === 200) call_service('notification', 'POST', '/notifications/read?userId=' . $user['id']);

page_start('Notificações');
?>
<h2>Notificações</h2>
<?php if ($status !== 200): ?>
    <article>Serviço de notificações indisponível no momento.</article>
<?php elseif (!$items): ?>
    <p>Nenhuma notificação.</p>
<?php else: ?>
    <table>
        <tbody>
        <?php foreach ($items as $n): ?>
            <tr>
                <td><?= $n['read'] ? '' : '🔵' ?></td>
                <td><?= e($n['message']) ?></td>
                <td><?php if ($n['link']): ?><a href="<?= e($n['link']) ?>">Assistir</a><?php endif; ?></td>
                <td><small><?= e(date('d/m H:i', strtotime($n['createdAt']))) ?></small></td>
            </tr>
        <?php endforeach; ?>
        </tbody>
    </table>
<?php endif;
page_end();
