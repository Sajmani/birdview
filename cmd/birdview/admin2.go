// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bufio"
	"compress/gzip"
	"container/list"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"birdview/internal/dataset"
	"birdview/internal/region"
)

// admin2CacheMax caps how many admin-1 states' level-2 presence tables stay
// decoded in memory at once (decisions.worldwideAdmin2OnDemand).
const admin2CacheMax = 8

type admin2Meta struct {
	id     string
	name   string
	parent string
}

type admin2State struct {
	stateID  string
	counties map[string]dataset.County
	// entries maps countyID -> scientificName -> CountyEntry.
	entries map[string]map[string]dataset.CountyEntry
}

// admin2Store registers level-2 subdivisions (e.g. US counties and Canadian
// census divisions) in the region catalog at startup from file headers alone,
// and loads each admin-1 unit's gzipped presence table lazily on demand into a
// bounded LRU cache (decisions.worldwideAdmin2OnDemand, tech.selfContainedServer).
type admin2Store struct {
	files   map[string]string // admin-1 ID -> path to <admin1>.tsv.gz
	stateOf map[string]string // admin-2 ID -> admin-1 ID
	meta    []admin2Meta      // sorted catalog entries for registration

	mu    sync.Mutex
	order *list.List               // front = MRU, values = *admin2State
	cache map[string]*list.Element // admin-1 ID -> element in order
}

// newAdmin2Store registers worldwide level-2 subdivisions at startup and loads
// each admin-1 unit's gzipped presence table lazily on demand into a bounded
// LRU cache (decisions.worldwideAdmin2OnDemand, decisions.worldwideAdmin2Rollout).
//
// When a sibling world-admin2-index.tsv exists alongside dir (e.g. data/county-presence
// + data/world-admin2-index.tsv + data/world-admin2-presence), startup reads
// that single index file instead of opening thousands of gzip files. Otherwise
// it scans the #region headers of every *.tsv.gz file in dir.
func newAdmin2Store(dir string) (*admin2Store, error) {
	if dir == "" {
		return nil, nil
	}
	parentDir := filepath.Dir(dir)
	indexPath := filepath.Join(parentDir, "world-admin2-index.tsv")
	worldDir := filepath.Join(parentDir, "world-admin2-presence")
	if st, err := loadAdmin2StoreFromIndex(indexPath, dir, worldDir); err == nil && st != nil {
		return st, nil
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.tsv.gz"))
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	sort.Strings(paths)
	st := &admin2Store{
		files:   make(map[string]string, len(paths)),
		stateOf: map[string]string{},
		order:   list.New(),
		cache:   map[string]*list.Element{},
	}
	for _, p := range paths {
		parent := strings.TrimSuffix(filepath.Base(p), ".tsv.gz")
		metas, err := readAdmin2Header(p, parent)
		if err != nil {
			return nil, fmt.Errorf("admin2 header %s: %w", p, err)
		}
		if len(metas) == 0 {
			continue
		}
		st.files[parent] = p
		for _, m := range metas {
			st.stateOf[m.id] = parent
			st.meta = append(st.meta, m)
		}
	}
	if len(st.meta) == 0 {
		return nil, nil
	}
	sort.Slice(st.meta, func(i, j int) bool { return st.meta[i].id < st.meta[j].id })
	return st, nil
}

func loadAdmin2StoreFromIndex(indexPath, countyDir, worldDir string) (*admin2Store, error) {
	f, err := os.Open(indexPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st := &admin2Store{
		files:   map[string]string{},
		stateOf: map[string]string{},
		order:   list.New(),
		cache:   map[string]*list.Element{},
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fs := strings.Split(line, "\t")
		if len(fs) < 3 {
			continue
		}
		gid2, gid1, name := fs[0], fs[1], fs[2]
		if _, ok := st.files[gid1]; !ok {
			if strings.HasPrefix(gid1, "USA.") || strings.HasPrefix(gid1, "CAN.") {
				st.files[gid1] = filepath.Join(countyDir, gid1+".tsv.gz")
			} else {
				st.files[gid1] = filepath.Join(worldDir, gid1+".tsv.gz")
			}
		}
		st.stateOf[gid2] = gid1
		st.meta = append(st.meta, admin2Meta{id: gid2, name: name, parent: gid1})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(st.meta) == 0 {
		return nil, nil
	}
	sort.Slice(st.meta, func(i, j int) bool { return st.meta[i].id < st.meta[j].id })
	return st, nil
}

func readAdmin2Header(path, parent string) ([]admin2Meta, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gr.Close()
	sc := bufio.NewScanner(gr)
	var out []admin2Meta
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			// #region comments always precede total and species rows.
			break
		}
		parts := strings.Split(line, "\t")
		if len(parts) == 3 && parts[0] == "#region" {
			out = append(out, admin2Meta{id: parts[1], name: parts[2], parent: parent})
		}
	}
	return out, sc.Err()
}

func (s *admin2Store) register(cat *region.Catalog) error {
	if s == nil {
		return nil
	}
	for _, m := range s.meta {
		if err := cat.AddSubdivision(m.id, m.name, m.parent, region.County); err != nil {
			return err
		}
	}
	return nil
}

func (s *admin2Store) loadState(stateID string) (*admin2State, bool) {
	if s == nil {
		return nil, false
	}
	path, ok := s.files[stateID]
	if !ok {
		return nil, false
	}
	s.mu.Lock()
	if el, hit := s.cache[stateID]; hit {
		s.order.MoveToFront(el)
		st := el.Value.(*admin2State)
		s.mu.Unlock()
		return st, true
	}
	s.mu.Unlock()

	st, err := decodeAdmin2State(path, stateID)
	if err != nil {
		return nil, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if el, hit := s.cache[stateID]; hit {
		s.order.MoveToFront(el)
		return el.Value.(*admin2State), true
	}
	el := s.order.PushFront(st)
	s.cache[stateID] = el
	for s.order.Len() > admin2CacheMax {
		back := s.order.Back()
		s.order.Remove(back)
		delete(s.cache, back.Value.(*admin2State).stateID)
	}
	return st, true
}

func decodeAdmin2State(path, stateID string) (*admin2State, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gr.Close()

	// Collect #region names alongside LoadPresence by reading the decompressed
	// table once into memory (a single state's table is ~0.2-1.5 MB uncompressed).
	var buf strings.Builder
	names := map[string]string{}
	sc := bufio.NewScanner(gr)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#region\t") {
			if parts := strings.Split(line, "\t"); len(parts) == 3 {
				names[parts[1]] = parts[2]
			}
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	table, totals, monthly, err := ((*region.Catalog)(nil)).LoadPresence(strings.NewReader(buf.String()))
	if err != nil {
		return nil, err
	}
	st := &admin2State{
		stateID:  stateID,
		counties: make(map[string]dataset.County, len(totals)),
		entries:  make(map[string]map[string]dataset.CountyEntry, len(totals)),
	}
	for id, tot := range totals {
		st.counties[id] = dataset.County{
			ID:      id,
			Name:    names[id],
			State:   stateID,
			Total:   tot,
			Monthly: monthly[id],
		}
	}
	for sci, rs := range table {
		for _, r := range rs {
			e, err := dataset.NewCountyEntry(0, r.Months, r.Below, r.Withheld)
			if err != nil {
				return nil, err
			}
			m := st.entries[r.ID]
			if m == nil {
				m = map[string]dataset.CountyEntry{}
				st.entries[r.ID] = m
			}
			m[sci] = e
		}
	}
	return st, nil
}

func (s *admin2Store) county(id string) (dataset.County, bool) {
	if s == nil {
		return dataset.County{}, false
	}
	stateID, ok := s.stateOf[id]
	if !ok {
		return dataset.County{}, false
	}
	st, ok := s.loadState(stateID)
	if !ok {
		return dataset.County{}, false
	}
	ct, ok := st.counties[id]
	return ct, ok
}

func (s *admin2Store) entry(sp *dataset.Species, id string) (dataset.CountyEntry, bool) {
	if s == nil {
		return dataset.CountyEntry{}, false
	}
	stateID, ok := s.stateOf[id]
	if !ok {
		return dataset.CountyEntry{}, false
	}
	st, ok := s.loadState(stateID)
	if !ok {
		return dataset.CountyEntry{}, false
	}
	e, ok := st.entries[id][sp.ScientificName]
	return e, ok
}

// findCountyPresenceDir locates the on-demand admin-2 presence directory for
// -world (checking beside the dataset file first for container images, then
// the repository's data/county-presence).
func findCountyPresenceDir(dataPath string) string {
	candidates := []string{}
	if dataPath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(dataPath), "county-presence"))
	}
	candidates = append(candidates, filepath.Join("data", "county-presence"), filepath.Join("..", "..", "data", "county-presence"), "/data/county-presence")
	for _, dir := range candidates {
		if matches, _ := filepath.Glob(filepath.Join(dir, "*.tsv.gz")); len(matches) > 0 {
			return dir
		}
	}
	return ""
}

// findWorldAdmin2BoundaryDir locates the directory of Stage-3 non-US/CA
// geoBoundaries ADM2 packs (decisions.worldwideAdmin2Rollout).
func findWorldAdmin2BoundaryDir(dataPath string) string {
	candidates := []string{}
	if dataPath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(dataPath), "world-admin2-boundaries"))
	}
	candidates = append(candidates, filepath.Join("data", "world-admin2-boundaries"), filepath.Join("..", "..", "data", "world-admin2-boundaries"), "/data/world-admin2-boundaries")
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}
