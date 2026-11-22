<?php

use yii\helpers\Html;

$this->title = 'Não foi possível concluir';
?>
<article>
    <h2><?= Html::encode($this->title) ?></h2>
    <p><?= Html::encode($message) ?></p>
    <?= Html::a('Voltar ao início', ['/auth/login']) ?>
</article>
