(function (window) {
    'use strict';

    window.StreamHub = window.StreamHub || {};

    window.StreamHub.httpStatus = Object.freeze({
        ACCEPTED: 202,
        UNAUTHORIZED: 401,
        FORBIDDEN: 403
    });
}(window));
