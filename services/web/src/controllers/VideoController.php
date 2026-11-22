<?php

declare(strict_types=1);

namespace app\controllers;

use app\helpers\VideoStatus;
use app\http\HttpStatus;
use app\models\forms\FollowForm;
use app\models\forms\ReviewForm;
use app\models\forms\UploadForm;
use app\services\NotificationService;
use app\services\QuotaService;
use app\services\VideoService;
use Yii;
use yii\filters\VerbFilter;
use yii\web\Response;
use yii\web\UploadedFile;

final class VideoController extends BaseController
{
    public function __construct(
        $id,
        $module,
        private NotificationService $notifications,
        private VideoService $videos,
        private QuotaService $quotas,
        $config = []
    ) {
        parent::__construct($id, $module, $notifications, $config);
    }

    public function behaviors(): array
    {
        return array_merge(parent::behaviors(), [
            'verbs' => ['class' => VerbFilter::class, 'actions' => [
                'index' => ['GET'],
                'upload' => ['POST'],
                'review' => ['GET', 'POST'],
                'all' => ['GET'],
                'stream' => ['GET', 'POST'],
            ]],
        ]);
    }

    public function actionIndex(): string
    {
        $quota = $this->quotas->get($this->identity()->id);

        return $this->render('index', ['quota' => $quota->isSuccessful() ? $quota->data : null]);
    }

    public function actionUpload(): array
    {
        $model = new UploadForm();
        $model->load(Yii::$app->request->post(), '');
        $model->file = UploadedFile::getInstanceByName('file');

        if (!$model->validate()) {
            Yii::$app->response->statusCode = HttpStatus::UNPROCESSABLE_ENTITY;

            return ['error' => implode(' ', $model->getFirstErrors())];
        }

        $user = $this->identity();
        // Libera o bloqueio da sessão antes de encaminhar arquivos grandes.
        Yii::$app->session->close();
        $response = $this->videos->upload($user, $model->title, $model->file);
        Yii::$app->response->statusCode = $response->status ?: HttpStatus::SERVICE_UNAVAILABLE;

        return $response->data ?? ['error' => 'Serviço de vídeo indisponível.'];
    }

    public function actionReview(): string|Response
    {
        if (Yii::$app->request->isPost) {
            $model = new ReviewForm();
            $model->load(Yii::$app->request->post(), '');

            if (!$model->validate()) {
                Yii::$app->session->setFlash('message', implode(' ', $model->getFirstErrors()));

                return $this->redirect(['/video/review']);
            }

            $approved = $model->decision === 'approve';
            $response = $this->videos->review($model->videoId, $approved, $model->reason, $this->identity());

            Yii::$app->session->setFlash('message', match ($response->status) {
                HttpStatus::OK => $approved ? 'Vídeo aprovado e publicado.' : 'Vídeo reprovado.',
                HttpStatus::CONFLICT => 'Este vídeo já foi revisado.',
                HttpStatus::CONNECTION_ERROR => 'Serviço de vídeo indisponível.',
                default => 'Não foi possível revisar o vídeo.',
            });

            return $this->redirect(['/video/review']);
        }

        $response = $this->videos->listVideos(['status' => VideoStatus::IN_REVIEW]);
        $videos = $response->status === HttpStatus::OK ? ($response->data ?? []) : [];
        $previews = [];

        foreach ($videos as $video) {
            $preview = $this->videos->preview($video['id']);
            $previews[$video['id']] = $preview->isSuccessful() ? ($preview->data['url'] ?? null) : null;
        }

        return $this->render('review', ['available' => $response->status === HttpStatus::OK,
            'videos' => $videos, 'previews' => $previews]);
    }

    public function actionAll(): string
    {
        $filter = Yii::$app->request->get('status', '');

        if (!is_string($filter) || !isset(VideoStatus::LABELS[$filter])) {
            $filter = '';
        }

        $response = $this->videos->listVideos();
        $all = $response->status === HttpStatus::OK ? ($response->data ?? []) : [];
        $videos = $filter === '' ? $all : array_filter($all, static fn (array $v): bool => $v['status'] === $filter);

        return $this->render('all', [
            'available' => $response->status === HttpStatus::OK,
            'videos' => $videos,
            'counts' => array_count_values(array_column($all, 'status')),
            'total' => count($all),
            'filter' => $filter,
        ]);
    }

    public function actionStream(string $id = ''): string|Response
    {
        $response = $this->videos->get($id);
        $video = $response->status === HttpStatus::OK ? ($response->data['video'] ?? null) : null;
        $user = Yii::$app->user->isGuest ? null : $this->identity();
        $isOwner = $user !== null && $video !== null && (int) $video['ownerId'] === $user->id;
        $visible = $video !== null && ($video['status'] === VideoStatus::PUBLISHED || $isOwner);

        if (Yii::$app->request->isPost) {
            if ($user === null) {
                Yii::$app->user->loginRequired();
            } elseif ($visible && !$isOwner) {
                $form = new FollowForm();
                $form->load(Yii::$app->request->post(), '');
                $form->userId = (int) $video['ownerId'];

                if ($form->validate()) {
                    $result = $this->notifications->follow($user->id, $form->userId, $form->action === 'follow');

                    if (!$result->isSuccessful()) {
                        Yii::$app->session->setFlash('message', 'Não foi possível atualizar o acompanhamento.');
                    }
                }
            }

            return $this->redirect(['/video/stream', 'id' => $id]);
        }

        $following = false;

        if ($user !== null && $visible && !$isOwner) {
            $result = $this->notifications->following($user->id);
            $following = in_array((int) $video['ownerId'], array_map('intval', $result->data ?? []), true);
        }

        return $this->render('stream', [
            'available' => $response->status !== HttpStatus::CONNECTION_ERROR,
            'video' => $visible ? $video : null,
            'playbackUrl' => $response->data['playbackUrl'] ?? '',
            'isOwner' => $isOwner,
            'following' => $following,
        ]);
    }

    protected function accessRules(): array
    {
        return [
            ['allow' => true, 'actions' => ['stream']],
            ['allow' => true, 'actions' => ['review', 'all'], 'roles' => ['@'],
                'matchCallback' => fn (): bool => $this->identity()->isReviewer],
            ['allow' => true, 'actions' => ['index', 'upload'], 'roles' => ['@']],
        ];
    }
}
