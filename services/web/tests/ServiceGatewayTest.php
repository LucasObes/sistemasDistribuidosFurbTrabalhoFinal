<?php

declare(strict_types=1);

namespace tests;

use app\http\ApiResponse;
use app\http\HttpClientInterface;
use app\http\ServiceGateway;
use app\http\ServiceGatewayInterface;
use app\services\NotificationService;
use app\services\VideoService;
use InvalidArgumentException;
use Yii;
use yii\web\UploadedFile;

final class ServiceGatewayTest extends WebTestCase
{
    public function testGatewayEncodesQueryAndResolvesItsTransportThroughContainer(): void
    {
        $http = $this->createMock(HttpClientInterface::class);
        $http->expects(self::once())->method('request')->with(
            'GET',
            'http://video:8081/videos?title=a%20%26%20b',
            null,
            [],
            5,
            false
        )->willReturn(new ApiResponse(200, []));
        Yii::$container->setSingleton(HttpClientInterface::class, $http);
        Yii::$container->setSingleton(ServiceGatewayInterface::class, [
            'class' => ServiceGateway::class,
            '__construct()' => ['endpoints' => ['video' => 'http://video:8081/']],
        ]);

        $gateway = Yii::$container->get(ServiceGatewayInterface::class);
        self::assertSame(200, $gateway->request('video', 'GET', '/videos', ['title' => 'a & b'])->status);
    }

    public function testUnknownServiceIsRejected(): void
    {
        $gateway = new ServiceGateway($this->createMock(HttpClientInterface::class), []);
        $this->expectException(InvalidArgumentException::class);
        $gateway->request('unknown', 'GET', '/');
    }

    public function testUploadForwardsIdentityMultipartAndTimeout(): void
    {
        $user = $this->user();
        $file = new UploadedFile(['name' => 'test.mp4', 'tempName' => __FILE__, 'type' => 'video/mp4']);
        Yii::$container->get(VideoService::class)->upload($user, 'Title', $file);
        $call = $this->gateway->calls[0];
        self::assertTrue($call['multipart']);
        self::assertSame(300, $call['timeout']);
        self::assertSame($user->headers(), $call['headers']);
        self::assertSame('test.mp4', $call['body']['file']->getPostFilename());
    }

    public function testUnfollowUsesDeleteQueryAndNoBody(): void
    {
        Yii::$container->get(NotificationService::class)->follow(1, 2, false);
        $call = $this->gateway->calls[0];
        self::assertSame('DELETE', $call['method']);
        self::assertSame(['followerId' => 1, 'followeeId' => 2], $call['query']);
        self::assertNull($call['body']);
    }
}
