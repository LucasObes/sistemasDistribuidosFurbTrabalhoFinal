(function ($, window) {
    'use strict';

    $(function () {
        if (typeof window.videojs !== 'function') {
            return;
        }

        $('[data-player]').each(function () {
            window.videojs(this, {fluid: true});
        });
    });
}(jQuery, window));
