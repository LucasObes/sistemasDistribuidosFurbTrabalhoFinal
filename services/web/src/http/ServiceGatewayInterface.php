<?php

declare(strict_types=1);

namespace app\http;

interface ServiceGatewayInterface
{
    public function request(
        string $service,
        string $method,
        string $path,
        array $query = [],
        ?array $body = null,
        array $headers = [],
        int $timeout = 5,
        bool $multipart = false
    ): ApiResponse;
}
