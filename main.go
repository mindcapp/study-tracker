package main

import (
	"cmp"
	"crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

//go:embed web/*
var site embed.FS

const (
	sessionCookie = "study_tracker_session"
	sessionTTL    = 55 * time.Minute
)

type session struct {
	user  account
	token string
}

type server struct {
	firebase      firebase
	page          *template.Template
	sessions      sync.Map
	secureCookies bool
}

type pageData struct {
	Name      string
	Tasks     []task
	ListError string
	FormError string
	NewTask   task
	JustSaved bool
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /tasks/list", s.taskList)
	mux.HandleFunc("POST /session", s.login)
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("POST /tasks", s.addTask)
	for _, name := range []string{"style.css", "auth.js", "firebase-config.js"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, site, "web/"+name)
		})
	}
	return http.NewCrossOriginProtection().Handler(mux)
}

func (s *server) endSession(r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		s.sessions.Delete(cookie.Value)
	}
}

func (s *server) currentSession(r *http.Request) (session, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return session{}, false
	}
	value, ok := s.sessions.Load(cookie.Value)
	if !ok {
		return session{}, false
	}
	return value.(session), true
}

func (s *server) setSessionCookie(w http.ResponseWriter, r *http.Request, id string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: id, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.secureCookies || r.TLS != nil, SameSite: http.SameSiteLaxMode,
	})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		IDToken string `json:"idToken"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&payload)
	if err != nil || payload.IDToken == "" {
		http.Error(w, "Не получен токен входа.", http.StatusBadRequest)
		return
	}

	user, err := s.firebase.getAccount(r.Context(), payload.IDToken)
	if err != nil {
		http.Error(w, "Firebase не подтвердил вход. Попробуй ещё раз.", http.StatusUnauthorized)
		return
	}
	id := rand.Text()
	s.endSession(r)
	s.sessions.Store(id, session{user: user, token: payload.IDToken})
	time.AfterFunc(sessionTTL, func() { s.sessions.Delete(id) })
	s.setSessionCookie(w, r, id, int(sessionTTL.Seconds()))
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	s.endSession(r)
	s.setSessionCookie(w, r, "", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *server) loadTasks(r *http.Request, current session, data *pageData) {
	var err error
	data.Tasks, err = s.firebase.tasks(r.Context(), current)
	if err != nil {
		data.ListError = "Не удалось загрузить задачи. Проверь подключение и правила Realtime Database."
	}
	slices.SortFunc(data.Tasks, func(a, b task) int {
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
}

func (s *server) render(w http.ResponseWriter, status int, view string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.page.ExecuteTemplate(w, view, data); err != nil {
		log.Print("render tracker: ", err)
	}
}

func (s *server) dashboard(w http.ResponseWriter, r *http.Request, status int, current session, data pageData) {
	data.Name = current.user.DisplayName
	if data.Name == "" {
		data.Name = current.user.Email
	}
	if data.Name == "" {
		data.Name = "Аккаунт"
	}
	s.loadTasks(r, current, &data)
	s.render(w, status, "index.html", data)
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	current, ok := s.currentSession(r)
	if !ok {
		s.render(w, http.StatusOK, "index.html", pageData{})
		return
	}
	s.dashboard(w, r, http.StatusOK, current, pageData{JustSaved: r.URL.Query().Get("saved") == "1"})
}

func (s *server) taskList(w http.ResponseWriter, r *http.Request) {
	current, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "Войди, чтобы увидеть задачи.", http.StatusUnauthorized)
		return
	}
	var data pageData
	s.loadTasks(r, current, &data)
	s.render(w, http.StatusOK, "tasks", data)
}

func (s *server) addTask(w http.ResponseWriter, r *http.Request) {
	current, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму.", http.StatusBadRequest)
		return
	}
	newTask := task{
		Title:   strings.TrimSpace(r.PostForm.Get("title")),
		Subject: strings.TrimSpace(r.PostForm.Get("subject")),
		DueDate: r.PostForm.Get("dueDate"),
	}
	message := validate(newTask)
	if message != "" {
		s.dashboard(w, r, http.StatusUnprocessableEntity, current, pageData{NewTask: newTask, FormError: message})
		return
	}
	if err := s.firebase.addTask(r.Context(), current, newTask); err != nil {
		s.dashboard(w, r, http.StatusBadGateway, current, pageData{
			NewTask:   newTask,
			FormError: "Не удалось сохранить задачу. Проверь подключение и правила базы.",
		})
		return
	}
	http.Redirect(w, r, "/?saved=1", http.StatusSeeOther)
}

func validate(t task) string {
	if t.Title == "" || t.Subject == "" {
		return "Заполни название задачи и предмет."
	}
	if len(utf16.Encode([]rune(t.Title))) > 100 || len(utf16.Encode([]rune(t.Subject))) > 60 {
		return "Название может содержать до 100 символов, предмет — до 60."
	}
	if t.DueDate != "" {
		date, err := time.Parse(time.DateOnly, t.DueDate)
		if err != nil || date.Year() < 1 {
			return "Введи корректную дату с четырёхзначным годом."
		}
	}
	return ""
}

func makeServer(db firebase) *server {
	return &server{
		firebase: db,
		page: template.Must(template.New("index.html").Funcs(template.FuncMap{
			"displayDate": func(date string) string {
				value, err := time.Parse(time.DateOnly, date)
				if err != nil {
					return date
				}
				return value.Format("02.01.2006")
			},
		}).ParseFS(site, "web/index.html")),
	}
}

func main() {
	config, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	app := makeServer(firebase{
		client:      client,
		accountURL:  "https://identitytoolkit.googleapis.com/v1/accounts:lookup?key=" + url.QueryEscape(config.APIKey),
		databaseURL: config.DatabaseURL,
	})
	address := "localhost:8000"
	if port := os.Getenv("PORT"); port != "" {
		address = "0.0.0.0:" + port
		app.secureCookies = true
	}
	httpServer := &http.Server{
		Addr: address, Handler: app.routes(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	fmt.Printf("Учебный трекер слушает %s\n", address)
	log.Fatal(httpServer.ListenAndServe())
}
