<?php

declare(strict_types=1);

namespace app\services;

use app\http\HttpStatus;
use app\http\ApiResponse;
use app\http\ServiceGatewayInterface;

final class NotificationService
{
    public function __construct(private ServiceGatewayInterface $gateway)
    {
    }

    public function listNotifications(int $userId): ApiResponse
    {
        return $this->gateway->request('notification', 'GET', '/notifications', ['userId' => $userId], timeout: 2);
    }

    public function unreadCount(int $userId): int
    {
        $response = $this->listNotifications($userId);

        return $response->status === HttpStatus::OK
            ? count(array_filter($response->data ?? [], static fn (array $item): bool => !$item['read']))
            : 0;
    }

    public function markRead(int $userId): ApiResponse
    {
        return $this->gateway->request('notification', 'POST', '/notifications/read', ['userId' => $userId]);
    }

    public function following(int $userId): ApiResponse
    {
        return $this->gateway->request('notification', 'GET', '/follows', ['followerId' => $userId], timeout: 2);
    }

    public function follow(int $followerId, int $followeeId, bool $follow): ApiResponse
    {
        $data = ['followerId' => $followerId, 'followeeId' => $followeeId];

        return $follow
            ? $this->gateway->request('notification', 'POST', '/follows', body: $data)
            : $this->gateway->request('notification', 'DELETE', '/follows', $data);
    }
}
