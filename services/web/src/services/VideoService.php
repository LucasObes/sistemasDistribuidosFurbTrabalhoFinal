<?php

declare(strict_types=1);

namespace app\services;

use app\http\ApiResponse;
use app\http\ServiceGatewayInterface;
use app\models\User;
use CURLFile;
use yii\web\UploadedFile;

final class VideoService
{
    public function __construct(private ServiceGatewayInterface $gateway)
    {
    }

    public function listVideos(array $filters = []): ApiResponse
    {
        return $this->gateway->request('video', 'GET', '/videos', $filters);
    }

    public function get(string $id): ApiResponse
    {
        return $this->gateway->request('video', 'GET', '/videos/' . rawurlencode($id));
    }

    public function preview(string $id): ApiResponse
    {
        return $this->gateway->request('video', 'GET', '/videos/' . rawurlencode($id) . '/preview');
    }

    public function review(string $id, bool $approved, string $reason, User $reviewer): ApiResponse
    {
        return $this->gateway->request('video', 'POST', '/videos/' . rawurlencode($id) . '/review', body: [
            'approved' => $approved,
            'reason' => $reason,
            'reviewer' => $reviewer->username,
        ], headers: $reviewer->headers());
    }

    public function upload(User $user, string $title, UploadedFile $file): ApiResponse
    {
        return $this->gateway->request('video', 'POST', '/videos', body: [
            'title' => $title,
            'file' => new CURLFile($file->tempName, $file->type ?: 'application/octet-stream', $file->name),
        ], headers: $user->headers(), timeout: 300, multipart: true);
    }
}
