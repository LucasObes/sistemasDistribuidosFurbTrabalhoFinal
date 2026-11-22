<?php

use app\assets\PlayerAsset;
use yii\helpers\Html;

PlayerAsset::register($this);
$this->title = 'Revisão';
?>
<h2>Fila de revisão</h2>

<?php if (!$available) : ?>
    <article>Serviço de vídeo indisponível no momento.</article>
<?php elseif ($videos === []) : ?>
    <p>Nenhum vídeo aguardando revisão. <?= Html::a('Atualizar', ['/video/review']) ?></p>
<?php endif; ?>

<?php foreach ($videos as $index => $video) : ?>
    <article>
        <header>
            <strong><?= Html::encode($video['title']) ?></strong> · enviado por <?= Html::encode($video['ownerName']) ?>
            · <?= Yii::$app->formatter->asDatetime($video['createdAt'], 'php:d/m H:i') ?>
        </header>

        <?php if (!empty($previews[$video['id']])) : ?>
            <?= $this->render('_player', [
                'id' => 'review-player-' . $index,
                'url' => $previews[$video['id']],
                'contentType' => $video['contentType'],
            ]) ?>
        <?php else : ?>
            <p>Prévia indisponível.</p>
        <?php endif; ?>

        <?= Html::beginForm(['/video/review'], 'post') ?>
            <?= Html::hiddenInput('videoId', $video['id']) ?>
            <?= Html::label('Razão (obrigatória para reprovar)', 'reason-' . $index) ?>
            <?= Html::textarea('reason', '', ['id' => 'reason-' . $index, 'rows' => 2, 'maxlength' => 2000]) ?>
            <div class="grid">
                <?= Html::submitButton('Aprovado', ['name' => 'decision', 'value' => 'approve']) ?>
                <?= Html::submitButton('Reprovado', [
                    'name' => 'decision', 'value' => 'reject', 'class' => 'secondary',
                ]) ?>
            </div>
        <?= Html::endForm() ?>
    </article>
<?php endforeach; ?>
