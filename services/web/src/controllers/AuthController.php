<?php

declare(strict_types=1);

namespace app\controllers;

use app\models\forms\LoginForm;
use app\models\forms\RegisterForm;
use app\services\AccountService;
use app\services\NotificationService;
use Yii;
use yii\filters\VerbFilter;
use yii\web\ErrorAction;
use yii\web\Response;

final class AuthController extends BaseController
{
    public function __construct(
        $id,
        $module,
        NotificationService $notifications,
        private AccountService $accounts,
        $config = []
    ) {
        parent::__construct($id, $module, $notifications, $config);
    }

    public function behaviors(): array
    {
        return array_merge(parent::behaviors(), [
            'verbs' => ['class' => VerbFilter::class, 'actions' => [
                'login' => ['GET', 'POST'],
                'register' => ['GET', 'POST'],
                'logout' => ['POST'],
            ]],
        ]);
    }

    public function actions(): array
    {
        return ['error' => ['class' => ErrorAction::class]];
    }

    public function actionLogin(): string|Response
    {
        if (!Yii::$app->user->isGuest) {
            return $this->redirect(['/video/index']);
        }

        $model = new LoginForm();

        if ($model->load(Yii::$app->request->post(), '') && $model->validate()) {
            $user = $this->accounts->authenticate($model->username, $model->password);

            if ($user !== null && Yii::$app->user->login($user)) {
                $next = Yii::$app->request->get('next', '');

                if (is_string($next) && preg_match('~^/(?![/\\\\])[^\r\n\\\\]*$~', $next) === 1) {
                    return $this->redirect($next);
                }

                return $this->goBack(['/video/index']);
            }

            $model->addError('password', 'Usuário ou senha inválidos.');
        }

        return $this->render('login', ['model' => $model]);
    }

    public function actionRegister(): string|Response
    {
        if (!Yii::$app->user->isGuest) {
            return $this->redirect(['/video/index']);
        }

        $model = new RegisterForm();

        if ($model->load(Yii::$app->request->post(), '') && $model->validate()) {
            $user = $this->accounts->register($model->username, $model->password);

            if ($user !== null) {
                Yii::$app->user->login($user);
                Yii::$app->session->setFlash('message', 'Conta criada. Bem-vindo!');

                return $this->redirect(['/video/index']);
            }

            $model->addError('username', 'Esse usuário já existe.');
        }

        return $this->render('register', ['model' => $model]);
    }

    public function actionLogout(): Response
    {
        Yii::$app->user->logout();

        return $this->redirect(['/auth/login']);
    }

    protected function accessRules(): array
    {
        return [
            ['allow' => true, 'actions' => ['login', 'register', 'error']],
            ['allow' => true, 'actions' => ['logout'], 'roles' => ['@']],
        ];
    }
}
