<?php

declare(strict_types=1);

namespace app\support;

final class Environment
{
    public static function get(string $name, string $default = ''): string
    {
        $value = getenv($name);

        return $value === false || $value === '' ? $default : $value;
    }
}
