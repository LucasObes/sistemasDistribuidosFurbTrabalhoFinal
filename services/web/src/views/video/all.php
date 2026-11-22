<?php

use app\helpers\VideoStatus;
use yii\helpers\Html;

$this->title = 'Todos os vídeos';
?>
<h2>Todos os vídeos</h2>

<?php if (!$available) : ?>
    <article>Serviço de vídeo indisponível no momento.</article>
<?php endif; ?>

<p>
    <?= Html::a('Todos (' . $total . ')', ['/video/all'], ['aria-current' => $filter === '' ? 'page' : null]) ?>

    <?php foreach (VideoStatus::LABELS as $key => [$label]) : ?>
        <?php if (!empty($counts[$key])) : ?>
            · <?= Html::a($label . ' (' . $counts[$key] . ')', ['/video/all', 'status' => $key], [
                'aria-current' => $filter === $key ? 'page' : null,
            ]) ?>
        <?php endif; ?>
    <?php endforeach; ?>

</p>
<div class="overflow-auto">
    <table class="striped">
        <thead>
            <tr>
                <th>Título</th><th>Dono</th><th>Enviado</th><th>Tamanho</th><th>Status</th><th>Revisor</th><th></th>
            </tr>
        </thead>
        <tbody>

        <?php foreach ($videos as $video) : ?>
            <tr>
                <td><?= Html::encode($video['title']) ?></td>
                <td><?= Html::encode($video['ownerName']) ?></td>
                <td><?= Yii::$app->formatter->asDatetime($video['createdAt'], 'php:d/m H:i') ?></td>
                <td><?= number_format($video['sizeBytes'] / 1048576, 1, ',', '.') ?> MB</td>
                <td><?= VideoStatus::badge($video) ?></td>
                <td><?= Html::encode($video['reviewedBy'] ?? '') ?></td>
                <td>

                    <?php if ($video['status'] === VideoStatus::PUBLISHED) : ?>
                        <?= Html::a('Assistir', ['/video/stream', 'id' => $video['id']]) ?>
                    <?php elseif ($video['status'] === VideoStatus::IN_REVIEW) : ?>
                        <?= Html::a('Revisar', ['/video/review']) ?>
                    <?php endif; ?>

                </td>
            </tr>
        <?php endforeach; ?>

        <?php if ($videos === []) : ?>
            <tr><td colspan="7">Nenhum vídeo.</td></tr>
        <?php endif; ?>

        </tbody>
    </table>
</div>
