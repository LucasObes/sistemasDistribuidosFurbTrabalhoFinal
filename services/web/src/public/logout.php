<?php
require __DIR__ . '/../lib/bootstrap.php';

start_session();
session_destroy();
redirect('/');
