<?php

use app\assets\PlayerAsset;
use app\helpers\VideoStatus;
use yii\helpers\Html;

PlayerAsset::register($this);
$this->title = $video['title'] ?? 'Vídeo';
?>

<?php if (!$available) : ?>
    <article>Serviço de vídeo indisponível no momento. Tente novamente em instantes.</article>
<?php elseif ($video === null) : ?>
    <article>Vídeo não encontrado ou ainda não liberado.</article>
<?php elseif ($video['status'] !== VideoStatus::PUBLISHED) : ?>
    <article>
        <h3><?= Html::encode($video['title']) ?></h3>
        <p>Este vídeo ainda não está público: <?= VideoStatus::badge($video) ?></p>
    </article>
<?php else : ?>
    <h2><?= Html::encode($video['title']) ?></h2>
    <?= $this->render('_player', ['id' => 'player', 'url' => $playbackUrl, 'contentType' => $video['contentType']]) ?>
    <div class="video-author">
        <span>Enviado por <strong><?= Html::encode($video['ownerName']) ?></strong></span>

        <?php if (!Yii::$app->user->isGuest && !$isOwner) : ?>
            <?= Html::beginForm(['/video/stream', 'id' => $video['id']], 'post', ['class' => 'inline-form']) ?>
                <?= Html::hiddenInput('action', $following ? 'unfollow' : 'follow') ?>
                <?= Html::submitButton($following ? 'Deixar de seguir' : 'Seguir', [
                    'class' => 'compact-button' . ($following ? ' secondary' : ''),
                ]) ?>
            <?= Html::endForm() ?>
        <?php elseif (Yii::$app->user->isGuest) : ?>
            <span>
                <?= Html::a('Entre', ['/auth/login', 'next' => '/stream?id=' . rawurlencode($video['id'])]) ?>
                para seguir este autor.
            </span>
        <?php endif; ?>

    </div>
<?php endif; ?>
