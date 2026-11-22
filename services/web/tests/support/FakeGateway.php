<?php

declare(strict_types=1);

namespace tests\support;

use app\http\ApiResponse;
use app\http\ServiceGatewayInterface;

final class FakeGateway implements ServiceGatewayInterface
{
    public array $responses = [];
    public array $calls = [];

    public function request(
        string $service,
        string $method,
        string $path,
        array $query = [],
        ?array $body = null,
        array $headers = [],
        int $timeout = 5,
        bool $multipart = false
    ): ApiResponse {
        $this->calls[] = compact('service', 'method', 'path', 'query', 'body', 'headers', 'timeout', 'multipart');

        return $this->responses[$method . ' ' . $service . $path] ?? new ApiResponse(200, []);
    }
}
