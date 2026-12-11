package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type firebaseConfig struct {
	APIKey      string `json:"apiKey"`
	AuthDomain  string `json:"authDomain"`
	ProjectID   string `json:"projectId"`
	AppID       string `json:"appId"`
	DatabaseURL string `json:"databaseURL"`
}

func loadConfig() (firebaseConfig, error) {
	var config firebaseConfig
	source, err := site.ReadFile("web/firebase-config.js")
	if err != nil {
		return config, err
	}
	body, ok := strings.CutPrefix(strings.TrimSpace(string(source)), "export const firebaseConfig = ")
	if !ok {
		return config, errors.New("firebase-config.js: expected export const firebaseConfig")
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(body, ";")), &config); err != nil {
		return config, fmt.Errorf("firebase-config.js: %w", err)
	}
	database, err := url.Parse(config.DatabaseURL)
	if config.APIKey == "" || config.AuthDomain == "" || config.ProjectID == "" || config.AppID == "" ||
		err != nil || database.Scheme != "https" || database.Host == "" ||
		database.User != nil || database.RawQuery != "" || database.Fragment != "" {
		return config, errors.New("firebase-config.js: incomplete Firebase web configuration")
	}
	return config, nil
}

type firebase struct {
	client      *http.Client
	accountURL  string
	databaseURL string
}

type account struct {
	UID         string `json:"localId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Disabled    bool   `json:"disabled"`
}

type task struct {
	Title     string `json:"title"`
	Subject   string `json:"subject"`
	DueDate   string `json:"dueDate,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

func (f firebase) request(ctx context.Context, method, endpoint string, payload, output any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return errors.New("invalid Firebase request")
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := f.client.Do(req)
	if err != nil {
		return errors.New("Firebase is unreachable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Firebase HTTP %d", res.StatusCode)
	}
	if output != nil {
		return json.NewDecoder(res.Body).Decode(output)
	}
	return nil
}

func (f firebase) getAccount(ctx context.Context, token string) (account, error) {
	var result struct {
		Users []account `json:"users"`
	}
	if err := f.request(ctx, http.MethodPost, f.accountURL, map[string]string{"idToken": token}, &result); err != nil {
		return account{}, err
	}
	if len(result.Users) != 1 || result.Users[0].UID == "" || result.Users[0].Disabled {
		return account{}, errors.New("Firebase account is unavailable")
	}
	return result.Users[0], nil
}

func (f firebase) tasksURL(s session) string {
	path := strings.TrimRight(f.databaseURL, "/") + "/tasks/" + url.PathEscape(s.user.UID) + ".json"
	return path + "?auth=" + url.QueryEscape(s.token)
}

func (f firebase) tasks(ctx context.Context, s session) ([]task, error) {
	var records map[string]task
	if err := f.request(ctx, http.MethodGet, f.tasksURL(s), nil, &records); err != nil {
		return nil, err
	}
	tasks := make([]task, 0, len(records))
	for _, record := range records {
		tasks = append(tasks, record)
	}
	return tasks, nil
}

func (f firebase) addTask(ctx context.Context, s session, t task) error {
	payload := struct {
		Title     string            `json:"title"`
		Subject   string            `json:"subject"`
		DueDate   string            `json:"dueDate,omitempty"`
		CreatedAt map[string]string `json:"createdAt"`
	}{t.Title, t.Subject, t.DueDate, map[string]string{".sv": "timestamp"}}
	return f.request(ctx, http.MethodPost, f.tasksURL(s), payload, nil)
}
