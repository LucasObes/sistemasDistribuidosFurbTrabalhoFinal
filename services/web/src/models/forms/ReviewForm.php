<?php

declare(strict_types=1);

namespace app\models\forms;

use yii\base\Model;

final class ReviewForm extends Model
{
    public $videoId = '';
    public $decision = '';
    public $reason = '';

    public function rules(): array
    {
        return [
            [['videoId', 'decision'], 'required'],
            ['videoId', 'match', 'pattern' => '/^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i'],
            ['decision', 'in', 'range' => ['approve', 'reject']],
            ['reason', 'trim'],
            ['reason', 'string', 'max' => 2000],
            ['reason', 'required', 'when' => static fn (self $model): bool => $model->decision === 'reject'],
        ];
    }

    public function attributeLabels(): array
    {
        return ['videoId' => 'Vídeo', 'decision' => 'Decisão', 'reason' => 'Razão'];
    }
}
