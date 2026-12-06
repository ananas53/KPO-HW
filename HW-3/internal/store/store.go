package store

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/httpx"
)

type Files struct {
	directory string
	mu        sync.Mutex
}

func New(directory string) (*Files, error) {
	err := os.MkdirAll(directory, 0o700)

	if err != nil {
		return nil, err
	}

	return &Files{directory: directory}, nil
}

// Put допускает повторную запись тех же байтов, но отклоняет замену содержимого.
func (f *Files) Put(id string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := filepath.Join(f.directory, id)
	previous, err := os.ReadFile(path)

	if err == nil {
		if bytes.Equal(previous, data) {
			return nil
		}

		return &httpx.Error{Status: 409, Code: "artifact_conflict", Message: "Артефакт уже существует с другим содержимым"}
	}

	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	file, err := os.CreateTemp(f.directory, ".artifact-*")

	if err != nil {
		return err
	}

	defer os.Remove(file.Name())

	_, writeErr := file.Write(data)

	if writeErr == nil {
		writeErr = file.Sync()
	}

	err = errors.Join(writeErr, file.Close())

	if err != nil {
		return err
	}

	return os.Rename(file.Name(), path)
}

func (f *Files) Handler() http.Handler {
	mux := http.NewServeMux()
	httpx.Health(mux)
	mux.HandleFunc("PUT /artifacts/{id}", httpx.Handle(f.put))
	mux.HandleFunc("GET /artifacts/{id}", httpx.Handle(f.get))

	return mux
}

func (f *Files) put(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")

	if !domain.ValidID(id) {
		return httpx.BadRequest("Некорректный идентификатор артефакта")
	}

	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxArtifactSize)
	data, err := io.ReadAll(r.Body)

	if err != nil {
		return &httpx.Error{Status: 413, Code: "artifact_too_large", Message: "Файл превышает 10 МиБ"}
	}

	// Пустой файл тоже сохраняется: отрицательный результат формирует Analyze.
	if err := f.Put(id, data); err != nil {
		return err
	}

	httpx.JSON(w, 201, map[string]any{"artifact_id": id, "size": len(data)})

	return nil
}

func (f *Files) get(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")

	if !domain.ValidID(id) {
		return httpx.BadRequest("Некорректный идентификатор артефакта")
	}

	file, err := os.Open(filepath.Join(f.directory, id))

	if errors.Is(err, os.ErrNotExist) {
		return &httpx.Error{Status: 404, Code: "not_found", Message: "Артефакт не найден"}
	}

	if err != nil {
		return err
	}

	defer file.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	_, err = io.Copy(w, file)

	return err
}
