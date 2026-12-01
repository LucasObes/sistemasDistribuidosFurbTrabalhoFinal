<?php

use yii\helpers\Html;

$mime = str_starts_with($contentType, 'video/') ? $contentType : 'video/mp4';
?>
<video
    id="<?= Html::encode($id) ?>"
    class="video-js vjs-big-play-centered"
    data-player
    controls
    preload="metadata"
>
    <source src="<?= Html::encode($url) ?>" type="<?= Html::encode($mime) ?>">
    <p>Seu navegador não suporta a reprodução deste vídeo.</p>
</video>
