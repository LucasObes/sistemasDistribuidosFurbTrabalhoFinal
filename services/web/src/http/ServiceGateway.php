<?php

declare(strict_types=1);

namespace app\http;

use InvalidArgumentException;

final class ServiceGateway implements ServiceGatewayInterface
{
    public function __construct(private HttpClientInterface $http, private array $endpoints)
    {
    }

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
        if (!isset($this->endpoints[$service])) {
            throw new InvalidArgumentException('Unknown service: ' . $service);
        }

        $url = rtrim($this->endpoints[$service], '/') . '/' . ltrim($path, '/');

        if ($query !== []) {
            $url .= '?' . http_build_query($query, '', '&', PHP_QUERY_RFC3986);
        }

        return $this->http->request($method, $url, $body, $headers, $timeout, $multipart);
    }
}
