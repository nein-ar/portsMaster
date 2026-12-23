// Package fetch reads a file that may be remote
package fetch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nein-ar/portsMaster/core/cache"
)

const timeout = 60 * time.Second

var client = &http.Client{Timeout: timeout}

func IsRemote(path string) bool {
	return strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://")
}

type validators struct {
	ETag         string `json:"etag"`
	LastModified string `json:"last_modified"`
}

// Read returns the contents of a path or URL
func Read(path string) ([]byte, error) {
	if !IsRemote(path) {
		return os.ReadFile(path)
	}
	body, _, err := get(path, validators{})
	return body, err
}

// Cached is Read for a file asked for again and again: the copy in dir is used
// when the server says it has not changed, or when it cannot be reached, which
// is then returned as the error next to the old contents
func Cached(path, dir string) ([]byte, error) {
	if !IsRemote(path) {
		return os.ReadFile(path)
	}
	name := filepath.Join(dir, cache.Hash([]byte(path)))

	var v validators
	old, oldErr := os.ReadFile(name)
	if oldErr == nil {
		if data, err := os.ReadFile(name + ".meta"); err == nil {
			// an unreadable record only means asking unconditionally
			_ = json.Unmarshal(data, &v)
		}
	}

	body, next, err := get(path, v)
	switch {
	case errors.Is(err, errNotModified):
		return old, nil
	case err != nil:
		return old, err
	}

	meta, err := json.Marshal(next)
	if err != nil {
		return body, err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return body, err
	}
	return body, errors.Join(os.WriteFile(name, body, 0644), os.WriteFile(name+".meta", meta, 0644))
}

var errNotModified = errors.New("not modified")

func get(url string, v validators) ([]byte, validators, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, v, err
	}
	if v.ETag != "" {
		req.Header.Set("If-None-Match", v.ETag)
	}
	if v.LastModified != "" {
		req.Header.Set("If-Modified-Since", v.LastModified)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, v, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, v, errNotModified
	}
	if resp.StatusCode != http.StatusOK {
		return nil, v, fmt.Errorf("%s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, v, fmt.Errorf("%s: %w", url, err)
	}
	return body, validators{resp.Header.Get("ETag"), resp.Header.Get("Last-Modified")}, nil
}
