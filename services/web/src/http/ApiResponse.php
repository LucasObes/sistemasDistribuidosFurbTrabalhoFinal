<?php

declare(strict_types=1);

namespace app\http;

final class ApiResponse
{
    public function __construct(public readonly int $status, public readonly ?array $data = null)
    {
    }

    public function isSuccessful(): bool
    {
        return $this->status >= HttpStatus::OK && $this->status < HttpStatus::MULTIPLE_CHOICES;
    }
}
