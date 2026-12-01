<?php

use app\helpers\VideoStatus;
use yii\helpers\Html;

?>

<?php if (!$available) : ?>
    <tr><td colspan="4">Serviço de vídeo indisponível no momento.</td></tr>
<?php elseif ($videos === []) : ?>
    <tr><td colspan="4">Nenhum vídeo ainda.</td></tr>
<?php else : ?>
    <?php foreach ($videos as $video) : ?>
        <tr>
            <td><?= Html::encode($video['title']) ?></td>
            <td><?= VideoStatus::badge($video) ?></td>
            <td><?= Yii::$app->formatter->asDatetime($video['createdAt'], 'php:d/m H:i:s') ?></td>
            <td>

                <?php if ($video['status'] === VideoStatus::PUBLISHED) : ?>
                    <?= Html::a('Assistir', ['/video/stream', 'id' => $video['id']]) ?>
                <?php endif; ?>

            </td>
        </tr>
    <?php endforeach; ?>
<?php endif; ?>
