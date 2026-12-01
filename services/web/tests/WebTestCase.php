<?php

declare(strict_types=1);

namespace tests;

use app\http\ServiceGatewayInterface;
use app\models\User;
use app\repositories\UserRepositoryInterface;
use PHPUnit\Framework\TestCase;
use tests\support\FakeGateway;
use tests\support\MemorySession;
use Yii;
use yii\db\Connection;
use yii\di\Container;
use yii\helpers\FileHelper;
use yii\web\Application;

abstract class WebTestCase extends TestCase
{
    protected FakeGateway $gateway;

    protected function setUp(): void
    {
        parent::setUp();
        $_SESSION = [];
        $_SERVER['REQUEST_METHOD'] = 'GET';
        $_SERVER['SCRIPT_NAME'] = '/index.php';
        $_SERVER['REQUEST_URI'] = '/';
        putenv('COOKIE_VALIDATION_KEY=streamhub-test-key');
        Yii::$container = new Container();
        $config = require dirname(__DIR__) . '/src/config/web.php';
        $config['bootstrap'] = [];
        $config['components']['session'] = ['class' => MemorySession::class];
        $config['components']['request']['hostInfo'] = 'http://localhost';
        $config['components']['request']['baseUrl'] = '';
        $config['components']['assetManager'] = [
            'basePath' => dirname(__DIR__) . '/runtime/test-assets',
            'baseUrl' => '/assets',
        ];
        $config['container']['singletons'][Connection::class] = [
            'class' => Connection::class, 'dsn' => 'sqlite::memory:',
        ];
        $this->gateway = new FakeGateway();
        $config['container']['singletons'][ServiceGatewayInterface::class] = $this->gateway;
        FileHelper::createDirectory($config['components']['assetManager']['basePath']);
        new Application($config);
        Yii::$app->db->createCommand(<<<SQL
            CREATE TABLE users (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                username TEXT NOT NULL UNIQUE,
                password_hash TEXT NOT NULL,
                is_reviewer BOOLEAN NOT NULL DEFAULT 0
            )
            SQL)->execute();
    }

    protected function tearDown(): void
    {
        Yii::$app->db->close();
        Yii::$app->errorHandler->unregister();
        Yii::$app = null;
        Yii::$container = new Container();
        putenv('COOKIE_VALIDATION_KEY');
        parent::tearDown();
    }

    protected function user(bool $reviewer = false): User
    {
        $repository = Yii::$container->get(UserRepositoryInterface::class);
        $user = $repository->create($reviewer ? 'reviewer' : 'member', password_hash('secret', PASSWORD_DEFAULT));

        if ($reviewer) {
            Yii::$app->db->createCommand()->update('users', ['is_reviewer' => 1], ['id' => $user->id])->execute();
            $user = $repository->findById($user->id);
        }

        Yii::$app->user->setIdentity($user);

        return $user;
    }

    protected function post(array $body, bool $csrf = true): void
    {
        $_SERVER['REQUEST_METHOD'] = 'POST';

        if ($csrf) {
            $body[Yii::$app->request->csrfParam] = Yii::$app->request->getCsrfToken();
        }

        Yii::$app->request->setBodyParams($body);
    }
}
