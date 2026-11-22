<?php

declare(strict_types=1);

namespace app\helpers;

use yii\helpers\Html;

final class VideoStatus
{
    public const PENDING_QUOTA = 'PENDING_QUOTA';
    public const SCANNING = 'SCANNING';
    public const IN_REVIEW = 'IN_REVIEW';
    public const PUBLISHED = 'PUBLISHED';
    public const REJECTED = 'REJECTED';
    public const REJECTED_QUOTA = 'REJECTED_QUOTA';

    public const LABELS = [
        self::PENDING_QUOTA => ['Verificando cota', 'secondary'],
        self::SCANNING => ['Analisando vírus', 'secondary'],
        self::IN_REVIEW => ['Aguardando revisão', 'secondary'],
        self::PUBLISHED => ['Publicado', 'ok'],
        self::REJECTED => ['Rejeitado', 'bad'],
        self::REJECTED_QUOTA => ['Cota excedida', 'bad'],
    ];

    private const REASONS = [
        'QUOTA_EXCEEDED' => 'cota excedida',
        'VIRUS_FOUND' => 'vírus encontrado',
        'SCAN_ERROR' => 'erro na análise de vírus',
        'SCAN_TIMEOUT' => 'análise de vírus expirou',
        'REVIEW_REJECTED' => 'reprovado na revisão',
    ];

    public static function badge(array $video): string
    {
        [$label, $class] = self::LABELS[$video['status']] ?? [$video['status'], ''];
        $html = Html::tag('span', Html::encode($label), ['class' => 'badge ' . $class]);

        if (!empty($video['reason'])) {
            $reason = self::REASONS[$video['reason']] ?? $video['reason'];
            $detail = empty($video['detail']) ? '' : ': ' . $video['detail'];
            $html .= ' ' . Html::tag('small', Html::encode($reason . $detail));
        }

        return $html;
    }
}
