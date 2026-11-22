<?php

declare(strict_types=1);

namespace app\http;

interface HttpClientInterface
{
    public function request(
        string $method,
        string $url,
        ?array $body = null,
        array $headers = [],
        int $timeout = 5,
        bool $multipart = false
    ): ApiResponse;
}
