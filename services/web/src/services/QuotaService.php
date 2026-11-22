<?php

declare(strict_types=1);

namespace app\services;

use app\http\ApiResponse;
use app\http\ServiceGatewayInterface;

final class QuotaService
{
    public function __construct(private ServiceGatewayInterface $gateway)
    {
    }

    public function get(int $userId): ApiResponse
    {
        return $this->gateway->request('quota', 'GET', '/quotas/' . $userId, timeout: 2);
    }
}
