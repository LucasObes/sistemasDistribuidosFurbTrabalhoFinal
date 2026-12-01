<?php

declare(strict_types=1);

namespace app\controllers;

use app\http\HttpStatus;
use app\services\ImportService;
use app\services\NotificationService;
use app\services\QuotaService;
use app\services\VideoService;
use yii\filters\VerbFilter;
use yii\web\NotFoundHttpException;

final class FeedController extends BaseController
{
    public $layout = false;

    public function __construct(
        $id,
        $module,
        NotificationService $notifications,
        private VideoService $videos,
        private QuotaService $quotas,
        private ImportService $imports,
        $config = []
    ) {
        parent::__construct($id, $module, $notifications, $config);
    }

    public function behaviors(): array
    {
        return array_merge(parent::behaviors(), [
            'verbs' => ['class' => VerbFilter::class, 'actions' => ['index' => ['GET']]],
        ]);
    }

    public function actionIndex(string $action = ''): array
    {
        return match ($action) {
            'my-videos' => $this->videoFeed(),
            'my-imports' => $this->importFeed(),
            default => throw new NotFoundHttpException('Ação desconhecida.'),
        };
    }

    private function videoFeed(): array
    {
        $id = $this->identity()->id;
        $response = $this->videos->listVideos(['ownerId' => $id]);
        $quota = $this->quotas->get($id);

        return [
            'html' => $this->renderPartial('/video/_rows', [
                'available' => $response->status === HttpStatus::OK,
                'videos' => $response->status === HttpStatus::OK ? ($response->data ?? []) : [],
            ]),
            'quota' => $quota->status === HttpStatus::OK && isset($quota->data['used'], $quota->data['limit'])
                ? $quota->data['used'] . ' / ' . $quota->data['limit']
                : null,
        ];
    }

    private function importFeed(): array
    {
        $response = $this->imports->listImports($this->identity()->id);

        return ['html' => $this->renderPartial('/import/_rows', [
            'available' => $response->status === HttpStatus::OK,
            'imports' => $response->status === HttpStatus::OK ? ($response->data ?? []) : [],
        ])];
    }
}
