<?php

declare(strict_types=1);

namespace app\models\forms;

use yii\base\Model;

final class ImportForm extends Model
{
    public $url = '';
    public $title = '';

    public function rules(): array
    {
        return [
            [['url', 'title'], 'trim'],
            ['url', 'required'],
            ['url', 'url', 'validSchemes' => ['http', 'https']],
            ['title', 'string', 'max' => 255],
        ];
    }

    public function attributeLabels(): array
    {
        return ['url' => 'Link do YouTube', 'title' => 'Título'];
    }
}
