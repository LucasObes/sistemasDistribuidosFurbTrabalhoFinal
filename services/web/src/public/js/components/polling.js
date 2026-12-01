(function ($, window, document) {
    'use strict';

    window.StreamHub = window.StreamHub || {};

    // Agenda a próxima consulta após a atual terminar, evitando requisições sobrepostas.
    window.StreamHub.createPoller = function (options) {
        var timer = null;
        var request = null;
        var stopped = false;

        function schedule() {
            if (!stopped) {
                timer = window.setTimeout(refresh, options.interval);
            }
        }

        function refresh() {
            window.clearTimeout(timer);

            if (stopped || request !== null) {
                return;
            }

            if (document.hidden) {
                schedule();
                return;
            }

            request = $.ajax({url: options.url, dataType: 'json', timeout: 15000});

            request.done(options.onSuccess);
            request.fail(function (xhr, status) {
                if (status !== 'abort') {
                    options.onError(xhr);
                }

                if (xhr.status === window.StreamHub.httpStatus.UNAUTHORIZED
                    || xhr.status === window.StreamHub.httpStatus.FORBIDDEN) {
                    stopped = true;
                }
            });

            request.always(function () {
                request = null;
                schedule();
            });
        }

        function stop() {
            stopped = true;
            window.clearTimeout(timer);

            if (request !== null) {
                request.abort();
            }
        }

        $(window).on('pagehide', stop);
        refresh();

        return {refresh: refresh, stop: stop};
    };
}(jQuery, window, document));
