# Shortlink

Сервис коротких ссылок на Go и PostgreSQL: срок действия, отключение без потери статистики, переходы по дням и источникам, выгрузка в CSV.

```sh
cp .env.example .env   # заполнить API_KEY (от 32 символов) и POSTGRES_PASSWORD
docker compose up --build
```

API доступен на http://localhost:8082, примеры запросов — в `api/requests.http`.
