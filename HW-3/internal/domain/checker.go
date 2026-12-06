package domain

import (
	"archive/zip"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
)

const (
	maxExpandedSize = 20 << 20
	maxEntries      = 1000
)

type Sources map[string][]byte

func Analyze(data []byte) []Check {
	if len(data) == 0 {
		return []Check{{Name: "archive", Details: "Загружен пустой файл"}}
	}

	files, err := readArchive(data)

	if err != nil {
		return []Check{{Name: "archive", Details: err.Error()}}
	}

	result := []Check{{Name: "archive", Passed: true, Details: "ZIP прочитан, ограничения содержимого соблюдены"}}

	return append(result, checkGoProject(files)...)
}

func readArchive(data []byte) (Sources, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))

	if err != nil {
		return nil, fmt.Errorf("файл должен быть ZIP-архивом")
	}

	if len(archive.File) > maxEntries {
		return nil, fmt.Errorf("в архиве больше %d записей", maxEntries)
	}

	files := make(Sources)
	var total int64

	for _, entry := range archive.File {
		name := entry.Name

		if strings.Contains(name, "\\") || strings.Contains(name, ":") ||
			strings.ContainsRune(name, 0) || strings.HasPrefix(name, "/") ||
			path.Clean(name) == ".." || strings.HasPrefix(path.Clean(name), "../") {
			return nil, fmt.Errorf("недопустимый путь в архиве")
		}

		if entry.FileInfo().IsDir() {
			continue
		}

		if !entry.Mode().IsRegular() {
			return nil, fmt.Errorf("ссылки и специальные файлы в архиве не поддерживаются")
		}

		name = path.Clean(name)

		_, duplicate := files[name]

		if duplicate {
			return nil, fmt.Errorf("повторяющийся путь в архиве")
		}

		if entry.UncompressedSize64 > uint64(maxExpandedSize-total) {
			return nil, fmt.Errorf("распакованный архив превышает 20 МиБ")
		}

		reader, err := entry.Open()

		if err != nil {
			return nil, fmt.Errorf("не удалось прочитать файл архива")
		}

		content, readErr := io.ReadAll(io.LimitReader(reader, maxExpandedSize-total+1))
		closeErr := reader.Close()

		if readErr != nil || closeErr != nil {
			return nil, fmt.Errorf("ошибка чтения или контрольной суммы архива")
		}

		total += int64(len(content))

		if total > maxExpandedSize {
			return nil, fmt.Errorf("распакованный архив превышает 20 МиБ")
		}

		files[name] = content
	}

	return files, nil
}

func sourceNames(files Sources) []string {
	names := make([]string, 0)

	for name := range files {
		if strings.HasSuffix(name, ".go") {
			names = append(names, name)
		}
	}

	sort.Strings(names)

	return names
}

var moduleLine = regexp.MustCompile(`(?m)^\s*module\s+\S+`)

func checkGoProject(files Sources) []Check {
	config := false

	for name, content := range files {
		if path.Base(name) == "go.mod" && moduleLine.Match(content) {
			config = true
		}
	}

	names := sourceNames(files)
	validSyntax, mainFound := len(names) > 0, false

	for _, name := range names {
		file, err := parser.ParseFile(token.NewFileSet(), name, files[name], 0)

		if err != nil {
			validSyntax = false
			continue
		}

		if strings.HasSuffix(name, "_test.go") || file.Name.Name != "main" {
			continue
		}

		for _, declaration := range file.Decls {
			fn, ok := declaration.(*ast.FuncDecl)

			if ok && fn.Name.Name == "main" && fn.Recv == nil &&
				fn.Type.Params.NumFields() == 0 &&
				(fn.Type.Results == nil || fn.Type.Results.NumFields() == 0) &&
				(fn.Type.TypeParams == nil || fn.Type.TypeParams.NumFields() == 0) {
				mainFound = true
			}
		}
	}

	return []Check{
		{Name: "go_module", Passed: config, Details: "Требуется go.mod с директивой module"},
		{Name: "go_syntax", Passed: validSyntax, Details: "Требуется хотя бы один .go; все Go-файлы должны разбираться парсером"},
		{Name: "go_entrypoint", Passed: mainFound, Details: "Требуется package main с функцией main() без аргументов и результата"},
	}
}
