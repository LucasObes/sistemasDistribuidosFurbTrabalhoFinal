<?php

declare(strict_types=1);

namespace app\helpers;

final class ImportStatus
{
    public const QUEUED = 'QUEUED';
    public const DOWNLOADING = 'DOWNLOADING';
    public const UPLOADING = 'UPLOADING';
    public const DONE = 'DONE';
    public const FAILED = 'FAILED';

    public static function label(array $import): string
    {
        return match ($import['status']) {
            self::QUEUED => 'Na fila',
            self::DOWNLOADING => 'Baixando ' . round($import['progress']) . '%',
            self::UPLOADING => 'Enviando para a plataforma',
            default => $import['status'],
        };
    }
}
