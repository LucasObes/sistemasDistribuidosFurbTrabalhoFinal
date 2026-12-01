(function ($, window) {
    'use strict';

    $(function () {
        var $rows = $('#imports');
        var $error = $('#imports-error');

        window.StreamHub.createPoller({
            url: $rows.data('feed-url'),
            interval: 2000,
            onSuccess: function (data) {
                $rows.html(data.html);
                $error.prop('hidden', true);
            },
            onError: function (xhr) {
                $error.text(xhr.status === window.StreamHub.httpStatus.UNAUTHORIZED ? 'Sua sessão expirou. Entre novamente.'
                    : 'Não foi possível atualizar as importações. Tentaremos novamente.').prop('hidden', false);
            }
        });
    });
}(jQuery, window));
