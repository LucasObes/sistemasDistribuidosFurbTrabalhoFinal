<?php

use yii\helpers\Html;

$this->title = 'Notificações';
?>
<h2>Notificações</h2>

<?php if (!$available) : ?>
    <article>Serviço de notificações indisponível no momento.</article>
<?php elseif ($items === []) : ?>
    <p>Nenhuma notificação.</p>
<?php else : ?>
    <?= Html::beginForm(['/social/notifications'], 'post') ?>
        <?= Html::submitButton('Marcar todas como lidas', ['class' => 'secondary compact-button']) ?>
    <?= Html::endForm() ?>
    <div class="overflow-auto">
        <table>
            <tbody>

            <?php foreach ($items as $item) : ?>
                <tr>
                    <td><?= $item['read'] ? '' : '<span aria-label="Não lida">🔵</span>' ?></td>
                    <td><?= Html::encode($item['message']) ?></td>
                    <td>

                        <?php if (!empty($item['link'])) : ?>
                            <?= Html::a('Assistir', $item['link']) ?>
                        <?php endif; ?>

                    </td>
                    <td><small><?= Yii::$app->formatter->asDatetime($item['createdAt'], 'php:d/m H:i') ?></small></td>
                </tr>
            <?php endforeach; ?>

            </tbody>
        </table>
    </div>
<?php endif; ?>
