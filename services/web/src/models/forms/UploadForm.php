<?php

declare(strict_types=1);

namespace app\models\forms;

use yii\base\Model;

final class UploadForm extends Model
{
    public $title = '';
    public $file;

    public function rules(): array
    {
        return [
            ['title', 'trim'],
            ['title', 'required'],
            ['title', 'string', 'max' => 255],
            ['file', 'file', 'skipOnEmpty' => false, 'maxSize' => 512 * 1024 * 1024],
        ];
    }

    public function attributeLabels(): array
    {
        return ['title' => 'Título', 'file' => 'Vídeo'];
    }
}
