# Учебный трекер

Вход через Google и GitHub, добавление учебных задач и просмотр личного списка. Задачи хранятся в Firebase Realtime Database по пути `tasks/<uid>`. У каждой есть название, предмет, время создания и необязательный дедлайн. Правила разрешают пользователю читать свой список и добавлять в него задачи.

## Подключение Firebase

1. Создай проект в [Firebase Console](https://console.firebase.google.com/) и зарегистрируй веб-приложение через значок **Web**. Перенеси поля из `firebaseConfig` в файл `firebase-config.js`, сохранив `export`.
2. В **Realtime Database** создай базу в режиме **Locked mode**. Скопируй URL базы в поле `databaseURL`. Открой вкладку **Rules**, вставь содержимое `database.rules.json` и нажми **Publish**. Используй отдельную базу для трекера, поскольку публикация меняет правила всей базы.
3. В **Authentication → Sign-in method** включи Google. Для GitHub [создай OAuth App](https://github.com/settings/developers). В **Authorization callback URL** вставь адрес, который показывает Firebase в настройках провайдера GitHub, обычно `https://<project-id>.firebaseapp.com/__/auth/handler`. Скопируй **Client ID** и **Client Secret** в настройки провайдера GitHub в Firebase и сохрани их там. В файле сайта используются только параметры веб-приложения.
4. В **Authentication → Settings → Authorized domains** добавь `localhost` для локального запуска. Для GitHub Pages добавь домен `<username>.github.io` без пути репозитория.

[Настройка Google](https://firebase.google.com/docs/auth/web/google-signin) · [Настройка GitHub](https://firebase.google.com/docs/auth/web/github-auth) · [Настройка базы](https://firebase.google.com/docs/database/web/start)

## Запуск

Выполни команду в каталоге, где находится `index.html`.

```bash
python3 -m http.server 8000
```

Открой [локальную страницу](http://localhost:8000). Для GitHub Pages положи файлы проекта в корень репозитория и укажи эту ветку и каталог `/ (root)` в **Settings → Pages**.

Для проверки войди через Google, добавь задачу и обнови страницу. Задача должна остаться в списке. Затем выйди и проверь вход через GitHub. Чтобы проверить изоляцию списков, используй аккаунт с другим адресом электронной почты.
