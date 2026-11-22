<?php

declare(strict_types=1);

namespace app\controllers;

use app\http\HttpStatus;
use app\models\forms\ImportForm;
use app\services\ImportService;
use app\services\NotificationService;
use Yii;
use yii\filters\VerbFilter;
use yii\web\Response;

final class ImportController extends BaseController
{
    public function __construct(
        $id,
        $module,
        NotificationService $notifications,
        private ImportService $imports,
        $config = []
    ) {
        parent::__construct($id, $module, $notifications, $config);
    }

    public function behaviors(): array
    {
        return array_merge(parent::behaviors(), [
            'verbs' => ['class' => VerbFilter::class, 'actions' => ['index' => ['GET', 'POST']]],
        ]);
    }

    public function actionIndex(): string|Response
    {
        $model = new ImportForm();

        if ($model->load(Yii::$app->request->post(), '') && $model->validate()) {
            $response = $this->imports->create($this->identity(), $model->url, $model->title);

            Yii::$app->session->setFlash('message', match ($response->status) {
                HttpStatus::ACCEPTED => 'Importação na fila! Acompanhe o andamento abaixo.',
                HttpStatus::CONNECTION_ERROR => 'Serviço de importação indisponível no momento.',
                default => 'Não foi possível importar: ' . ($response->data['error'] ?? 'tente novamente.'),
            });

            return $this->redirect(['/import/index']);
        }

        return $this->render('index', ['model' => $model]);
    }
}
