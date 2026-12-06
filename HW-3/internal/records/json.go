package records

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
)

// JSON хранит каждую запись в отдельном файле. Каталог принадлежит одному сервису.
type JSON[T any] struct {
	directory string
	mu        sync.Mutex
}

func New[T any](directory string) (*JSON[T], error) {
	err := os.MkdirAll(directory, 0o700)

	if err != nil {
		return nil, err
	}

	return &JSON[T]{directory: directory}, nil
}

func (r *JSON[T]) Get(id string) (T, error) {
	var result T

	if !domain.ValidID(id) {
		return result, domain.ErrInvalid
	}

	data, err := os.ReadFile(filepath.Join(r.directory, id+".json"))

	if errors.Is(err, os.ErrNotExist) {
		return result, domain.ErrNotFound
	}

	if err != nil {
		return result, err
	}

	err = json.Unmarshal(data, &result)

	return result, err
}

func (r *JSON[T]) Put(id string, value T) error {
	if !domain.ValidID(id) {
		return domain.ErrInvalid
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	data, err := json.MarshalIndent(value, "", "  ")

	if err != nil {
		return err
	}

	file, err := os.CreateTemp(r.directory, ".record-*")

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

	return os.Rename(file.Name(), filepath.Join(r.directory, id+".json"))
}

func (r *JSON[T]) All() ([]T, error) {
	entries, err := os.ReadDir(r.directory)

	if err != nil {
		return nil, err
	}

	values := make([]T, 0, len(entries))

	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		id := entry.Name()[:len(entry.Name())-len(".json")]
		value, err := r.Get(id)

		if err != nil {
			return nil, fmt.Errorf("прочитать запись %s: %w", id, err)
		}

		values = append(values, value)
	}

	return values, nil
}
