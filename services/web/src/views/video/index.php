<?php

use app\assets\VideoPageAsset;
use yii\helpers\Html;
use yii\helpers\Url;

VideoPageAsset::register($this);
$this->title = 'Meus vídeos';
?>
<article>
    <h3>Enviar vídeo</h3>
    <?= Html::beginForm(['/video/upload'], 'post', ['id' => 'upload-form', 'enctype' => 'multipart/form-data']) ?>
        <?= Html::label('Título', 'upload-title') ?>
        <?= Html::textInput('title', '', ['id' => 'upload-title', 'required' => true, 'maxlength' => 255]) ?>
        <?= Html::label('Vídeo', 'upload-file') ?>
        <?= Html::fileInput('file', null, [
            'id' => 'upload-file', 'accept' => 'video/*', 'required' => true,
        ]) ?>
        <progress
            id="upload-progress" value="0" max="100" aria-label="Progresso do envio" hidden
        ></progress>
        <?= Html::submitButton('Enviar', ['id' => 'upload-button']) ?>
        <small id="upload-message" role="status" aria-live="polite"></small>
    <?= Html::endForm() ?>
    <small>
        Cota:
        <span id="quota">
            <?= $quota ? Html::encode("{$quota['used']} / {$quota['limit']}") : 'indisponível' ?>
        </span>
        vídeos. Depois do envio o vídeo fica em quarentena:
        verificação de cota → análise de vírus → revisão humana → publicado.
    </small>
    <p><?= Html::a('▶ Importar do YouTube pelo link', ['/import/index']) ?></p>
</article>
<h3>Meus vídeos</h3>
<p id="videos-error" class="form-errors" role="status" hidden></p>
<div class="overflow-auto">
    <table>
        <thead><tr><th>Título</th><th>Status</th><th>Enviado em</th><th></th></tr></thead>
        <tbody id="videos" data-feed-url="<?= Html::encode(Url::to(['/feed/index', 'action' => 'my-videos'])) ?>">
            <tr><td colspan="4">Carregando...</td></tr>
        </tbody>
    </table>
</div>
