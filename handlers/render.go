package handlers

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	texttemplate "text/template"
)

//go:embed templates/*
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

var templates *template.Template
var textTemplates *texttemplate.Template

func init() {
	tmpl := template.New("")

	entries, err := templateFS.ReadDir("templates")
	if err != nil {
		panic(err)
	}

	var templateFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && (strings.HasSuffix(entry.Name(), ".html") || strings.HasSuffix(entry.Name(), ".js")) {
			templateFiles = append(templateFiles, "templates/"+entry.Name())
		}
	}

	templates = template.Must(tmpl.ParseFS(templateFS, templateFiles...))

	textTmpl := texttemplate.New("")
	for _, fileName := range templateFiles {
		content, err := templateFS.ReadFile(fileName)
		if err != nil {
			panic(err)
		}
		baseName := fileName[len("templates/"):]
		if _, err := textTmpl.New(baseName).Parse(string(content)); err != nil {
			panic(err)
		}
	}
	textTemplates = textTmpl
}

func renderTemplate(w http.ResponseWriter, name string, data interface{}) {
	if data == nil {
		data = map[string]interface{}{}
	}
	if err := templates.ExecuteTemplate(w, name+".html", data); err != nil {
		http.Error(w, "Template error", http.StatusInternalServerError)
	}
}

func renderJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func renderRawTemplate(w http.ResponseWriter, name string, data interface{}) {
	var buf bytes.Buffer
	if err := textTemplates.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "Template error", http.StatusInternalServerError)
		return
	}
	w.Write(buf.Bytes())
}

func StaticFileServer() http.Handler {
	sub, _ := fs.Sub(staticFS, "static")
	return http.FileServer(http.FS(sub))
}

func BasicAuth(username, password string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, p, ok := r.BasicAuth()
			if !ok || u != username || p != password {
				w.Header().Set("WWW-Authenticate", `Basic realm="HiveMind"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
