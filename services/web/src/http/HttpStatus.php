<?php

declare(strict_types=1);

namespace app\http;

final class HttpStatus
{
    // Falha de transporte: nenhum status HTTP foi recebido.
    public const CONNECTION_ERROR = 0;

    public const OK = 200;
    public const ACCEPTED = 202;
    public const NO_CONTENT = 204;
    public const MULTIPLE_CHOICES = 300;
    public const UNAUTHORIZED = 401;
    public const FORBIDDEN = 403;
    public const CONFLICT = 409;
    public const UNPROCESSABLE_ENTITY = 422;
    public const BAD_GATEWAY = 502;
    public const SERVICE_UNAVAILABLE = 503;
}
