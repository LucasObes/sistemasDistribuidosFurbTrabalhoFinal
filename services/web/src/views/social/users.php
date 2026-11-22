<?php

use yii\helpers\Html;

$this->title = 'Usuários';
?>
<h2>Usuários</h2>
<p>Siga alguém para receber uma notificação quando ele publicar um vídeo.</p>

<?php if (!$available) : ?>
    <p><mark>Serviço de notificações indisponível.</mark></p>
<?php endif; ?>

<table>
    <tbody>

    <?php foreach ($users as $user) : ?>
        <?php if ((int) $user['id'] !== Yii::$app->user->id) : ?>
            <?php $isFollowing = in_array((int) $user['id'], $following, true); ?>
            <tr>
                <td><?= Html::encode($user['username']) ?></td>
                <td class="text-right">
                    <?= Html::beginForm(['/social/users'], 'post', ['class' => 'inline-form']) ?>
                        <?= Html::hiddenInput('userId', $user['id']) ?>
                        <?= Html::hiddenInput('action', $isFollowing ? 'unfollow' : 'follow') ?>
                        <?= Html::submitButton($isFollowing ? 'Deixar de seguir' : 'Seguir', [
                            'class' => 'compact-button' . ($isFollowing ? ' secondary' : ''),
                        ]) ?>
                    <?= Html::endForm() ?>
                </td>
            </tr>
        <?php endif; ?>
    <?php endforeach; ?>

    </tbody>
</table>
