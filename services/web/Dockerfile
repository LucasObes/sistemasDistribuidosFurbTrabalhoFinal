FROM php:8.3-apache

RUN apt-get update \
 && apt-get install -y --no-install-recommends curl unzip libpq-dev libcurl4-openssl-dev libonig-dev \
 && docker-php-ext-install pdo_pgsql curl mbstring \
 && rm -rf /var/lib/apt/lists/* \
 && a2enmod rewrite

COPY --from=composer:2 /usr/bin/composer /usr/local/bin/composer
COPY web/apache.conf /etc/apache2/sites-available/000-default.conf
COPY web/php.ini /usr/local/etc/php/conf.d/streamhub.ini
WORKDIR /var/www/app
COPY web/composer.json web/composer.lock ./
RUN composer install --no-dev --prefer-dist --no-interaction --optimize-autoloader --no-scripts
COPY web/src ./src
RUN mkdir -p runtime/sessions src/public/assets \
 && chown -R www-data:www-data runtime src/public/assets

HEALTHCHECK --interval=5s --start-period=30s --start-interval=1s --timeout=3s --retries=10 CMD curl -fs http://localhost/health || exit 1

# Cria a tabela de usuários (e o admin) antes de subir o Apache.
CMD ["sh", "-c", "php src/yii setup/init && chown -R www-data:www-data runtime && exec apache2-foreground"]
