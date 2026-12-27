// Package cache keeps derived values between builds
package cache

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"lukechampine.com/blake3"
)

// Hash of the parts, each delimited, so that no two lists share one
func Hash(parts ...[]byte) string {
	h := blake3.New(32, nil)
	for _, p := range parts {
		h.Write(p)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// program is a hash of the running program. what one program derived is stale for
// another, which may read the same input differently
var program = sync.OnceValues(func() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return Hash(data), nil
})

// Objects stores derived JSON values by key, invalid once the hash they were
// stored under or the program changes. Parsed ports, history and build logs
// share it.
type Objects struct {
	dir  string
	mu   sync.Mutex
	used map[string]bool
}

type entry struct {
	Key   string          `json:"key"`
	Hash  string          `json:"hash"`
	Value json.RawMessage `json:"value"`
}

func New(dir string) *Objects {
	return &Objects{dir: dir, used: make(map[string]bool)}
}

func (c *Objects) filename(key string) string {
	return Hash([]byte(key)) + ".json"
}

// Get decodes a cached value when its hash matches. A miss, a hash change and
// unreadable data all mean that it is not cached.
func (c *Objects) Get(key, hash string, value any) bool {
	// a program that cannot be read is told by Put, which follows the miss
	own, err := program()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(filepath.Join(c.dir, c.filename(key)))
	if err != nil {
		return false
	}
	var e entry
	if json.Unmarshal(data, &e) != nil || e.Hash != Hash([]byte(own), []byte(hash)) || e.Key != key {
		return false
	}
	if json.Unmarshal(e.Value, value) != nil {
		return false
	}
	c.mark(key)
	return true
}

func (c *Objects) Put(key, hash string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	own, err := program()
	if err != nil {
		return err
	}
	data, err := json.Marshal(entry{Key: key, Hash: Hash([]byte(own), []byte(hash)), Value: raw})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0755); err != nil {
		return err
	}
	name := filepath.Join(c.dir, c.filename(key))
	if err := os.WriteFile(name+".tmp", data, 0644); err != nil {
		return err
	}
	if err := os.Rename(name+".tmp", name); err != nil {
		return errors.Join(err, os.Remove(name+".tmp"))
	}
	c.mark(key)
	return nil
}

func (c *Objects) mark(key string) {
	c.mu.Lock()
	c.used[key] = true
	c.mu.Unlock()
}

// GC removes what this run neither read nor wrote, and what an interrupted
// one left behind
func (c *Objects) GC() error {
	entries, err := os.ReadDir(c.dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	c.mu.Lock()
	keep := make(map[string]bool, len(c.used))
	for key := range c.used {
		keep[c.filename(key)] = true
	}
	c.mu.Unlock()

	var errs []error
	for _, e := range entries {
		name := e.Name()
		stale := strings.HasSuffix(name, ".tmp") || (strings.HasSuffix(name, ".json") && !keep[name])
		if !e.IsDir() && stale {
			errs = append(errs, os.Remove(filepath.Join(c.dir, name)))
		}
	}
	return errors.Join(errs...)
}
