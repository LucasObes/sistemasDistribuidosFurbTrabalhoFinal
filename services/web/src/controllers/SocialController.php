<?php

declare(strict_types=1);

namespace app\controllers;

use app\http\HttpStatus;
use app\models\forms\FollowForm;
use app\repositories\UserRepositoryInterface;
use app\services\NotificationService;
use Yii;
use yii\filters\VerbFilter;
use yii\web\Response;

final class SocialController extends BaseController
{
    public function __construct(
        $id,
        $module,
        private NotificationService $notifications,
        private UserRepositoryInterface $users,
        $config = []
    ) {
        parent::__construct($id, $module, $notifications, $config);
    }

    public function behaviors(): array
    {
        return array_merge(parent::behaviors(), [
            'verbs' => ['class' => VerbFilter::class, 'actions' => [
                'users' => ['GET', 'POST'], 'notifications' => ['GET', 'POST'],
            ]],
        ]);
    }

    public function actionUsers(): string|Response
    {
        $user = $this->identity();

        if (Yii::$app->request->isPost) {
            $form = new FollowForm();
            $form->load(Yii::$app->request->post(), '');

            if (!$form->validate() || (int) $form->userId === $user->id) {
                Yii::$app->session->setFlash('message', 'Solicitação inválida.');
            } else {
                $response = $this->notifications->follow($user->id, (int) $form->userId, $form->action === 'follow');

                if (!$response->isSuccessful()) {
                    Yii::$app->session->setFlash('message', 'Serviço de notificações indisponível, tente de novo.');
                }
            }

            return $this->redirect(['/social/users']);
        }

        $following = $this->notifications->following($user->id);

        return $this->render('users', [
            'users' => $this->users->listUsers(),
            'following' => array_map('intval', $following->data ?? []),
            'available' => $following->status === HttpStatus::OK,
        ]);
    }

    public function actionNotifications(): string|Response
    {
        $userId = $this->identity()->id;

        if (Yii::$app->request->isPost) {
            $response = $this->notifications->markRead($userId);

            if (!$response->isSuccessful()) {
                Yii::$app->session->setFlash('message', 'Não foi possível marcar as notificações como lidas.');
            }

            return $this->redirect(['/social/notifications']);
        }

        $response = $this->notifications->listNotifications($userId);

        return $this->render('notifications', [
            'available' => $response->status === HttpStatus::OK,
            'items' => $response->status === HttpStatus::OK ? ($response->data ?? []) : [],
        ]);
    }
}
