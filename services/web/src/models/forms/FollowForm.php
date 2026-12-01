<?php

declare(strict_types=1);

namespace app\models\forms;

use yii\base\Model;

final class FollowForm extends Model
{
    public $userId;
    public $action = '';

    public function rules(): array
    {
        return [
            [['userId', 'action'], 'required'],
            ['userId', 'integer', 'min' => 1],
            ['action', 'in', 'range' => ['follow', 'unfollow']],
        ];
    }
}
