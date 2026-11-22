<?php

use app\assets\ImportPageAsset;
use yii\helpers\Html;
use yii\helpers\Url;

ImportPageAsset::register($this);
$this->title = 'Importar do YouTube';
?>
<article>
    <h3>Importar do YouTube</h3>
    <?= Html::errorSummary($model, ['class' => 'form-errors', 'header' => '', 'role' => 'alert']) ?>
    <?= Html::beginForm(['/import/index'], 'post') ?>
        <?= Html::label('Link do YouTube', 'import-url') ?>
        <?= Html::input('url', 'url', $model->url, [
            'id' => 'import-url', 'placeholder' => 'https://www.youtube.com/watch?v=...', 'required' => true,
        ]) ?>
        <?= Html::label('Título (opcional: usa o do YouTube)', 'import-title') ?>
        <?= Html::textInput('title', $model->title, ['id' => 'import-title', 'maxlength' => 255]) ?>
        <?= Html::submitButton('Importar') ?>
    <?= Html::endForm() ?>
    <small>
        O vídeo é baixado no servidor na melhor qualidade disponível e entra no mesmo fluxo de um envio
        normal: cota → análise de vírus → revisão humana → publicado.
        Importe apenas conteúdo que você tem direito de publicar.
    </small>
</article>
<h3>Minhas importações</h3>
<p id="imports-error" class="form-errors" role="status" hidden></p>
<div class="overflow-auto">
    <table>
        <thead><tr><th>Link</th><th>Título</th><th>Status</th><th>Pedido em</th></tr></thead>
        <tbody id="imports" data-feed-url="<?= Html::encode(Url::to(['/feed/index', 'action' => 'my-imports'])) ?>">
            <tr><td colspan="4">Carregando...</td></tr>
        </tbody>
    </table>
</div>
<p><?= Html::a('← Voltar para Meus vídeos', ['/video/index']) ?></p>
