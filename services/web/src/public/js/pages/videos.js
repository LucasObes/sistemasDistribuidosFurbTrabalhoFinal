(function ($, window) {
    'use strict';

    $(function () {
        var $rows = $('#videos');
        var $error = $('#videos-error');
        var $form = $('#upload-form');
        var $progress = $('#upload-progress');
        var $message = $('#upload-message');
        var $button = $('#upload-button');
        var poller = window.StreamHub.createPoller({
            url: $rows.data('feed-url'),
            interval: 3000,
            onSuccess: function (data) {
                $rows.html(data.html);
                $('#quota').text(data.quota === null ? 'indisponível' : data.quota);
                $error.prop('hidden', true);
            },
            onError: function (xhr) {
                $error.text(xhr.status === window.StreamHub.httpStatus.UNAUTHORIZED ? 'Sua sessão expirou. Entre novamente.'
                    : 'Não foi possível atualizar os vídeos. Tentaremos novamente.').prop('hidden', false);
            }
        });

        $form.on('submit', function (event) {
            event.preventDefault();

            if ($button.prop('disabled')) {
                return;
            }

            $button.prop('disabled', true);
            $progress.val(0).prop('hidden', false);
            $message.text('Enviando...');

            $.ajax({
                url: $form.attr('action'),
                method: 'POST',
                data: new FormData($form[0]),
                processData: false,
                contentType: false,
                dataType: 'json',
                timeout: 310000,
                xhr: function () {
                    var xhr = $.ajaxSettings.xhr();
                    xhr.upload.addEventListener('progress', function (progress) {
                        if (progress.lengthComputable) {
                            $progress.val(progress.loaded / progress.total * 100);
                        }
                    });

                    return xhr;
                }
            }).done(function (data, status, xhr) {
                if (xhr.status === window.StreamHub.httpStatus.ACCEPTED) {
                    $message.text('Recebido! O vídeo está em análise.');
                    $form[0].reset();
                    poller.refresh();
                } else {
                    $message.text('O serviço retornou uma resposta inesperada.');
                }
            }).fail(function (xhr) {
                var body = xhr.responseJSON || {};

                $message.text('Falha no envio: ' + (body.error || body.message || 'verifique a conexão.'));
            }).always(function () {
                $button.prop('disabled', false);
                $progress.prop('hidden', true);
            });
        });
    });
}(jQuery, window));
