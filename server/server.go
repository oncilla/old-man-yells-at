// Copyright 2021 oncilla
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package server

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	yeller "github.com/oncilla/old-man-yells-at"
)

//go:embed upload.gtpl
var uploadPage []byte

var resultTemplate = template.Must(template.New("result").Parse(`<html>
<head></head>
<body>
<img src="image/{{.UUID}}/old-man-yells-at-{{.Name}}.png">
</body>
</html>
`))

// Server implements the HTTP server.
type Server struct {
	Store  Store
	Logger *slog.Logger
}

// Handler returns an http.Handler that serves all routes of the server.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/upload", http.StatusMovedPermanently))
	mux.HandleFunc("GET /upload", s.UploadForm)
	mux.HandleFunc("POST /upload", s.Upload)
	mux.HandleFunc("GET /image/{uuid}/{name}", s.Image)
	return mux
}

func (s *Server) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// UploadForm serves the upload form.
func (s *Server) UploadForm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(uploadPage)
}

// Upload handles an uploaded image and makes Abe yell at it.
func (s *Server) Upload(w http.ResponseWriter, r *http.Request) {
	log := s.logger()
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	file, handler, err := r.FormFile("uploadfile")
	if err != nil {
		http.Error(w, "missing upload file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	mm, _, err := image.Decode(file)
	if err != nil {
		http.Error(w, "unsupported image", http.StatusBadRequest)
		return
	}

	var b bytes.Buffer
	if err := png.Encode(&b, yeller.YellAt(mm)); err != nil {
		log.Error("Encoding image", "err", err)
		http.Error(w, "encoding image", http.StatusInternalServerError)
		return
	}

	m := Image{
		Name: strings.TrimSuffix(handler.Filename, filepath.Ext(handler.Filename)),
		Raw:  b.Bytes(),
		UUID: uuid.New(),
	}
	if err := s.Store.Add(r.Context(), m); err != nil {
		log.Error("Storing image", "err", err)
		http.Error(w, "storing image", http.StatusInternalServerError)
		return
	}
	log.Info("Image stored", "uuid", m.UUID, "name", m.Name)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := resultTemplate.Execute(w, m); err != nil {
		log.Error("Rendering result", "err", err)
	}
}

// Image serves a previously yelled-at image.
func (s *Server) Image(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("uuid"))
	if err != nil {
		http.Error(w, "UUID malformed", http.StatusBadRequest)
		return
	}
	m, err := s.Store.Get(r.Context(), id)
	if err != nil {
		http.Error(w, fmt.Sprintf("UUID not found: %s", id), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(m.Raw)
}
