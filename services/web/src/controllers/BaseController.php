<?php

declare(strict_types=1);

namespace app\controllers;

use app\models\User;
use app\services\NotificationService;
use Yii;
use yii\filters\AccessControl;
use yii\web\Controller;
use yii\web\ForbiddenHttpException;
use yii\web\Response;
use yii\web\UnauthorizedHttpException;

abstract class BaseController extends Controller
{
    public function __construct($id, $module, private NotificationService $notifications, $config = [])
    {
        parent::__construct($id, $module, $config);
    }

    public function behaviors(): array
    {
        return [
            'access' => [
                'class' => AccessControl::class,
                'rules' => $this->accessRules(),
                'denyCallback' => static function (): void {
                    if (!Yii::$app->user->isGuest) {
                        throw new ForbiddenHttpException('Acesso restrito a avaliadores.');
                    }

                    if (Yii::$app->response->format === Response::FORMAT_JSON) {
                        throw new UnauthorizedHttpException('Não autenticado.');
                    }

                    Yii::$app->user->loginRequired();
                },
            ],
        ];
    }

    public function beforeAction($action): bool
    {
        if ($this->id === 'feed' || $action->id === 'upload') {
            Yii::$app->response->format = Response::FORMAT_JSON;
        }

        if (!parent::beforeAction($action)) {
            return false;
        }

        if ($this->layout !== false && Yii::$app->response->format !== Response::FORMAT_JSON) {
            $this->view->params['unreadCount'] = Yii::$app->user->isGuest
                ? 0
                : $this->notifications->unreadCount($this->identity()->id);
        }

        return true;
    }

    protected function accessRules(): array
    {
        return [['allow' => true, 'roles' => ['@']]];
    }

    protected function identity(): User
    {
        $identity = Yii::$app->user->identity;

        if (!$identity instanceof User) {
            throw new UnauthorizedHttpException('Não autenticado.');
        }

        return $identity;
    }
}
