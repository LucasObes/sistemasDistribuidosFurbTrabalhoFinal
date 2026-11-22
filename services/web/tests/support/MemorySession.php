<?php

declare(strict_types=1);

namespace tests\support;

use yii\web\Session;

final class MemorySession extends Session
{
    public function open(): void
    {
        if (!isset($_SESSION)) {
            $_SESSION = [];
        }
    }

    public function close(): void
    {
    }

    public function getIsActive(): bool
    {
        return true;
    }

    public function regenerateID($deleteOldSession = false): void
    {
    }

    public function destroy(): void
    {
        $_SESSION = [];
    }
}
