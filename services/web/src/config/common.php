<?php

declare(strict_types=1);

use app\http\CurlHttpClient;
use app\http\HttpClientInterface;
use app\http\ServiceGateway;
use app\http\ServiceGatewayInterface;
use app\repositories\SqlUserRepository;
use app\repositories\UserRepositoryInterface;
use app\support\Environment;
use yii\db\Connection;

return [
    'id' => 'streamhub-web',
    'basePath' => dirname(__DIR__),
    'vendorPath' => dirname(__DIR__, 2) . '/vendor',
    'runtimePath' => dirname(__DIR__, 2) . '/runtime',
    'language' => 'pt-BR',
    'timeZone' => 'America/Sao_Paulo',
    'aliases' => [
        '@bower' => '@vendor/bower-asset',
        '@npm' => '@vendor/npm-asset',
    ],
    'container' => [
        'singletons' => [
            Connection::class => [
                'class' => Connection::class,
                'dsn' => Environment::get('ACCOUNTS_DSN', 'pgsql:host=postgres;dbname=accounts'),
                'username' => Environment::get('ACCOUNTS_USER', 'accounts'),
                'password' => Environment::get('ACCOUNTS_PASSWORD', 'accounts'),
                'charset' => 'utf8',
            ],
            HttpClientInterface::class => CurlHttpClient::class,
            ServiceGatewayInterface::class => [
                'class' => ServiceGateway::class,
                '__construct()' => [
                    'endpoints' => [
                        'video' => Environment::get('VIDEO_API_URL', 'http://video:8081'),
                        'quota' => Environment::get('QUOTA_API_URL', 'http://quota:8082'),
                        'notification' => Environment::get('NOTIFICATION_API_URL', 'http://notification:8083'),
                        'importer' => Environment::get('IMPORTER_API_URL', 'http://importer:8084'),
                    ],
                ],
            ],
            UserRepositoryInterface::class => SqlUserRepository::class,
        ],
    ],
    'components' => [
        'cache' => ['class' => yii\caching\FileCache::class],
        'db' => static fn (): Connection => Yii::$container->get(Connection::class),
        'log' => [
            'targets' => [[
                'class' => yii\log\FileTarget::class,
                'levels' => ['error', 'warning'],
                'logVars' => [],
            ]],
        ],
    ],
];
