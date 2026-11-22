<?php

declare(strict_types=1);

namespace app\services;

use app\http\ApiResponse;
use app\http\ServiceGatewayInterface;
use app\models\User;

final class ImportService
{
    public function __construct(private ServiceGatewayInterface $gateway)
    {
    }

    public function create(User $user, string $url, string $title): ApiResponse
    {
        return $this->gateway->request('importer', 'POST', '/imports', body: [
            'url' => $url,
            'title' => $title,
        ], headers: $user->headers());
    }

    public function listImports(int $userId): ApiResponse
    {
        return $this->gateway->request('importer', 'GET', '/imports', ['ownerId' => $userId], timeout: 2);
    }
}
