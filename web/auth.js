import { firebaseConfig } from "./firebase-config.js";

const google = document.getElementById("google");
const github = document.getElementById("github");
const loginStatus = document.getElementById("login-status");
const taskList = document.getElementById("task-list");

const signInErrors = {
  "auth/account-exists-with-different-credential": "Эта почта уже привязана к другому способу входа. Войди через него.",
  "auth/operation-not-allowed": "Включи этот способ входа в Firebase Authentication.",
  "auth/unauthorized-domain": "Добавь домен сайта в Authorized domains в Firebase Authentication.",
  "auth/popup-blocked": "Разреши всплывающие окна для сайта и попробуй снова.",
  "auth/popup-closed-by-user": "Окно входа закрыто. Вход можно повторить.",
};

async function enableLogin() {
  const [{ initializeApp }, sdk] = await Promise.all([
    import("https://www.gstatic.com/firebasejs/13.5.0/firebase-app.js"),
    import("https://www.gstatic.com/firebasejs/13.5.0/firebase-auth.js"),
  ]);
  const auth = sdk.initializeAuth(initializeApp(firebaseConfig), {
    persistence: sdk.inMemoryPersistence,
    popupRedirectResolver: sdk.browserPopupRedirectResolver,
  });
  const providers = [
    [google, new sdk.GoogleAuthProvider()],
    [github, new sdk.GithubAuthProvider()],
  ];

  for (const [button, provider] of providers) {
    button.disabled = false;
    button.addEventListener("click", async () => {
      google.disabled = github.disabled = true;
      loginStatus.textContent = "";
      try {
        const { user } = await sdk.signInWithPopup(auth, provider);
        const response = await fetch("/session", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ idToken: await user.getIdToken(true) }),
        });
        if (!response.ok) {
          loginStatus.textContent = await response.text();
          return;
        }
        window.location.replace("/");
      } catch (error) {
        loginStatus.textContent = signInErrors[error.code] ?? "Не удалось войти. Попробуй ещё раз.";
      } finally {
        google.disabled = github.disabled = false;
      }
    });
  }
  loginStatus.textContent = "";
}

async function refreshTasks() {
  try {
    if (!document.hidden) {
      const response = await fetch("/tasks/list", { cache: "no-store" });
      if (response.status === 401) {
        window.location.replace("/");
        return;
      }
      if (response.ok) {
        taskList.innerHTML = await response.text();
      }
    }
  } catch {
    // При временном сетевом сбое оставляем список на экране.
  }
  window.setTimeout(refreshTasks, 10000);
}

if (loginStatus) {
  enableLogin().catch(() => {
    loginStatus.textContent = "Не удалось загрузить Firebase. Проверь интернет и обнови страницу.";
  });
}

if (taskList) {
  window.setTimeout(refreshTasks, 10000);
}
