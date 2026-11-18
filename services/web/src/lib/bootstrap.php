<?php
// Funções comuns: banco de contas, sessão de login e chamadas aos serviços internos.

function env(string $key, string $default = ''): string
{
    $v = getenv($key);
    return $v === false || $v === '' ? $default : $v;
}

function db(): PDO
{
    static $pdo = null;
    if ($pdo === null) {
        $pdo = new PDO(env('ACCOUNTS_DSN', 'pgsql:host=postgres;dbname=accounts'),
            env('ACCOUNTS_USER', 'accounts'), env('ACCOUNTS_PASSWORD', 'accounts'),
            [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC]);
    }
    return $pdo;
}

// ---------- sessão ----------

function start_session(): void
{
    if (session_status() === PHP_SESSION_NONE) {
        session_start();
    }
}

/** Usuário logado (['id','username','is_reviewer']) ou null. */
function current_user(): ?array
{
    start_session();
    return $_SESSION['user'] ?? null;
}

function require_login(): array
{
    $user = current_user();
    if (!$user) {
        redirect('/?next=' . urlencode($_SERVER['REQUEST_URI'] ?? '/home'));
    }
    return $user;
}

function require_reviewer(): array
{
    $user = require_login();
    if (!$user['is_reviewer']) {
        http_response_code(403);
        exit('Acesso restrito a avaliadores.');
    }
    return $user;
}

function login(array $row): void
{
    start_session();
    session_regenerate_id(true);
    $_SESSION['user'] = [
        'id' => (int)$row['id'],
        'username' => $row['username'],
        'is_reviewer' => (bool)$row['is_reviewer'],
    ];
}

function redirect(string $to): never
{
    header('Location: ' . $to);
    exit;
}

function flash(?string $message = null): ?string
{
    start_session();
    if ($message !== null) {
        $_SESSION['flash'] = $message;
        return null;
    }
    $m = $_SESSION['flash'] ?? null;
    unset($_SESSION['flash']);
    return $m;
}

function e(?string $s): string
{
    return htmlspecialchars($s ?? '', ENT_QUOTES, 'UTF-8');
}

// ---------- serviços internos ----------

function service_url(string $service): string
{
    return match ($service) {
        'video' => env('VIDEO_API_URL', 'http://video:8081'),
        'quota' => env('QUOTA_API_URL', 'http://quota:8082'),
        'notification' => env('NOTIFICATION_API_URL', 'http://notification:8083'),
        'importer' => env('IMPORTER_API_URL', 'http://importer:8084'),
    };
}

/**
 * Chama um serviço interno. Retorna [statusHttp, corpoDecodificado].
 * status 0 = serviço fora do ar (a página continua funcionando, só sem aquele dado).
 * $body: array => JSON; array com CURLFile => multipart.
 */
function call_service(string $service, string $method, string $path, ?array $body = null,
                      array $headers = [], int $timeout = 5, bool $multipart = false): array
{
    $ch = curl_init(service_url($service) . $path);
    curl_setopt_array($ch, [
        CURLOPT_CUSTOMREQUEST => $method,
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_CONNECTTIMEOUT => 2,
        CURLOPT_TIMEOUT => $timeout,
    ]);
    if ($body !== null) {
        if ($multipart) {
            curl_setopt($ch, CURLOPT_POSTFIELDS, $body);
        } else {
            curl_setopt($ch, CURLOPT_POSTFIELDS, json_encode($body));
            $headers[] = 'Content-Type: application/json';
        }
    }
    curl_setopt($ch, CURLOPT_HTTPHEADER, $headers);
    $raw = curl_exec($ch);
    $status = $raw === false ? 0 : curl_getinfo($ch, CURLINFO_RESPONSE_CODE);
    if ($raw === false) {
        error_log("call_service $service $method $path failed: " . curl_error($ch));
    }
    curl_close($ch);
    return [$status, $raw ? json_decode($raw, true) : null];
}

function user_headers(array $user): array
{
    return ['X-User-Id: ' . $user['id'], 'X-User-Name: ' . $user['username']];
}

function unread_notifications(array $user): int
{
    [$status, $rows] = call_service('notification', 'GET', '/notifications?userId=' . $user['id'], timeout: 2);
    if ($status !== 200 || !is_array($rows)) return 0;
    return count(array_filter($rows, fn($n) => !$n['read']));
}

const STATUS_LABELS = [
    'PENDING_QUOTA' => ['Verificando cota', 'secondary'],
    'SCANNING' => ['Analisando vírus', 'secondary'],
    'IN_REVIEW' => ['Aguardando revisão', 'secondary'],
    'PUBLISHED' => ['Publicado', 'ok'],
    'REJECTED' => ['Rejeitado', 'bad'],
    'REJECTED_QUOTA' => ['Cota excedida', 'bad'],
];

const REASON_LABELS = [
    'QUOTA_EXCEEDED' => 'cota excedida',
    'VIRUS_FOUND' => 'vírus encontrado',
    'SCAN_ERROR' => 'erro na análise de vírus',
    'SCAN_TIMEOUT' => 'análise de vírus expirou',
    'REVIEW_REJECTED' => 'reprovado na revisão',
];
