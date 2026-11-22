<?php

use app\helpers\ImportStatus;
use yii\helpers\Html;

?>

<?php if (!$available) : ?>
    <tr><td colspan="4">Serviço de importação indisponível no momento.</td></tr>
<?php elseif ($imports === []) : ?>
    <tr><td colspan="4">Nenhuma importação ainda.</td></tr>
<?php else : ?>
    <?php foreach ($imports as $import) : ?>
        <tr>
            <td><?= Html::a(Html::encode($import['url']), $import['url'], [
                'target' => '_blank', 'rel' => 'noopener noreferrer',
            ]) ?></td>
            <td><?= Html::encode($import['title'] ?? '—') ?></td>
            <td>

                <?php if ($import['status'] === ImportStatus::DONE) : ?>
                    <span class="badge ok">Importado</span>
                    <small><?= Html::a('ver em Meus vídeos', ['/video/index']) ?></small>
                <?php elseif ($import['status'] === ImportStatus::FAILED) : ?>
                    <span class="badge bad">Falhou</span> <small><?= Html::encode($import['error'] ?? '') ?></small>
                <?php else : ?>
                    <span class="badge"><?= Html::encode(ImportStatus::label($import)) ?></span>
                <?php endif; ?>

            </td>
            <td><?= Yii::$app->formatter->asDatetime($import['createdAt'], 'php:d/m H:i:s') ?></td>
        </tr>
    <?php endforeach; ?>
<?php endif; ?>
