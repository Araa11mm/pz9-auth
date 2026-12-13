# Практическое занятие №9 — регистрация, вход и bcrypt

**Студент:** Нерсисян Арам Овикович  
**Группа:** ЭФМО-01-26  
**Дисциплина:** Технологии индустриального программирования  
**Дата выполнения:** 13.12.2026

## Цель

Реализовать регистрацию и вход пользователей с PostgreSQL и GORM.
Пароли сохраняются как bcrypt-хэши. JWT в ПЗ9 не выдаётся:
это основа для следующего занятия.

## Окружение

- Windows, PowerShell, curl.exe.
- Go 1.27.2.
- PostgreSQL 15.19.
- chi v5.5.0.
- GORM v1.31.2, PostgreSQL-драйвер v1.6.3.
- golang.org/x/crypto v0.61.0, пакет bcrypt.

## Структура

```text
pz9-auth/
├── cmd/api/main.go
├── internal/core/user.go
├── internal/http/handlers/auth.go
├── internal/platform/config/config.go
├── internal/repo/postgres.go
├── internal/repo/user_repo.go
├── .env.example
├── .gitignore
├── go.mod
├── go.sum
└── README.md
```

## Подготовка базы

PostgreSQL должен быть запущен. В PowerShell:

```powershell
Get-Service -Name '*postgres*'
& "C:\Program Files\PostgreSQL\15\bin\psql.exe" -h localhost -p 5432 -U postgres -d postgres -W
```

В psql создать базу, если её ещё нет:

```sql
CREATE DATABASE pz9;
```

Вернуться в PowerShell:

```text
\q
```

При старте сервиса AutoMigrate создаёт таблицу users и уникальный индекс
idx_users_email. Таблица содержит id, email, password_hash, created_at,
updated_at. Поле PasswordHash исключено из JSON тегом `json:"-"`.
В ответы регистрации и входа включаются только id и email.

## Настройки и запуск

Приложение читает переменные окружения текущего процесса:

| Переменная | Назначение | Значение по умолчанию |
|---|---|---|
| DB_DSN | Строка подключения к PostgreSQL | Обязательна |
| BCRYPT_COST | Сложность bcrypt, целое от 10 до 14 | 12 |
| APP_ADDR | Адрес HTTP-сервера | :8080 |

.env.example содержит шаблон. Файл .env автоматически не загружается.
Пароль PostgreSQL вводится через Get-Credential и кодируется для URI:

```powershell
cd $HOME\pz9-auth
$pgCredential = Get-Credential -UserName postgres -Message "Введите пароль PostgreSQL"
$env:DB_DSN = "postgres://postgres:$([Uri]::EscapeDataString($pgCredential.GetNetworkCredential().Password))@localhost:5432/pz9?sslmode=disable"
Remove-Variable pgCredential
$env:BCRYPT_COST = "12"
$env:APP_ADDR = ":8080"
go mod tidy
go run ./cmd/api
```

Вводится пароль локального PostgreSQL. Значение DB_DSN содержит этот пароль;
его не следует включать в исходники или скриншоты.
Переменные нужно задавать в той вкладке PowerShell, где запускается сервис.

Ожидаемые сообщения:

```text
Connected to PostgreSQL
AutoMigrate completed
Bcrypt cost: 12
Listening on :8080
```

Ctrl + C завершает HTTP-сервер и закрывает пул соединений.
Запросы ниже выполнять в отдельном PowerShell.

## Регистрация и вход

Примеры используют учебные данные из задания.

Проверка сервера — HTTP 200:

```powershell
curl.exe -i http://localhost:8080/health
```

Регистрация — HTTP 201:

```powershell
'{"email":"user@example.com","password":"Secret123!"}' | curl.exe -i -X POST http://localhost:8080/auth/register -H "Content-Type: application/json" --data-binary "@-"
```

В чистой базе ответ имеет вид:

```json
{"status":"ok","user":{"id":1,"email":"user@example.com"}}
```

Повторная регистрация — HTTP 409, email_taken:

```powershell
'{"email":"user@example.com","password":"AnotherPass"}' | curl.exe -i -X POST http://localhost:8080/auth/register -H "Content-Type: application/json" --data-binary "@-"
```

Верный пароль — HTTP 200:

```powershell
'{"email":"user@example.com","password":"Secret123!"}' | curl.exe -i -X POST http://localhost:8080/auth/login -H "Content-Type: application/json" --data-binary "@-"
```

Неверный пароль и неизвестный email — одинаковые HTTP 401 и invalid_credentials:

```powershell
'{"email":"user@example.com","password":"wrong"}' | curl.exe -i -X POST http://localhost:8080/auth/login -H "Content-Type: application/json" --data-binary "@-"
'{"email":"missing@example.com","password":"Secret123!"}' | curl.exe -i -X POST http://localhost:8080/auth/login -H "Content-Type: application/json" --data-binary "@-"
```

Ответы имеют Content-Type application/json; charset=utf-8
и Cache-Control no-store. Успешный login подтверждает проверку пароля;
сессия или токен на этом этапе не создаются.

## Валидация и ошибки

- Email обрезается по краям и приводится к нижнему регистру.
- net/mail.ParseAddress проверяет формат; длина email — до 255 байт.
- При регистрации пароль должен содержать минимум 8 Unicode-символов
  и занимать максимум 72 байта. Сам пароль не обрезается и не нормализуется.
- JSON ограничен 4096 байтами; неизвестные поля и лишнее JSON-значение
  отклоняются с HTTP 400.
- 409 при регистрации означает, что email занят.
- 401 при входе означает invalid_credentials без уточнения причины.
- Сбой базы возвращает 500 db_error, а не сообщение о неверном пароле.

Проверенные примеры HTTP 400:

```powershell
'{"email":"bad-email","password":"Secret123!"}' | curl.exe -i -X POST http://localhost:8080/auth/register -H "Content-Type: application/json" --data-binary "@-"
'{"email":"second@example.com","password":"123"}' | curl.exe -i -X POST http://localhost:8080/auth/register -H "Content-Type: application/json" --data-binary "@-"
```

Ожидаемые ошибки: invalid_email и password_min_8_characters.

## Хэширование и хранение

Register вызывает bcrypt.GenerateFromPassword с выбранным cost.
Случайная соль формируется библиотекой и входит в итоговый хэш.
Login вызывает bcrypt.CompareHashAndPassword.
Для отсутствующего пользователя также выполняется сравнение со служебным
хэшем, созданным при старте, чтобы уменьшить различие времени обработки.

GORM TranslateError переводит нарушение уникального индекса в
gorm.ErrDuplicatedKey. SQL-логирование отключено, чтобы параметры запросов
с хэшами не попадали в журнал. Обработчики не журналируют тела запросов.

В psql, подключённом к базе pz9, проверить схему:

```text
\pset pager off
\d users
```

Проверить формат сохранённого хэша:

```sql
SELECT id, email,
       length(password_hash) AS hash_length,
       left(password_hash, 7) AS bcrypt_prefix
FROM users
ORDER BY id;
```

Для созданного пользователя проверены длина 60 и префикс $2a$12$.
Полный хэш в скриншот проверки не выводился.

## Проверка и сборка

```powershell
go mod tidy
go fmt ./...
go vet ./...
go build -o pz9-auth.exe ./cmd/api
```

Проверки регистрации, повторного email, правильного и неправильного входа,
неизвестного пользователя и валидации выполняются вручную через curl.exe.
Автоматические тесты в проект не включены.
Исполняемые файлы, .env и журналы исключены из Git; .env.example сохраняется.

## Типовые проблемы

- DB_DSN is required: задать переменную в текущей вкладке PowerShell.
- Ошибка подключения: проверить службу PostgreSQL, пароль, порт 5432
  и наличие базы pz9.
- Порт 8080 занят: остановить прежний Go-сервер либо перед запуском
  задать `$env:APP_ADDR = ":8081"`.
- BCRYPT_COST отклонён: использовать целое от 10 до 14.
- Команды \d и \pset не распознаются: выполнить их в psql, где строка pz9=#.

## Вывод и границы работы

Пароль хранится в виде bcrypt-хэша, а не открытой строки.
Соль делает хэши одинаковых паролей различными; cost задаёт вычислительную
сложность проверки. Для проверки используется функция библиотеки.

Это локальный учебный сервис. HTTPS и ограничение частоты попыток входа
в проекте не настроены. JWT относится к следующему ПЗ.
Теоретическая тема задания связана с лекцией 1.5 курса.

Справочные материалы:

- [Документация Go bcrypt](https://pkg.go.dev/golang.org/x/crypto/bcrypt).
- [Обработка ошибок GORM](https://gorm.io/docs/error_handling.html).
