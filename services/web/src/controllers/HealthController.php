<?php

declare(strict_types=1);

namespace app\controllers;

use app\http\HttpStatus;
use Throwable;
use Yii;
use yii\db\Connection;
use yii\filters\VerbFilter;
use yii\web\Controller;
use yii\web\Response;

final class HealthController extends Controller
{
    public function __construct($id, $module, private Connection $db, $config = [])
    {
        parent::__construct($id, $module, $config);
    }

    public function behaviors(): array
    {
        return ['verbs' => ['class' => VerbFilter::class, 'actions' => ['index' => ['GET']]]];
    }

    public function actionIndex(): array
    {
        Yii::$app->response->format = Response::FORMAT_JSON;

        try {
            $this->db->createCommand('SELECT 1')->queryScalar();

            return ['status' => 'ok', 'service' => 'web'];
        } catch (Throwable $exception) {
            Yii::error(['message' => 'Accounts health check failed', 'error' => $exception->getMessage()]);
            Yii::$app->response->statusCode = HttpStatus::SERVICE_UNAVAILABLE;

            return ['status' => 'unhealthy', 'service' => 'web'];
        }
    }
}
