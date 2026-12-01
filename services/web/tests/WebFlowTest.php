<?php

declare(strict_types=1);

namespace tests;

use app\http\ApiResponse;
use app\models\forms\ReviewForm;
use PHPUnit\Framework\Attributes\DataProvider;
use Yii;
use yii\web\BadRequestHttpException;
use yii\web\ForbiddenHttpException;
use yii\web\MethodNotAllowedHttpException;
use yii\web\UnauthorizedHttpException;

final class WebFlowTest extends WebTestCase
{
    public function testLoginRendersCsrfAndLocalJquery(): void
    {
        $html = Yii::$app->runAction('auth/login');
        self::assertStringContainsString('name="_csrf"', $html);
        self::assertStringContainsString('jquery.js', $html);
        self::assertStringContainsString('css/app.css', $html);
        self::assertStringNotContainsString('<style>', $html);
    }

    public function testRegistrationCreatesAnAuthenticatedSession(): void
    {
        $this->post(['username' => 'alice', 'password' => 'secret']);
        $response = Yii::$app->runAction('auth/register');
        self::assertSame('/home', parse_url($response->headers->get('Location'), PHP_URL_PATH));
        self::assertSame('alice', Yii::$app->user->identity->username);
    }

    public function testIdentityIsRestoredFromTheSessionOnTheNextRequest(): void
    {
        $this->post(['username' => 'alice', 'password' => 'secret']);
        Yii::$app->runAction('auth/register');
        Yii::$app->set('user', [
            'class' => \yii\web\User::class,
            'identityClass' => \app\models\User::class,
            'enableAutoLogin' => false,
        ]);
        self::assertFalse(Yii::$app->user->isGuest);
        self::assertSame('alice', Yii::$app->user->identity->username);
    }

    public function testPostWithoutCsrfIsRejected(): void
    {
        $this->post(['username' => 'alice', 'password' => 'secret'], false);
        $this->expectException(BadRequestHttpException::class);
        Yii::$app->runAction('auth/register');
    }

    public function testFeedRequiresAuthentication(): void
    {
        $this->expectException(UnauthorizedHttpException::class);
        Yii::$app->runAction('feed/index', ['action' => 'my-videos']);
    }

    public function testReviewRequiresReviewerRole(): void
    {
        $this->user();
        $this->expectException(ForbiddenHttpException::class);
        Yii::$app->runAction('video/review');
    }

    public function testLogoutDoesNotAcceptGet(): void
    {
        $this->user();
        $this->expectException(MethodNotAllowedHttpException::class);
        Yii::$app->runAction('auth/logout');
    }

    public function testReviewerCanRenderPendingVideosWithoutInlineScripts(): void
    {
        $this->user(true);
        $id = '00000000-0000-4000-8000-000000000001';
        $this->gateway->responses['GET video/videos'] = new ApiResponse(200, [[
            'id' => $id, 'title' => '<script>alert(1)</script>', 'ownerName' => 'alice',
            'createdAt' => '2026-11-22T12:00:00Z', 'contentType' => 'video/mp4',
        ]]);
        $this->gateway->responses['GET video/videos/' . $id . '/preview'] = new ApiResponse(200, [
            'url' => 'http://localhost:8081/media/test.mp4',
        ]);
        $html = Yii::$app->runAction('video/review');
        self::assertStringContainsString('&lt;script&gt;alert(1)&lt;/script&gt;', $html);
        self::assertStringContainsString('data-player', $html);
        self::assertStringContainsString('js/components/player.js', $html);
        self::assertStringNotContainsString('<script>videojs', $html);
    }

    public function testFeedOnlyRequestsTheAuthenticatedUsersVideosAndEscapesTitles(): void
    {
        $user = $this->user();
        $this->gateway->responses['GET video/videos'] = new ApiResponse(200, [[
            'id' => 'video-id', 'title' => '<img src=x onerror=alert(1)>', 'status' => 'PUBLISHED',
            'createdAt' => '2026-11-22T12:00:00Z',
        ]]);
        $result = Yii::$app->runAction('feed/index', ['action' => 'my-videos']);
        self::assertStringContainsString('&lt;img', $result['html']);
        self::assertSame(['ownerId' => $user->id], $this->gateway->calls[0]['query']);
    }

    public function testRejectionRequiresReason(): void
    {
        $form = new ReviewForm();
        $form->setAttributes(['videoId' => '00000000-0000-4000-8000-000000000001', 'decision' => 'reject']);
        self::assertFalse($form->validate());
        self::assertTrue($form->hasErrors('reason'));
        $form->reason = 'Conteúdo inadequado';
        self::assertTrue($form->validate());
    }

    public function testLegacyPublicStreamAliasAndHealthRoutesArePreserved(): void
    {
        $request = Yii::$app->request;

        foreach (['page/stream' => 'video/stream', 'health.php' => 'health/index'] as $path => $route) {
            $request->setPathInfo($path);
            self::assertSame($route, Yii::$app->urlManager->parseRequest($request)[0]);
        }
    }

    public function testAllAuthenticatedPagesRenderWithUnavailableServices(): void
    {
        $this->user(true);

        foreach (['video', 'quota', 'notification', 'importer'] as $service) {
            foreach (['/videos', '/quotas/1', '/notifications', '/follows', '/imports'] as $path) {
                $this->gateway->responses['GET ' . $service . $path] = new ApiResponse(0);
            }
        }

        $routes = ['video/index', 'video/all', 'video/review', 'social/users', 'social/notifications', 'import/index'];

        foreach ($routes as $route) {
            self::assertStringContainsString('<main', Yii::$app->runAction($route));
        }
    }

    public function testPublicPlaybackDoesNotExposePendingVideo(): void
    {
        $this->gateway->responses['GET video/videos/id'] = new ApiResponse(200, [
            'video' => ['id' => 'id', 'ownerId' => 10, 'title' => 'Private title', 'status' => 'SCANNING'],
        ]);
        $html = Yii::$app->runAction('video/stream', ['id' => 'id']);
        self::assertStringNotContainsString('Private title', $html);
        self::assertStringContainsString('ainda não liberado', $html);
    }

    public function testPublishedVideoUsesPlayerAndFollowForm(): void
    {
        $this->user();
        $this->gateway->responses['GET video/videos/id'] = new ApiResponse(200, [
            'video' => ['id' => 'id', 'ownerId' => 10, 'ownerName' => 'alice', 'title' => 'Title',
                'status' => 'PUBLISHED', 'contentType' => 'video/mp4'],
            'playbackUrl' => 'http://localhost:8081/media/test.mp4',
        ]);
        $html = Yii::$app->runAction('video/stream', ['id' => 'id']);
        self::assertStringContainsString('data-player', $html);
        self::assertStringContainsString('value="follow"', $html);
    }

    public function testReviewerApprovalForwardsDecisionAndIdentity(): void
    {
        $reviewer = $this->user(true);
        $id = '00000000-0000-4000-8000-000000000001';
        $this->post(['videoId' => $id, 'decision' => 'approve']);
        Yii::$app->runAction('video/review');
        $calls = array_values(array_filter(
            $this->gateway->calls,
            static fn (array $call): bool => $call['method'] === 'POST'
        ));
        self::assertCount(1, $calls);
        self::assertSame('/videos/' . $id . '/review', $calls[0]['path']);
        self::assertTrue($calls[0]['body']['approved']);
        self::assertSame($reviewer->username, $calls[0]['body']['reviewer']);
    }

    public function testReadingNotificationsDoesNotMutateStateOnGet(): void
    {
        $this->user();
        Yii::$app->runAction('social/notifications');
        self::assertSame([], array_filter(
            $this->gateway->calls,
            static fn (array $call): bool => $call['method'] !== 'GET'
        ));
    }

    public function testHealthEndpointChecksAccountsDatabase(): void
    {
        self::assertSame(['status' => 'ok', 'service' => 'web'], Yii::$app->runAction('health/index'));
    }

    #[DataProvider('redirectTargets')]
    public function testLoginOnlyRedirectsToLocalPaths(mixed $next, string $expected): void
    {
        $user = $this->user();
        Yii::$app->user->setIdentity(null);
        Yii::$app->request->setQueryParams(['next' => $next]);
        $this->post(['username' => $user->username, 'password' => 'secret']);
        $response = Yii::$app->runAction('auth/login');
        $location = $response->headers->get('Location');
        self::assertSame($expected, parse_url($location, PHP_URL_PATH));
        self::assertSame('localhost', parse_url($location, PHP_URL_HOST));
    }

    public static function redirectTargets(): array
    {
        return [
            ['/stream?id=example', '/stream'],
            ['https://example.com', '/home'],
            ['//example.com', '/home'],
            ['/\\example.com', '/home'],
            [['invalid'], '/home'],
        ];
    }
}
