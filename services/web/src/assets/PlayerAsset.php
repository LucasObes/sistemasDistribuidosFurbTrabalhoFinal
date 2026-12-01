<?php

declare(strict_types=1);

namespace app\assets;

use yii\web\AssetBundle;

final class PlayerAsset extends AssetBundle
{
    public $basePath = '@webroot';
    public $baseUrl = '@web';
    public $css = ['https://vjs.zencdn.net/8.10.0/video-js.css'];
    public $js = ['https://vjs.zencdn.net/8.10.0/video.min.js', 'js/components/player.js'];
    public $depends = [AppAsset::class];
}
