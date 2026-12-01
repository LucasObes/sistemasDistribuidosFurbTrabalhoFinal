<?php

declare(strict_types=1);

namespace app\assets;

use yii\web\AssetBundle;

final class VideoPageAsset extends AssetBundle
{
    public $basePath = '@webroot';
    public $baseUrl = '@web';
    public $js = ['js/components/polling.js', 'js/pages/videos.js'];
    public $depends = [AppAsset::class];
}
