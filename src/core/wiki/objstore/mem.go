package objstore

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/millerscout/qrtx/src/core/wiki"
)

// MemBucket is an in-memory Bucket. PageSize caps one listing page (default
// 1000, like S3 and GCS), and the version is a counter.
type MemBucket struct {
	PageSize int

	mu   sync.Mutex
	objs map[string]Object
	n    int
}

var _ Bucket = (*MemBucket)(nil)

func (m *MemBucket) Get(key string) (Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objs[key]
	if !ok {
		return Object{}, ErrNotFound
	}
	return Object{Data: append([]byte(nil), o.Data...), Version: o.Version}, nil
}

func (m *MemBucket) Put(key string, data []byte, base string, create bool) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, exists := m.objs[key]
	if create && exists || !create && (!exists || cur.Version != base) {
		return "", ErrConflict
	}
	if m.objs == nil {
		m.objs = map[string]Object{}
	}
	m.n++
	v := strconv.Itoa(m.n)
	m.objs[key] = Object{Data: append([]byte(nil), data...), Version: v}
	return v, nil
}

func (m *MemBucket) Version(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objs[key]
	if !ok {
		return "", ErrNotFound
	}
	return o.Version, nil
}

func (m *MemBucket) List(prefix, token string) ([]wiki.Info, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var keys []string
	for k := range m.objs {
		if strings.HasPrefix(k, prefix) && k > token {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	size := m.PageSize
	if size <= 0 {
		size = 1000
	}
	next := ""
	if len(keys) > size {
		keys = keys[:size]
		next = keys[len(keys)-1]
	}
	out := make([]wiki.Info, len(keys))
	for i, k := range keys {
		out[i] = wiki.Info{Path: k, Version: m.objs[k].Version}
	}
	return out, next, nil
}

// String names the bucket in test failures.
func (m *MemBucket) String() string { return fmt.Sprintf("MemBucket(%d objects)", len(m.objs)) }
