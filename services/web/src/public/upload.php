<?php
// Recebe o upload do navegador e repassa ao serviço de vídeo (que devolve 202 + id).
require __DIR__ . '/../lib/bootstrap.php';

header('Content-Type: application/json');
$user = current_user();
if (!$user) {
    http_response_code(401);
    exit(json_encode(['error' => 'não autenticado']));
}

$file = $_FILES['file'] ?? null;
if (!$file || $file['error'] !== UPLOAD_ERR_OK) {
    http_response_code(400);
    exit(json_encode(['error' => 'arquivo ausente ou grande demais']));
}

[$status, $body] = call_service('video', 'POST', '/videos', [
    'title' => $_POST['title'] ?? '',
    'file' => new CURLFile($file['tmp_name'], $file['type'] ?: 'application/octet-stream', $file['name']),
], user_headers($user), timeout: 300, multipart: true);

if ($status === 0) {
    http_response_code(503);
    exit(json_encode(['error' => 'serviço de vídeo indisponível']));
}
http_response_code($status);
echo json_encode($body);
