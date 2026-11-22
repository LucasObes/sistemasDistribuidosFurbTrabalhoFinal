<?php

declare(strict_types=1);

namespace app\assets;

use yii\web\AssetBundle;
use yii\web\YiiAsset;

final class AppAsset extends AssetBundle
{
    public $basePath = '@webroot';
    public $baseUrl = '@web';
    public $css = [
        'https://cdn.jsdelivr.net/npm/@picocss/pico@2.1.1/css/pico.min.css',
        'css/app.css',
    ];
    public $depends = [YiiAsset::class];
    public $js = ['js/constants/http-status.js'];
}
