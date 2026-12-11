# Учебный трекер на Go

Вход через Google и GitHub, добавление учебных задач и просмотр личного списка. Сервер Go проверяет токен Firebase, хранит временную сессию, обрабатывает форму и читает и записывает задачи через REST API Firebase Realtime Database. База и путь `tasks/<uid>` совместимы с предыдущей версией. Окно входа открывает Firebase Web SDK.

## Запуск

Нужны Go 1.25 или новее и доступ к Firebase. В каталоге с `go.mod` запусти:

```bash
go run .
```

Открой [localhost:8000](http://localhost:8000/). Сервер слушает только локальный адрес. Если демонстрируешь проект удалённо, нужен хостинг, который запускает Go-приложения.

## Настройки Firebase

В `web/firebase-config.js` уже указан Firebase-проект трекера. Для другого проекта замени значения внутри `firebaseConfig` на настройки веб-приложения из **Project settings → Your apps → SDK setup and configuration → Config**. Внутри объекта используй JSON: двойные кавычки вокруг имён полей и строковых значений, без запятой после последнего поля. Если `databaseURL` не появился в конфиге, скопируй адрес с вкладки **Realtime Database → Data**.

- В **Authentication → Sign-in method** включи **Google** и **GitHub**. Для GitHub укажи Client ID и Client Secret своего GitHub OAuth App в Firebase Console. В качестве callback URL в GitHub используй адрес из настроек провайдера.
- В **Authentication → Settings → Authorized domains** добавь `localhost`.
- В **Realtime Database → Rules** опубликуй содержимое `database.rules.json`. Оно даёт пользователю доступ к своему списку. Если правила уже опубликованы для этого проекта, этот шаг можно пропустить.

OAuth Client Secret хранится в Firebase Console. Скрипту нужны только параметры веб-приложения.

## Проверка

Войди через один из провайдеров, добавь задачу и обнови страницу. Она должна остаться в списке. Затем выйди и проверь второй способ входа. При двух аккаунтах с разными адресами можно проверить, что списки разделены.

Сессия на сервере хранится до 55 минут или до перезапуска Go-приложения. После окончания сессии войди снова. Открытый список обновляется примерно раз в десять секунд.

[Google](https://firebase.google.com/docs/auth/web/google-signin) · [GitHub](https://firebase.google.com/docs/auth/web/github-auth) · [Realtime Database](https://firebase.google.com/docs/database/rest/auth)
