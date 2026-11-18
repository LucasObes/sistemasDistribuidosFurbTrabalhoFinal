FROM php:8.3-apache

RUN apt-get update \
 && apt-get install -y --no-install-recommends libpq-dev \
 && docker-php-ext-install pdo_pgsql \
 && rm -rf /var/lib/apt/lists/* \
 && a2enmod rewrite

COPY web/apache.conf /etc/apache2/sites-available/000-default.conf
COPY web/php.ini /usr/local/etc/php/conf.d/streamhub.ini
COPY web/src/lib /var/www/lib
COPY web/src/migrate.php /var/www/migrate.php
COPY web/src/public /var/www/html

HEALTHCHECK --interval=5s --timeout=3s --retries=10 CMD curl -fs http://localhost/health.php || exit 1

# Cria a tabela de usuários (e o admin) antes de subir o Apache.
CMD ["sh", "-c", "php /var/www/migrate.php && exec apache2-foreground"]
