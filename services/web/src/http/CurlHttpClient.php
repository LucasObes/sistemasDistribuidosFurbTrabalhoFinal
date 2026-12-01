<?php

declare(strict_types=1);

namespace app\http;

use JsonException;
use Yii;

final class CurlHttpClient implements HttpClientInterface
{
    public function request(
        string $method,
        string $url,
        ?array $body = null,
        array $headers = [],
        int $timeout = 5,
        bool $multipart = false
    ): ApiResponse {
        $handle = curl_init($url);

        try {
            $options = [
                CURLOPT_CUSTOMREQUEST => $method,
                CURLOPT_RETURNTRANSFER => true,
                CURLOPT_CONNECTTIMEOUT => 2,
                CURLOPT_TIMEOUT => $timeout,
            ];

            if ($body !== null) {
                $options[CURLOPT_POSTFIELDS] = $multipart ? $body : json_encode($body, JSON_THROW_ON_ERROR);

                if (!$multipart) {
                    $headers[] = 'Content-Type: application/json';
                }
            }

            $options[CURLOPT_HTTPHEADER] = $headers;
            curl_setopt_array($handle, $options);
            $raw = curl_exec($handle);

            if ($raw === false) {
                Yii::warning(['message' => 'Upstream request failed', 'url' => $url, 'error' => curl_error($handle)]);

                return new ApiResponse(HttpStatus::CONNECTION_ERROR);
            }

            $status = (int) curl_getinfo($handle, CURLINFO_RESPONSE_CODE);

            if ($raw === '') {
                return new ApiResponse($status);
            }

            $data = json_decode($raw, true, 512, JSON_THROW_ON_ERROR);

            if (!is_array($data)) {
                return new ApiResponse(HttpStatus::BAD_GATEWAY, ['error' => 'Resposta inválida do serviço.']);
            }

            return new ApiResponse($status, $data);
        } catch (JsonException $exception) {
            Yii::warning(['message' => 'Invalid upstream JSON', 'url' => $url, 'error' => $exception->getMessage()]);

            return new ApiResponse(HttpStatus::BAD_GATEWAY, ['error' => 'Resposta inválida do serviço.']);
        } finally {
            curl_close($handle);
        }
    }
}
