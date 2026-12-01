<?php

declare(strict_types=1);

use app\models\User;
use app\support\Environment;
use yii\helpers\ArrayHelper;

$keyFile = dirname(__DIR__, 2) . '/runtime/cookie-validation-key';
$cookieKey = Environment::get('COOKIE_VALIDATION_KEY');

if ($cookieKey === '') {
    $cookieKey = is_file($keyFile) ? trim(file_get_contents($keyFile)) : '';
}

if ($cookieKey === '') {
    throw new RuntimeException('Configure COOKIE_VALIDATION_KEY ou execute php yii setup/init.');
}

return ArrayHelper::merge(require __DIR__ . '/common.php', [
    'defaultRoute' => 'auth/login',
    'bootstrap' => ['log'],
    'components' => [
        'request' => [
            'cookieValidationKey' => $cookieKey,
            'enableCsrfValidation' => true,
            'enableCsrfCookie' => false,
            'scriptFile' => dirname(__DIR__) . '/public/index.php',
            'scriptUrl' => '/index.php',
        ],
        'user' => [
            'identityClass' => User::class,
            'enableAutoLogin' => false,
            'loginUrl' => ['/auth/login'],
        ],
        'session' => [
            'name' => 'streamhub-session',
            'cookieParams' => ['httpOnly' => true, 'sameSite' => 'Lax'],
            'savePath' => '@runtime/sessions',
        ],
        'errorHandler' => ['errorAction' => 'auth/error'],
        'urlManager' => [
            'enablePrettyUrl' => true,
            'showScriptName' => false,
            'enableStrictParsing' => true,
            'rules' => [
                '' => 'auth/login',
                'register' => 'auth/register',
                'logout' => 'auth/logout',
                'home' => 'video/index',
                'upload' => 'video/upload',
                'review' => 'video/review',
                'videos' => 'video/all',
                'stream' => 'video/stream',
                'page/stream' => 'video/stream',
                'import' => 'import/index',
                'users' => 'social/users',
                'notifications' => 'social/notifications',
                'api' => 'feed/index',
                'health' => 'health/index',
                'health.php' => 'health/index',
            ],
        ],
    ],
]);
