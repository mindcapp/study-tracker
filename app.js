import { firebaseConfig } from "./firebase-config.js";

const element = (id) => document.getElementById(id);
const appStatus = element("app-status");
const login = element("login");
const loginStatus = element("login-status");
const account = element("account");
const tracker = element("tracker");
const form = element("task-form");
const formStatus = element("form-status");
const list = element("tasks");
const listStatus = element("list-status");
const signOutButton = element("sign-out");

function showMessage(target, message) {
  target.textContent = message;
  target.hidden = !message;
}

function renderTasks(snapshot) {
  const tasks = [];
  snapshot.forEach((child) => tasks.push(child.val()));
  tasks.sort((first, second) => second.createdAt - first.createdAt);

  list.replaceChildren(...tasks.map((task) => {
    const item = document.createElement("li");
    const title = document.createElement("strong");
    title.textContent = task.title;

    const details = document.createElement("p");
    details.textContent = task.dueDate
      ? `${task.subject} · до ${task.dueDate.split("-").reverse().join(".")}`
      : task.subject;

    item.append(title, details);
    return item;
  }));

  showMessage(listStatus, tasks.length ? "" : "Учебных задач пока нет.");
}

const signInErrors = {
  "auth/account-exists-with-different-credential": "Эта почта уже привязана к другому способу входа. Войди через него.",
  "auth/operation-not-allowed": "Этот способ входа нужно включить в Firebase Authentication.",
  "auth/unauthorized-domain": "Добавь домен сайта в список разрешённых доменов Firebase Authentication.",
  "auth/popup-blocked": "Разреши всплывающие окна для этого сайта и попробуй снова.",
  "auth/popup-closed-by-user": "Окно входа закрыто. Вход можно повторить.",
};

async function start() {
  const requiredFields = ["apiKey", "authDomain", "projectId", "appId", "databaseURL"];
  if (requiredFields.some((field) => !firebaseConfig[field]?.trim())) {
    showMessage(appStatus, "Для запуска заполни firebase-config.js. Шаги подключения описаны в README.md.");
    return;
  }

  const [firebase, authSdk, database] = await Promise.all([
    import("https://www.gstatic.com/firebasejs/13.4.0/firebase-app.js"),
    import("https://www.gstatic.com/firebasejs/13.4.0/firebase-auth.js"),
    import("https://www.gstatic.com/firebasejs/13.4.0/firebase-database.js"),
  ]);

  const app = firebase.initializeApp(firebaseConfig);
  const auth = authSdk.getAuth(app);
  const db = database.getDatabase(app);
  const providers = [
    { button: element("google"), provider: new authSdk.GoogleAuthProvider() },
    { button: element("github"), provider: new authSdk.GithubAuthProvider() },
  ];
  let stopWatching = () => {};
  let session = 0;
  let saving = false;

  for (const { button, provider } of providers) {
    button.addEventListener("click", async () => {
      for (const option of providers) option.button.disabled = true;
      showMessage(loginStatus, "");
      try {
        await authSdk.signInWithPopup(auth, provider);
      } catch (error) {
        showMessage(loginStatus, signInErrors[error.code] ?? "Не удалось войти. Попробуй ещё раз.");
      } finally {
        for (const option of providers) option.button.disabled = false;
      }
    });
  }

  signOutButton.addEventListener("click", async () => {
    signOutButton.disabled = true;
    try {
      await authSdk.signOut(auth);
    } catch {
      showMessage(appStatus, "Не удалось выйти. Попробуй ещё раз.");
    } finally {
      signOutButton.disabled = false;
    }
  });

  authSdk.onAuthStateChanged(auth, (user) => {
    stopWatching();
    session += 1;
    saving = false;
    form.reset();
    form.querySelector("button").disabled = false;
    list.replaceChildren();
    showMessage(formStatus, "");
    showMessage(listStatus, "");
    showMessage(loginStatus, "");
    showMessage(appStatus, "");
    account.hidden = !user;
    tracker.hidden = !user;
    login.hidden = Boolean(user);
    element("account-name").textContent = user ? user.displayName || user.email || "Аккаунт" : "";
    if (!user) return;

    showMessage(listStatus, "Загружаем задачи…");
    stopWatching = database.onValue(database.ref(db, `tasks/${user.uid}`), renderTasks, () => {
      showMessage(listStatus, "Не удалось загрузить задачи. Проверь правила Realtime Database.");
    });
  });

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const user = auth.currentUser;
    if (!user || saving) return;

    const fields = new FormData(form);
    const title = fields.get("title").trim();
    const subject = fields.get("subject").trim();
    const dueDate = fields.get("dueDate");
    if (!title || !subject) {
      showMessage(formStatus, "Заполни название задачи и предмет.");
      return;
    }
    if (dueDate && !/^\d{4}-\d{2}-\d{2}$/.test(dueDate)) {
      showMessage(formStatus, "Введи дату с четырёхзначным годом.");
      return;
    }

    const activeSession = session;
    const task = { title, subject, createdAt: database.serverTimestamp() };
    if (dueDate) task.dueDate = dueDate;

    saving = true;
    const submitButton = form.querySelector("button");
    submitButton.disabled = true;
    showMessage(formStatus, "Сохраняем задачу…");

    try {
      await database.push(database.ref(db, `tasks/${user.uid}`), task);
      if (activeSession === session) {
        form.reset();
        showMessage(formStatus, "Задача сохранена.");
      }
    } catch {
      if (activeSession === session) {
        showMessage(formStatus, "Не удалось сохранить задачу. Проверь подключение и правила базы.");
      }
    } finally {
      if (activeSession === session) {
        saving = false;
        submitButton.disabled = false;
      }
    }
  });
}

start().catch(() => {
  showMessage(appStatus, "Не удалось подключиться к Firebase. Проверь настройки проекта и интернет.");
});
