# Приватность OCR паспорта

Распознавание выполняется только через **[RussianDocsOCR](https://github.com/protei300/RussianDocsOCR)** в отдельном контейнере `passport-ocr-russian`.

## Поток данных

Браузер → `app` → внутренняя сеть Docker → `passport-ocr-russian:8090`

Порт `8090` **не публикуется** наружу. Фото не отправляются на внешние облачные API.

## Аудит библиотеки

| Проверка | Результат |
|----------|-----------|
| HTTP-клиенты в `russian_docs_ocr/` | Не найдено |
| Отправка изображений во внешние API | Не найдено |
| Инференс | Локальные ONNX-модели в образе |

## Переменные окружения (`app`)

- `RUSSIAN_DOCS_OCR_URL` — по умолчанию `http://passport-ocr-russian:8090`
- `PASSPORT_OCR_TIMEOUT_SEC` — таймаут вызова (по умолчанию `180`)

## Запуск

```bash
docker compose up -d --build
```
