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

// Command birdview serves the size explorer on localhost.
//
// Rendering happens on the server, in html/template. That keeps the ordering,
// sectioning and geometry rules in Go where they are property-tested, rather
// than duplicating them in a language the acceptance criteria cannot reach.
// Filters and toggles are query parameters, and a tile's detail view is a URL.
//
// Verifies: tech.twoCommandsOneModule, tech.selfContainedServer, tech.servesOnLocalhost.
package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"embed"

	goldmarkast "github.com/yuin/goldmark/ast"
	goldmarkparser "github.com/yuin/goldmark/parser"
	goldmarktext "github.com/yuin/goldmark/text"
	goldmarkutil "github.com/yuin/goldmark/util"

	"birdview/data"
	"birdview/docs"
	"birdview/internal/dataset"
	"birdview/internal/month"
	"birdview/internal/region"
	"birdview/internal/status"
	"birdview/internal/taxonomy"
	"birdview/internal/trait"
	"birdview/internal/view"
	"birdview/web"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "listen address")
	data := flag.String("data", "web/data/species.json", "compiled dataset (a build artifact)")
	dev := flag.String("dev", "", "serve templates and static files from this directory instead of the embed, so edits show on reload")
	// Where readers are asked to send feedback. A URL, not an address: a
	// mailto on a public page is a mailbox harvested within the week, and
	// the owner's personal address is not the project's contact point
	// (product.noPersonalAddress).
	//
	// Empty by default, and an empty value publishes NOTHING rather than a
	// dead link -- a site can go up before its tracker exists, but it must
	// not invite a reader to a page that does not.
	feedback := flag.String("feedback", "", "issue tracker URL for reader feedback; omitted from the page when unset")
	// The deployment's one public host, e.g. birdview.site; requests for any
	// other host are redirected to it (tech.oneCanonicalHost). A flag, not a
	// constant, because the host belongs to whoever deploys, not to the code.
	countyData := flag.String("county-data", "", "with -counties: the counties the ingest wrote (default counties.gob.gz beside -data)")
	flag.BoolVar(&countiesEnabled, "counties", false, "serve the dataset's counties as regions; off until every supported region has them (decisions.countiesBehindFlag)")
	world := flag.Bool("world", false, "serve the worldwide AviList dataset (default web/data/world.json; decisions.worldwideBehindFlag)")
	canonical := flag.String("canonical", "", "the one host to answer at; other hosts are redirected to it over HTTPS. Unset serves every host")
	flag.Parse()

	var dataSet, countyDataSet bool
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "data":
			dataSet = true
		case "county-data":
			countyDataSet = true
		}
	})
	if *world && !dataSet {
		*data = "web/data/world.json"
	}

	if *dev != "" {
		if err := devAssets(*dev); err != nil {
			log.Fatalf("birdview: %v", err)
		}
		log.Printf("birdview: DEV MODE, assets from %s — the embed is not being used", *dev)
	}

	if err := checkFeedback(*feedback); err != nil {
		log.Fatalf("birdview: %v", err)
	}
	ds, err := load(*data)
	if err != nil {
		log.Fatalf("birdview: %v\n\nRun birdview-ingest first; the dataset is a build artifact "+
			"and is not committed (tech.datasetNeverCommitted).", err)
	}
	var counties *dataset.Counties
	if *world {
		if countiesEnabled && !countyDataSet {
			log.Printf("birdview: -world set; skipping North American counties (pass -county-data explicitly to override)")
		} else {
			cpath := *countyData
			if cpath == "" {
				cpath = filepath.Join(filepath.Dir(*data), "world-admin1.gob.gz")
			}
			c, cerr := loadCounties(cpath)
			if cerr == nil {
				counties = c
			} else if countyDataSet || !os.IsNotExist(cerr) {
				log.Fatalf("birdview: -world admin-1: %v", cerr)
			}
		}
	} else if countiesEnabled {
		cpath := *countyData
		if cpath == "" {
			cpath = filepath.Join(filepath.Dir(*data), "counties.gob.gz")
		}
		if counties, err = loadCounties(cpath); err != nil {
			log.Fatalf("birdview: -counties: %v\n\nRun birdview-ingest first; it writes the counties beside "+
				"the dataset (decisions.countiesServedApart).", err)
		}
	}
	var srv *server
	if *world {
		srv, err = newWorldServer(ds, counties)
	} else {
		srv, err = newServer(ds, counties)
	}
	if err == nil {
		srv.feedback = *feedback
		srv.canonical = *canonical
		srv.revision = buildRevision()
		srv.gate = newFilteredGate()
	}
	if err != nil {
		log.Fatalf("birdview: %v", err)
	}
	rev := srv.revision
	if rev == "" {
		rev = "not recorded"
	}
	fmt.Printf("BirdView: %d species, revision %s, serving http://%s\n", len(ds.Species), rev, *addr)
	if err := http.ListenAndServe(*addr, srv); err != nil {
		log.Fatalf("birdview: %v", err)
	}
}

func load(path string) (*dataset.Dataset, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var ds dataset.Dataset
	if err := json.NewDecoder(f).Decode(&ds); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, err)
	}
	if len(ds.Species) == 0 {
		return nil, fmt.Errorf("%s contains no species", path)
	}
	return &ds, nil
}

type server struct {
	mux    *http.ServeMux
	routes []route
	// onRender, when set, is told the name of every template rendered. Only
	// the checks set it, to confirm they have seen every kind of page.
	onRender func(template string)
	// hereJS is web/static/here.js, inlined into the home page.
	hereJS template.JS
	// nextFindJS is web/static/next-find.js, inlined into the home page (product.nextView).
	nextFindJS template.JS
	// nextPlaceJS is web/static/next-place.js, inlined into the home page (product.nextView).
	nextPlaceJS template.JS
	// nextOverlayJS is web/static/next-overlay.js, inlined when show=overlay is active (decisions.overlayMode).
	nextOverlayJS template.JS
	// search is each species' normalized search text, by id, which the
	// home page's find box matches against (product.nextView).
	search map[string]string
	// boundaryURL is where the region boundary file is served: its path
	// carries the file's hash, so it can be cached for a year
	// (tech.regionBoundaries, decisions.hereAndNowCaching).
	boundaryURL string
	// countyBoundaryPrefix is "/boundaries/<hash>/" when -counties is enabled,
	// serving per-state county/census-division boundaries for Here's second
	// stage (decisions.herePinpointsCountyTwoStage, tech.regionBoundaries).
	// Empty without -counties.
	countyBoundaryPrefix string
	// regions is this server's catalog of places (North America by default, or
	// the loaded GADM world catalog under -world). Keeping it on the server
	// prevents cross-test or cross-mode global mutation.
	regions *region.Catalog
	// boundariesData, subBoundaryFS, and subBoundaryDir hold the active Stage-1
	// and Stage-2 Here boundary assets.
	boundariesData         []byte
	rangeMap               *rangeMapBase
	placeMapData           []byte
	placeMapURL            string
	subBoundaryFS          fs.FS
	subBoundaryDir         string
	worldAdmin2BoundaryDir string
	world                  bool
	// ds is what the home page draws: every species except the exotics
	// (product.escapedBirdsListed). all is the whole dataset, for the detail pages and the lists
	// that must name every bird.
	ds   *dataset.Dataset
	all  *dataset.Dataset
	tmpl *template.Template
	// counties is the county data held apart from the species, nil without -counties
	// (decisions.countiesServedApart, decisions.countiesBehindFlag).
	counties *countyView
	byID     map[string]*dataset.Species
	// idOf maps an AviList scientific name to the served id, so a page can
	// name another species without searching the slice (product.namesRecordsFiledUnder).
	idOf map[string]string
	// sameAs maps a scientific name to the other drawn species whose traits
	// come from the same AVONET row, sorted (product.borrowedMeasurementsSaySo).
	sameAs map[string][]string
	// undrawnByID holds the species the derivation classified and rejected.
	// Consulted only after byID misses, so a URL that stopped working can say
	// why instead of 404ing into silence (product.undrawnSpeciesAnswer).
	undrawnByID map[string]*dataset.Undrawn
	// aliasOf maps a species' other codes, and the address it had before, to
	// its id, drawn or not (product.ebirdLink, decisions.ebirdCodeAliases).
	aliasOf      map[string]string
	fams         []familyOption
	genusFamily  map[string]string       // genus -> family name
	familyGenera map[string][]genusEntry // family name -> sorted list of member genera
	// devDir is empty for a real binary. When set, render re-parses the
	// templates on every request so an edit shows on reload.
	devDir string
	// feedback is the issue tracker readers are pointed at, or empty, in
	// which case no page says anything about feedback at all (product.noPersonalAddress).
	feedback string
	// revision is the commit the server was built from, or "" when the build recorded none
	// (tech.imageRecordsRevision).
	revision string
	// canonical is the one host this deployment answers at; a request for
	// any other is redirected there (tech.oneCanonicalHost). Empty serves every host.
	canonical string
	// build fingerprints everything a response is rendered from: the
	// dataset, the templates, and the static files. It is the first half of
	// every ETag (tech.cacheLifetimeStated).
	build string
	// gate bounds concurrent renders and rate for filtered home views so
	// crawlers cannot saturate the server or starve query-free pages
	// (tech.filteredViewsBounded).
	gate *filteredGate
}

type familyOption struct {
	Name, Common     string
	Color, TextColor string
	Order            string
	OrderCommon      string
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.canonical != "" && !sameHost(r.Host, s.canonical) {
		// Permanent, so bookmarks and search engines move to the one address;
		// path and query kept, so every view lands where it was going
		// (tech.oneCanonicalHost).
		http.Redirect(w, r, "https://"+s.canonical+r.URL.RequestURI(), http.StatusMovedPermanently)
		return
	}
	compressed(s.enforceCrawlers(s.revalidated(s.mux))).ServeHTTP(w, r)
}

// sameHost reports whether a request's Host names the canonical host,
// ignoring case and any port.
func sameHost(requested, canonical string) bool {
	if h, _, err := net.SplitHostPort(requested); err == nil {
		requested = h
	}
	return strings.EqualFold(requested, canonical)
}

// revalidated gives every response a validator and tells caches to check it
// before reusing it (tech.cacheLifetimeStated).
//
// BirdView sent no Cache-Control, no ETag, and no Last-Modified at all, which
// does not mean "do not cache" -- it means the browser may apply its own
// heuristic and has nothing to revalidate against when it does. The symptom
// is a reader reloading a page after a rebuild and being served the old one,
// with no way to tell and no way to force the issue. It cost a review round
// on a page that was correct on the server.
//
// `no-cache` is the counter-intuitive half: it means *store this, but ask
// before reusing it*, which is exactly right here. The page is cheap to
// validate and must never be stale, since the whole point of a figure like
// product.shareOfRecords's is that it is current.
//
// The ETag is computed from the build and the URL rather than by hashing the
// body, because hashing the body means buffering it, and the index is 3.3 MB
// before compression. That is sound only because a page is a pure function
// of (dataset, templates, static files, request URI) -- there is no clock in
// the render path -- and app.honestRevalidation asserts that rather than trusting it.
func (s *server) revalidated(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// -dev re-reads templates per request, so no fingerprint taken at
		// startup stays true. Sending no validator is correct there: the
		// whole point of dev mode is that an edit shows on reload.
		// -dev mode has no fingerprint to trust, and /now answers from the
		// clock: neither may be stored, and neither gets a validator that
		// would let a stale answer be confirmed (decisions.hereAndNowCaching).
		// The home page's month=now and random=1 redirect from the clock or
		// randomly, so neither may be stored or revalidated
		// (product.nextView, decisions.randomMatchingBirdButton).
		if s.build == "" || r.URL.Path == "/now" ||
			(r.URL.Path == "/" && (slices.Contains(r.URL.Query()["month"], "now") || r.URL.Query().Has("random"))) {
			w.Header().Set("Cache-Control", "no-store")
			h.ServeHTTP(w, r)
			return
		}
		sum := sha256.Sum256([]byte(s.build + "\x00" + s.revision + "\x00" + s.feedback + "\x00" + r.Method + "\x00" + r.URL.RequestURI()))
		etag := `"` + hex.EncodeToString(sum[:16]) + `"`
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "no-cache")
		// Compared against the bare tag: the client echoes whatever we sent,
		// and the gzip layer may have suffixed it to distinguish the encoded
		// representation from the identity one.
		if m := r.Header.Get("If-None-Match"); m != "" {
			for _, c := range strings.Split(m, ",") {
				c = strings.TrimSpace(c)
				c = strings.TrimPrefix(c, "W/")
				if c == etag || c == etag[:len(etag)-1]+`-gz"` {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
		}
		h.ServeHTTP(w, r)
	})
}

// renamed says how two binomials for one taxon differ: a short noun for the
// row's own line, and a sentence naming both halves next to each other.
//
// Two shapes in AviListRenames and they are not the same event. Five are
// genus moves, where the epithet is untouched and the eye catches the
// difference at once. Two are the same genus with a corrected epithet, and
// there the two names can differ by a single letter -- *Pica nuttalli* and
// *Pica nuttallii* -- so a sentence that names both without saying what
// changed reads as though it has printed the same name twice. It was
// reported as a bug in the page, which is what it looked like.
//
// Both halves are therefore put side by side in one clause, because the
// only way to show a one-letter difference in running text is to make the
// reader's eye compare two adjacent words.
//
// It says eBird and not "the occurrence data", which would be wrong in both
// directions. iNaturalist follows AviList for all five woodpeckers and the
// grosbeak -- 53,705 records under *Leuconotopicus villosus* -- and follows
// neither spelling for *Pica nuttallii*, where both databases hold nothing.
// eBird is the one thing true of every row: it holds zero under the AviList
// name in all seven, which is why the join needs the old one at all.
func renamed(old, current string) (what, how string) {
	og, oe, _ := strings.Cut(old, " ")
	ng, ne, _ := strings.Cut(current, " ")
	switch {
	case og != ng && oe != ne:
		return "name", "AviList places this species in the genus " + ng +
			" and spells the epithet " + ne + "; eBird files it as " + old + "."
	case og != ng:
		return "genus", "AviList places this species in the genus " + ng +
			" and eBird files it under " + og + "."
	case oe != ne:
		return "spelling", "AviList spells the epithet " + ne +
			" and eBird spells it " + oe + "; the genus is the same in both."
	}
	return "name", "AviList and eBird differ over this name."
}

// fingerprint hashes everything a rendered page depends on besides the URL:
// the dataset, and every template and static file the binary serves.
//
// All of them together rather than one per asset, so a CSS edit invalidates
// the HTML that loads it. Over-invalidating by a little is the safe
// direction -- the cost is one refetch after a deploy, and the alternative
// is a page styled by a stylesheet it was not written for, which is the
// failure that is hard to recognize as a caching problem.
func fingerprint(ds *dataset.Dataset, counties *countyView, boundariesData []byte, subFS fs.FS, subDir string) (string, error) {
	h := sha256.New()
	paths, err := fs.Glob(assetFS, "static/*")
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	for _, p := range paths {
		b, err := fs.ReadFile(assetFS, p)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", p, len(b))
		h.Write(b)
	}
	// The boundary file too: every index page carries its hashed URL, so a
	// new file must mean a new page validator or a cached index would point
	// at a URL that no longer exists (tech.regionBoundaries).
	fmt.Fprintf(h, "boundaries\x00%d\x00", len(boundariesData))
	h.Write(boundariesData)
	// Marshal rather than a file hash: the server is handed a parsed
	// dataset and never sees the bytes it came from. Go sorts map keys when
	// marshalling, so this is stable across runs.
	b, err := json.Marshal(ds)
	if err != nil {
		return "", err
	}
	h.Write(b)
	if counties != nil && counties.c != nil {
		fmt.Fprintf(h, "counties\x00%s\x00", counties.c.Sum())
	}
	if subFS != nil {
		csum, err := subBoundariesHash(subFS, subDir)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "sub-boundaries\x00%s\x00", csum)
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

// subBoundariesHash returns a 16-hex-character content hash over all
// embedded Stage-2 subdivision boundary files.
func subBoundariesHash(fsys fs.FS, dir string) (string, error) {
	paths, err := fs.Glob(fsys, dir+"/*.json.gz")
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", p, len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)[:8]), nil
}

// gzipPool reuses compressors. A gzip.Writer carries a ~64 KiB window and a
// hash table, so allocating one per request is the kind of garbage a server
// should not make.
var gzipPool = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// gzipResponse compresses what a handler writes.
//
// The headers are decided in WriteHeader, not at the first Write, and that
// ordering is the whole of the type. Setting Content-Encoding from Write is
// too late for any handler that calls WriteHeader itself -- the header map is
// already committed -- so the body goes out compressed and unlabeled, and a
// browser renders binary. Both of BirdView's static files and every page of
// product.undrawnSpeciesAnswer's 404 did exactly that in the first version of this.
type gzipResponse struct {
	http.ResponseWriter
	gz *gzip.Writer
	// on is false for a status that may not carry a body, where emitting a
	// gzip stream would be a protocol error rather than a saving.
	on      bool
	started bool
}

func (g *gzipResponse) start(code int) {
	if g.started {
		return
	}
	g.started = true
	// 204 and 304 carry no body. Compressing nothing would produce the
	// twenty-byte header of an empty gzip stream where the protocol says
	// there must be no bytes at all.
	if code == http.StatusNoContent || code == http.StatusNotModified {
		g.ResponseWriter.WriteHeader(code)
		return
	}
	g.on = true
	// The gzipped body is a different representation of the resource and
	// may not carry the identity representation's validator: a cache that
	// mixed them would eventually hand gzip bytes to a client that asked
	// for none. Suffixed rather than dropped, so revalidation still works
	// for the clients that do send Accept-Encoding (tech.cacheLifetimeStated).
	if et := g.Header().Get("ETag"); strings.HasSuffix(et, `"`) {
		g.Header().Set("ETag", et[:len(et)-1]+`-gz"`)
	}
	// Content-Length describes the uncompressed body and is now a lie.
	// Deleted rather than corrected: the compressed length is not known
	// until the stream closes, and Go will chunk happily without it.
	g.Header().Del("Content-Length")
	g.Header().Set("Content-Encoding", "gzip")
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponse) WriteHeader(code int) { g.start(code) }

func (g *gzipResponse) Write(b []byte) (int, error) {
	g.start(http.StatusOK)
	if !g.on {
		return g.ResponseWriter.Write(b)
	}
	return g.gz.Write(b)
}

func (g *gzipResponse) Flush() {
	if g.on {
		g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// compressed gzips a response when the client asks for it (tech.compressedResponses).
//
// Worth doing here and not left to a CDN, because the pages are enormous and
// the saving is on the one axis that costs money to serve. The index inlines
// an SVG diagram per species -- 3.3 MB of markup for 1,083 birds -- and
// compresses to 270 KB, a 92% saving. Against Cloud Run's 1 GiB of free
// monthly egress that is the difference between about 320 index loads and
// about 3,980.
//
// Vary is set on every response, not only compressed ones: a cache that
// stored the uncompressed reply without it would go on serving that reply to
// clients that asked for gzip, and worse, the reverse.
func compressed(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.ServeHTTP(w, r)
			return
		}
		gz := gzipPool.Get().(*gzip.Writer)
		defer gzipPool.Put(gz)
		gz.Reset(w)
		g := &gzipResponse{ResponseWriter: w, gz: gz}
		h.ServeHTTP(g, r)
		if g.on {
			// Close only a stream that was opened. Closing an unused writer
			// emits a gzip header for a body nobody wrote.
			gz.Close()
		}
	})
}

// staticFiles serves the files a page loads -- the stylesheet and the
// favicon -- and nothing else from the same directory. The page templates live
// beside them, and a plain file server would serve each one's source as an
// HTML page, and a listing for the bare directory (tech.servesOnlyItsPages).
func staticFiles(assets fs.FS) http.Handler {
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path
		if name == "" || strings.HasSuffix(name, "/") || pathpkg.Ext(name) == ".html" {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

// assetFS is where templates and static files are read from.
//
// Embedded for a real binary, and overridable from disk for development. That
// exists because the embed has an edge nobody notices until it bites: a
// running server holds the templates and CSS as they were when it STARTED, so
// editing one and reloading shows the old page with no sign anything is stale.
// It cost three wrong observations in one afternoon -- a recalibrated dataset,
// a recolored favicon and a footer credit, each reported from a page that no
// longer matched the repository.
var assetFS fs.FS = web.Static

// devAssets points the server at the working tree, so an edit shows up on
// reload. Never used by a deployed binary: the flag defaults off and the
// embed is what ships.
func devAssets(dir string) error {
	sub := os.DirFS(dir)
	if _, err := fs.Stat(sub, "static/next.html"); err != nil {
		return fmt.Errorf("-dev %s: no static/next.html below it: %w", dir, err)
	}
	assetFS = sub
	devDir = dir
	return nil
}

// devDir is non-empty in dev mode, and is what makes render re-parse.
var devDir string

// countiesEnabled serves the dataset's counties, set by -counties. Off by default until every
// supported region has counties (decisions.countiesBehindFlag).
var countiesEnabled bool

// newServer builds the North American server over ds. counties are what the ingest
// left beside the dataset, served as regions when -counties says so and ignored
// otherwise; nil for none (decisions.countiesServedApart, decisions.countiesBehindFlag).
func newServer(ds *dataset.Dataset, counties *dataset.Counties) (*server, error) {
	return newServerWith(ds, counties, false)
}

// newWorldServer builds a -world server backed by the global region catalog
// and two-stage global boundaries (decisions.worldwideRegionsAndBoundaries).
func newWorldServer(ds *dataset.Dataset, admin1 *dataset.Counties) (*server, error) {
	return newServerWith(ds, admin1, true)
}

func newServerWith(ds *dataset.Dataset, counties *dataset.Counties, world bool) (*server, error) {
	tmpl, err := template.New("").Funcs(funcs).ParseFS(assetFS, "static/*.html")
	if err != nil {
		return nil, fmt.Errorf("parsing templates: %w", err)
	}
	var cat *region.Catalog
	boundariesData := data.Boundaries
	var subFS fs.FS
	var subDir string
	if world {
		cat, err = region.LoadWorld(bytes.NewReader(data.WorldRegions))
		if err != nil {
			return nil, fmt.Errorf("loading embedded world regions: %w", err)
		}
		if err := cat.LoadWorldSeas(bytes.NewReader(data.WorldSeas)); err != nil {
			return nil, fmt.Errorf("loading embedded world seas: %w", err)
		}
		boundariesData = data.WorldBoundaries
		subFS = data.WorldAdmin1Boundaries
		subDir = "world-admin1-boundaries"
	} else {
		cat = region.NorthAmerica()
	}
	s := &server{
		mux: http.NewServeMux(), ds: ds, tmpl: tmpl, devDir: devDir,
		regions: cat, boundariesData: boundariesData, rangeMap: cachedRangeMapBase(boundariesData, world),
		subBoundaryFS: subFS, subBoundaryDir: subDir, world: world,
		byID: map[string]*dataset.Species{}, undrawnByID: map[string]*dataset.Undrawn{}, aliasOf: map[string]string{},
		idOf: map[string]string{},
	}
	// North American counties become regions only under -counties; -world uses
	// its own admin-1 presence table whenever present.
	useSubs := counties != nil && (world || countiesEnabled)
	if !world && countiesEnabled && counties != nil {
		s.subBoundaryFS = data.CountyBoundaries
		s.subBoundaryDir = "county-boundaries"
	}
	if useSubs {
		s.counties = newCountyView(counties)
		if err := s.counties.register(s.regions); err != nil {
			return nil, err
		}
	}
	// Under -world, attach on-demand level-2 subdivisions (US/Canada counties)
	// with a bounded LRU cache so existing county URLs and 3-stage Here keep
	// working without loading every county eagerly (decisions.worldwideAdmin2OnDemand).
	if world {
		s.worldAdmin2BoundaryDir = findWorldAdmin2BoundaryDir("")
		if a2Dir := findCountyPresenceDir(""); a2Dir != "" {
			a2, err := newAdmin2Store(a2Dir)
			if err != nil {
				return nil, fmt.Errorf("loading admin-2 catalog: %w", err)
			}
			if a2 != nil {
				if err := a2.register(s.regions); err != nil {
					return nil, err
				}
				if s.counties == nil {
					s.counties = newCountyView(nil)
				}
				s.counties.admin2 = a2
			}
		}
	}
	// Inlined into the home page rather than fetched, as its other scripts are.
	js, err := fs.ReadFile(assetFS, "static/here.js")
	if err != nil {
		return nil, fmt.Errorf("reading here.js: %w", err)
	}
	s.hereJS = template.JS(js)
	js, err = fs.ReadFile(assetFS, "static/next-find.js")
	if err != nil {
		return nil, fmt.Errorf("reading next-find.js: %w", err)
	}
	s.nextFindJS = template.JS(js)
	js, err = fs.ReadFile(assetFS, "static/next-place.js")
	if err != nil {
		return nil, fmt.Errorf("reading next-place.js: %w", err)
	}
	s.nextPlaceJS = template.JS(js)
	js, err = fs.ReadFile(assetFS, "static/next-overlay.js")
	if err != nil {
		return nil, fmt.Errorf("reading next-overlay.js: %w", err)
	}
	s.nextOverlayJS = template.JS(js)
	s.search = searchTexts(ds)

	// Once, at startup: every response's ETag is built from this (tech.cacheLifetimeStated).
	// In dev mode the templates are re-read per request, so a fingerprint
	// taken now would go stale on the first edit -- which is the precise
	// bug -dev exists to avoid. Left empty there, and revalidated skips.
	if devDir == "" {
		s.build, err = fingerprint(ds, s.counties, s.boundariesData, s.subBoundaryFS, s.subBoundaryDir)
		if err != nil {
			return nil, fmt.Errorf("fingerprinting the build: %w", err)
		}
	}

	counts := map[string]int{}
	for i := range ds.Species {
		sp := &ds.Species[i]
		s.byID[sp.ID] = sp
		s.idOf[sp.ScientificName] = sp.ID
		counts[sp.Family]++
	}
	s.sameAs = sharedRows(ds)
	// What the home page draws: the same dataset without the exotics, which keep
	// their pages through byID (product.escapedBirdsListed). A shallow copy, so the totals and
	// the undrawn records are shared rather than duplicated.
	s.all = ds
	shown := *ds
	shown.Species = nil
	for i := range ds.Species {
		if ds.Species[i].Exotic == "" {
			shown.Species = append(shown.Species, ds.Species[i])
		}
	}
	s.ds = &shown
	for i := range ds.Undrawn {
		u := &ds.Undrawn[i]
		// The ingest refuses to emit a collision, so one here means the
		// dataset on disk was not built by it. Dropping the undrawn record is
		// the safe direction: a drawn bird keeps its page.
		if _, drawn := s.byID[u.ID]; drawn {
			return nil, fmt.Errorf("id %q is both drawn and not drawn; "+
				"one URL cannot mean two birds (product.undrawnSpeciesAnswer)", u.ID)
		}
		s.undrawnByID[u.ID] = u
	}
	// Aliases, checked last so none can shadow an id. The ingest refuses a
	// code two species share; a dataset with one was not built by it.
	alias := func(a, id string) error {
		_, drawn := s.byID[a]
		_, undrawn := s.undrawnByID[a]
		if prev, dup := s.aliasOf[a]; drawn || undrawn || (dup && prev != id) {
			return fmt.Errorf("code %q answers for more than one species (product.ebirdLink)", a)
		}
		s.aliasOf[a] = id
		return nil
	}
	for i := range ds.Species {
		for _, a := range ds.Species[i].CodeAliases {
			if err := alias(a, ds.Species[i].ID); err != nil {
				return nil, err
			}
		}
	}
	for i := range ds.Undrawn {
		for _, a := range ds.Undrawn[i].CodeAliases {
			if err := alias(a, ds.Undrawn[i].ID); err != nil {
				return nil, err
			}
		}
	}
	// ds.Families is already in AviList's taxonomic sequence; preserve it
	// rather than alphabetizing, which is the order every field guide uses.
	drawn := map[string]bool{}
	for i := range s.ds.Species {
		drawn[s.ds.Species[i].Family] = true
	}
	for _, f := range ds.Families {
		// A family every one of whose birds is off the home page is not
		// offered: a control that selects nothing is noise (product.escapedBirdsListed).
		if !drawn[f.Name] {
			continue
		}
		s.fams = append(s.fams, familyOption{
			Name: f.Name, Common: f.Common, Color: f.Color, TextColor: f.TextColor,
			Order: f.Order, OrderCommon: f.OrderCommon,
		})
	}

	s.genusFamily = make(map[string]string)
	famGenusSpp := make(map[string]map[string][]*dataset.Species)
	for i := range s.ds.Species {
		sp := &s.ds.Species[i]
		g := genusOf(sp)
		if g == "" {
			continue
		}
		s.genusFamily[g] = sp.Family
		if famGenusSpp[sp.Family] == nil {
			famGenusSpp[sp.Family] = make(map[string][]*dataset.Species)
		}
		famGenusSpp[sp.Family][g] = append(famGenusSpp[sp.Family][g], sp)
	}
	totalRecs := func(sp *dataset.Species) int64 {
		var n int64
		for _, c := range sp.RegionCounts {
			n += c
		}
		return n
	}
	s.familyGenera = make(map[string][]genusEntry, len(famGenusSpp))
	for fam, gmap := range famGenusSpp {
		entries := make([]genusEntry, 0, len(gmap))
		for g, spp := range gmap {
			sort.Slice(spp, func(i, j int) bool {
				ci, cj := totalRecs(spp[i]), totalRecs(spp[j])
				if ci != cj {
					return ci > cj
				}
				return spp[i].ID < spp[j].ID
			})
			entries = append(entries, buildGenusEntry(g, spp))
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Name < entries[j].Name
		})
		s.familyGenera[fam] = entries
	}

	assets, err := fs.Sub(assetFS, "static")
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(s.boundariesData)
	s.boundaryURL = "/boundaries/" + hex.EncodeToString(sum[:8]) + ".json"
	if s.placeMapData = buildPlaceMapJSON(s.rangeMap, s.regions); len(s.placeMapData) > 0 {
		msum := sha256.Sum256(s.placeMapData)
		s.placeMapURL = "/boundaries/map-" + hex.EncodeToString(msum[:8]) + ".json"
	}
	if s.subBoundaryFS != nil {
		csum, err := subBoundariesHash(s.subBoundaryFS, s.subBoundaryDir)
		if err != nil {
			return nil, err
		}
		s.countyBoundaryPrefix = "/boundaries/" + csum + "/"
	}
	s.routes = []route{
		{"/static/", http.StripPrefix("/static/", staticFiles(assets))},
		{"/added", http.HandlerFunc(s.added)},
		{"/excluded", http.HandlerFunc(s.excluded)},
		// Both the exact path and the subtree, so the bare name serves the
		// guides' index instead of a 301 to it.
		{"/docs", http.HandlerFunc(s.document)},
		{"/docs/", http.HandlerFunc(s.document)},
		{"/birds.json", http.HandlerFunc(s.nextBirds)},
		{"/places.json", http.HandlerFunc(s.nextPlaces)},
		{"/genera.json", http.HandlerFunc(s.nextGenera)},
		{"/boundaries/", http.HandlerFunc(s.boundaries)},
		{"/robots.txt", http.HandlerFunc(robots)},
		{"/species/", http.HandlerFunc(s.detail)},
		{"/", http.HandlerFunc(s.next)},
	}
	for _, rt := range s.routes {
		s.mux.Handle(rt.pattern, rt.handler)
	}
	return s, nil
}

// route is one pattern the server answers. Kept as a list, not only
// registered, because the checks enumerate every route to find every web page
// WCAG applies to (tech.webPages), and a ServeMux cannot list its patterns.
type route struct {
	pattern string
	handler http.Handler
}

// options are the user's current selections, all carried in the query string so
// that any view is a shareable URL.
type options struct {
	Metric view.Metric
	// Step is product.sectionThresholdDefault's section-step percentage, used by the three size
	// metrics. Frequency ignores it and bands by Decades instead.
	Step float64
	// Decades is how many orders of magnitude a frequency section spans
	// (product.orderByFrequency): 1 for "1 in 100 to 1 in 999", 2 for a band four times wider.
	// A separate field rather than an overloaded Step, because one float
	// meaning "15 percent" in three views and "one decade" in a fourth is
	// the kind of thing that reads fine and divides wrong.
	Decades int
	// Families holds the explicitly named families. HasSelection says the
	// address names the parameter at all; the home page reads an empty
	// selection as all (nextOptions).
	Families     map[string]bool
	HasSelection bool
	// Genuses holds the explicitly named genuses (decisions.genusFilters).
	// HasGenuses says whether any genus parameter was named.
	Genuses    map[string]bool
	HasGenuses bool
	// Regions and HasRegions draw the same distinction for product.regionAndMonthFilter's filter.
	Regions    map[string]bool
	HasRegions bool
	RegionsCat *region.Catalog
	// Counties is where a chosen county's records are read, apart from the species; nil without
	// -counties (decisions.countiesServedApart).
	Counties *countyView
	// Months and HasMonths draw the same distinction over the twelve
	// (product.regionAndMonthFilter, decisions.monthPresence). Indexed 0 to 11, January first.
	Months    map[int]bool
	HasMonths bool
	// Habitats and Niches are product.habitatAndDietFilters's categorical filters, and draw the same
	// distinction. A species matches when ANY of its
	// assignments is selected: a bird of two habitats is in both, and
	// requiring all of them would mean selecting two habitats returned only
	// birds that use both, which is not what picking two places asks for.
	Habitats    map[string]bool
	HasHabitats bool
	Niches      map[string]bool
	HasNiches   bool
	// Common keeps only birds at least 1 in Common of the observations in the regions and months in
	// view; zero keeps every bird (product.reportingFrequencyFilter).
	Common int
	// Query narrows the main list to birds whose search text matches it
	// (product.nextView, decisions.textFilterFromFindBox). Empty when unset
	// or containing no searchable characters.
	Query   string
	Metric3 bool // imperial when false

	// Locale selects which English name is served (product.englishNameChoice). North American is
	// the default: this is an ABA-area dataset and Dovekie is what its reader
	// calls that bird.
	Locale dataset.Locale
}

func parseOptions(r *http.Request) options {
	q := r.URL.Query()
	o := options{Metric: view.ByLength, Step: view.DefaultStepPercent, Decades: 1,
		Locale: dataset.LocaleNA, Families: map[string]bool{}, Genuses: map[string]bool{}, Regions: map[string]bool{},
		Months:   map[int]bool{},
		Habitats: map[string]bool{}, Niches: map[string]bool{}}
	switch view.Metric(q.Get("by")) {
	case view.ByWingspan:
		o.Metric = view.ByWingspan
	case view.ByMass:
		o.Metric = view.ByMass
	case view.ByBill:
		o.Metric = view.ByBill
	case view.ByTail:
		o.Metric = view.ByTail
	case view.ByFrequency:
		o.Metric = view.ByFrequency
	case view.ByTaxonomy:
		o.Metric = view.ByTaxonomy
	}
	// One `step` parameter, read differently by the two sectioning rules
	// (decisions.frequencyMetric): under Frequency it is a band width in
	// orders of magnitude, so the value is 10 or 100 rather than a
	// percentage -- and 10 is a legal percentage too, which is why the metric
	// decides first instead of the range of the number.
	if o.Metric == view.ByFrequency {
		if v := q.Get("step"); v == "100" {
			o.Decades = 2
		}
	} else if v, err := strconv.ParseFloat(q.Get("step"), 64); err == nil && v >= 2 && v <= 100 {
		o.Step = v
	}
	o.Metric3 = q.Get("units") == "metric"
	switch q.Get("freq") {
	case "100":
		o.Common = 100
	case "1000":
		o.Common = 1000
	case "10000":
		o.Common = 10000
	}
	// Recognize the non-default: writing this the other way round disables
	// the setting the moment the default moves.
	if dataset.Locale(q.Get("names")) == dataset.LocaleWorld {
		o.Locale = dataset.LocaleWorld
	}
	_, o.HasSelection = q["family"]
	for _, f := range q["family"] {
		if f != "" {
			o.Families[f] = true
		}
	}
	_, o.HasGenuses = q["genus"]
	for _, g := range q["genus"] {
		if g != "" {
			o.Genuses[g] = true
		}
	}
	_, o.HasHabitats = q["habitat"]
	for _, v := range q["habitat"] {
		if v != "" {
			o.Habitats[v] = true
		}
	}
	_, o.HasNiches = q["niche"]
	for _, v := range q["niche"] {
		if v != "" {
			o.Niches[v] = true
		}
	}
	_, o.HasRegions = q["region"]
	o.Regions = resolveRegions(defaultNA, q["region"])
	_, o.HasMonths = q["month"]
	for _, m := range q["month"] {
		// "Jun", not 6: a month number in a URL is off by one as often as
		// not, and an unknown abbreviation is dropped as a region slug is.
		if i, ok := month.Index(m); ok {
			o.Months[i] = true
		}
	}
	if raw := strings.TrimSpace(q.Get("q")); normalizeSearch(raw) != "" {
		o.Query = raw
	}
	return o
}

var defaultNA = region.NorthAmerica()

func (o options) regCat() *region.Catalog {
	if o.RegionsCat != nil {
		return o.RegionsCat
	}
	return defaultNA
}

func resolveRegions(cat *region.Catalog, slugs []string) map[string]bool {
	out := make(map[string]bool)
	for _, g := range slugs {
		// A URL carries a land region's GADM code or a sea box's name; everything
		// downstream works in region ids, so translate here and nowhere else
		// (decisions.regionCodesFromData). A retired value still reads, though the
		// home page redirects it first. An unknown value is dropped rather than guessed at.
		if rg, ok := cat.BySlug(g); ok {
			out[rg.ID] = true
		} else if rg, ok := cat.Retired(g); ok {
			out[rg.ID] = true
		}
	}
	return out
}

func (s *server) optionsFor(r *http.Request) options {
	opt := parseOptions(r)
	opt.Counties = s.counties
	opt.RegionsCat = s.regions
	opt.Regions = resolveRegions(s.regions, r.URL.Query()["region"])
	return opt
}

func (s *server) nextOptions(r *http.Request) options {
	opt := nextOptions(r)
	opt.Counties = s.counties
	opt.RegionsCat = s.regions
	opt.Regions = resolveRegions(s.regions, r.URL.Query()["region"])
	opt.HasRegions = len(opt.Regions) > 0
	return opt
}

// tile is one rendered species. The three footer metrics are formatted here
// rather than in the template: a template that does its own arithmetic cannot
// see the unit toggle, which is exactly how the footer came to ignore it.
type tile struct {
	S *dataset.Species
	// Name is the species' English name in the reader's chosen locale,
	// resolved once here so no template has to know about locales (product.englishNameChoice).
	Name    string
	Geom    view.Geometry
	Box     view.Box
	Length  string
	Wing    string
	MassStr string
	// BillStr, TailStr, and ChordStr complete the tile's measurement lines
	// (product.tileContents); ChordStr is empty when the chord is unknown.
	BillStr  string
	TailStr  string
	ChordStr string
	// InnerStr is the crossbar between the chord ticks, the wingspan less two
	// chords, and InnerWhy its tooltip; empty where the chords meet
	// (product.labeledDetailDiagram, decisions.innerSpanDerived).
	InnerStr, InnerWhy string
	// Commonest is the share line: where the bird is the biggest part of
	// what gets recorded, and how big a part (product.shareOfRecords). Nil when unknown.
	Commonest *shareCell
	// SameAs names the other drawn species with the same measurements
	// (product.borrowedMeasurementsSaySo). Outside Commonest, because it is about the drawing and must
	// show whether or not there is a count.
	SameAs []seam
	// ExtinctNote marks extinct, possibly extinct, and extinct-in-the-wild birds in the tile notes
	// rather than as a second badge, preserving product.tileContents's single-badge rule
	// (decisions.worldwideSpeciesScope).
	ExtinctNote *seam

	// WingModeled drives the crossbar split: the inner span is dashed only when
	// the wingspan is modeled (product.measuredVersusModeled).
	WingModeled bool

	// TopOffset centers the bird vertically in its box (product.tileContents).
	TopOffset float64

	// MassCube is the bird's mass drawn as water: one face of the cube of
	// water that weighs the same (product.labeledDetailDiagram, decisions.massAsWaterCube). Side zero means none.
	MassCube massCube

	// DetailURL is the tile's own link. Built in Go rather than in the
	// template so it carries the units and names the species page draws with
	// (product.nextView).
	DetailURL template.URL

	// PinURL pins the bird on the home page, or unpins it when Pinned
	// (product.nextView). Empty everywhere else.
	PinURL template.URL
	Pinned bool
	// Anchor is this tile's fragment id, which the pinned list links to.
	Anchor string
	// EBirdURL is the species' eBird page, or empty when it has no eBird
	// code and the tile shows no link (product.ebirdLink).
	EBirdURL string
	// MassLabel is the drawing's one label, the mass beside its cube
	// (product.tileContents); nil when there is no cube.
	MassLabel *massLabel
	// Big is the species page's tile: the same tile, larger, whose first
	// measurement line also carries head, neck, and body (product.tileOpensDetail, product.labeledDetailDiagram).
	Big                       bool
	HeadStr, NeckStr, BodyStr string

	// Genus is the first word of the scientific name, and Epithet is the remainder (decisions.genusFilters).
	Genus       string
	Epithet     string
	FamilyURL   template.URL
	GenusURL    template.URL
	FamilyOn    bool
	GenusOn     bool
	FamilyTitle string
	GenusTitle  string
}

// ebirdURL is the species' page on eBird, by the eBird code it carries from
// AviList, or "" for a species with none (product.ebirdLink).
func ebirdURL(sp *dataset.Species) string {
	if sp.SpeciesCode == "" {
		return ""
	}
	return "https://ebird.org/species/" + url.PathEscape(sp.SpeciesCode)
}

// ebirdMapURL is the species' interactive range map on eBird, or "" for a
// species without an eBird code (decisions.speciesPageRegionListAndMap).
func ebirdMapURL(sp *dataset.Species) string {
	if sp.SpeciesCode == "" {
		return ""
	}
	return "https://ebird.org/map/" + url.PathEscape(sp.SpeciesCode)
}

// massLabel is the mass named beside its cube (product.tileContents). It is page text laid over
// the drawing, not SVG text, so it keeps the measurement lines' size at any
// width (tech.textSizeFloor); Left and Bottom place it, in percent of the drawing's width and
// height, so it follows the cube as the drawing scales.
type massLabel struct {
	Value, Title string
	Est          bool
	Left, Bottom float64
}

// genusEntry summarizes one genus for the Family popover and /genera.json
// (decisions.genusFilters).
type genusEntry struct {
	Name          string
	Count         int
	DescNA, DescW string
	TipNA, TipW   string
}

func (g genusEntry) desc(loc dataset.Locale) string {
	if loc == dataset.LocaleWorld {
		return g.DescW
	}
	return g.DescNA
}

func (g genusEntry) tip(loc dataset.Locale) string {
	if loc == dataset.LocaleWorld {
		return g.TipW
	}
	return g.TipNA
}

func buildGenusEntry(name string, spp []*dataset.Species) genusEntry {
	formatDesc := func(loc dataset.Locale) string {
		top := spp[0].Name(loc)
		if len(spp) == 1 {
			return top
		}
		return top + " (+" + strconv.Itoa(len(spp)-1) + ")"
	}
	formatTip := func(loc dataset.Locale) string {
		n := len(spp)
		show := n
		if show > 5 {
			show = 5
		}
		names := make([]string, show)
		for i := 0; i < show; i++ {
			names[i] = spp[i].Name(loc)
		}
		s := strings.Join(names, ", ")
		if n > show {
			s += ", ... (" + strconv.Itoa(n) + " species)"
		}
		return s
	}
	return genusEntry{
		Name:   name,
		Count:  len(spp),
		DescNA: formatDesc(dataset.LocaleNA),
		DescW:  formatDesc(dataset.LocaleWorld),
		TipNA:  formatTip(dataset.LocaleNA),
		TipW:   formatTip(dataset.LocaleWorld),
	}
}

// nextGenera serves /genera.json for lazy-loading genus dropdowns inside the
// Family popover (decisions.genusFilters). Only multi-genus families are
// included because single-genus families omit the drill-down arrow.
func (s *server) nextGenera(w http.ResponseWriter, r *http.Request) {
	loc := dataset.LocaleNA
	if dataset.Locale(r.URL.Query().Get("names")) == dataset.LocaleWorld {
		loc = dataset.LocaleWorld
	}
	out := make(map[string][][3]string, len(s.familyGenera))
	for fam, entries := range s.familyGenera {
		if len(entries) <= 1 {
			continue
		}
		rows := make([][3]string, len(entries))
		for i, g := range entries {
			rows[i] = [3]string{g.Name, g.desc(loc), g.tip(loc)}
		}
		out[fam] = rows
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	json.NewEncoder(w).Encode(out)
}

// genusOf returns the genus (first word) of a species' scientific name (decisions.genusFilters).
func genusOf(sp *dataset.Species) string {
	g, _, _ := strings.Cut(sp.ScientificName, " ")
	return g
}

// newTile builds the tile both pages draw (product.tileContents, product.tileOpensDetail) for a bird
// laid out as g in box: its measurements in the units u, the cube and its
// label, and the eBird link. The home page adds its links and the share; the
// species page makes it Big.
func newTile(sp *dataset.Species, g view.Geometry, box view.Box, u units, loc dataset.Locale) tile {
	genus, epithet, _ := strings.Cut(sp.ScientificName, " ")
	t := tile{
		S: sp, Name: sp.Name(loc), Geom: g, Box: box,
		TopOffset:   (box.H - g.TotalHeight()) / 2,
		MassCube:    newMassCube(sp, box.H, g.PxPerMm),
		WingModeled: sp.Wingspan.Prov.Kind == dataset.Modeled,
		Length:      u.format(sp.TotalLength.Value, view.ByLength),
		Wing:        u.format(sp.Wingspan.Value, view.ByWingspan),
		MassStr:     u.format(sp.Mass.Value, view.ByMass),
		BillStr:     u.format(sp.Segments.Bill.Value, view.ByLength),
		TailStr:     u.format(sp.Segments.Tail.Value, view.ByLength),
		HeadStr:     u.format(sp.Segments.Head.Value, view.ByLength),
		NeckStr:     u.format(sp.Segments.Neck.Value, view.ByLength),
		BodyStr:     u.format(sp.Segments.Body.Value, view.ByLength),
		EBirdURL:    ebirdURL(sp),
		Genus:       genus,
		Epithet:     epithet,
	}
	// The chord is left out where it is unknown (product.tileContents).
	if sp.WingChord.Value > 0 {
		t.ChordStr = u.format(sp.WingChord.Value, view.ByLength)
	}
	if mm, ok := innerSpan(sp); ok {
		t.InnerStr, t.InnerWhy = u.format(mm, view.ByLength), defined("Inner", innerSpanWhy(sp))
	}
	// Right of the cube, its baseline on the cube's foot (decisions.tileMeasurementLines).
	if c := t.MassCube; c.Side > 0 {
		t.MassLabel = &massLabel{
			Value:  t.MassStr,
			Title:  defined("Mass", provenanceTip(sp.Mass.Prov, sp.ScientificName)),
			Est:    sp.Mass.Prov.Kind != dataset.Measured,
			Left:   100 * (c.X + c.Side + c.Depth + 6) / box.W,
			Bottom: 100 * (box.H - (c.Y + c.Side)) / box.H,
		}
	}
	if lbl := dataset.ExtinctLabel(sp.Extinct); lbl != "" {
		t.ExtinctNote = &seam{
			Text:  lbl,
			Title: "AviList v2025b records this species as " + strings.ToLower(lbl) + ".",
		}
	}
	return t
}

// innerSpan is the crossbar between the chord ticks, the wingspan less two chords, in mm; false
// where twice the chord reaches the wingspan, the same rule by which view.Layout draws the bar
// whole (product.labeledDetailDiagram, decisions.innerSpanDerived).
func innerSpan(sp *dataset.Species) (float64, bool) {
	c := sp.WingChord.Value
	if c <= 0 || 2*c >= sp.Wingspan.Value {
		return 0, false
	}
	return sp.Wingspan.Value - 2*c, true
}

// innerSpanWhy says how the inner span is derived and from what, for its tooltip and its row in
// the measurements table: it is never a measurement (product.labeledDetailDiagram).
func innerSpanWhy(sp *dataset.Species) string {
	from := func(m dataset.Metric) string {
		if m.Prov.Kind == dataset.Modeled {
			return ", " + provenanceTip(m.Prov, sp.ScientificName)
		}
		src := m.Prov.Source
		if src == "" {
			src = "a published source"
		}
		if m.Prov.Kind == dataset.NearMatch && m.Prov.SourceTaxon != "" {
			src += ", measured on " + m.Prov.SourceTaxon
		}
		return ", from " + src
	}
	return "derived: the wingspan" + from(sp.Wingspan) + "; less two wing chords" + from(sp.WingChord)
}

// tileAnchor is the fragment id of one tile. Declared once because the href
// and the element's id must agree, and they are written in different files.
func tileAnchor(id string) string { return "s-" + id }

// sectionView is one tier as the histogram reads it: its number, its range
// as written, and how many birds it holds.
type sectionView struct {
	Index    int
	Min, Max string
	Count    int
	// Note replaces the range where there is no range to state: the birds
	// with no records in the regions selected have no ratio and so no tier
	// (product.orderByFrequency).
	Note string
}

// frequencyBand labels a decade section (product.orderByFrequency).
//
// The label states the BAND, not the extremes of the birds in it: a tier
// reading "1 in 1,000 - 1 in 9,999" means the same thing on every page,
// where "1 in 1,184 - 1 in 9,781" would be a different pair of numbers under
// every region filter and would invite a reader to compare two tiers that
// are not the same tier. product.sectionHeadersStateRange asks for the range the section covers, and
// under this rule the band IS that range.
func frequencyBand(min, max float64, decades int) (lo, hi, note string) {
	if math.IsInf(min, 1) {
		return "", "", "No records in the regions selected"
	}
	k := int(math.Floor(math.Log10(min)))
	if decades > 1 {
		k -= ((k % decades) + decades) % decades
	}
	start := math.Pow(10, float64(k))
	end := view.Decade(min, decades) - 1
	// The last band runs off the end of the data rather than to a boundary
	// nothing reaches, so it says so instead of naming an empty ceiling.
	if math.IsInf(max, 1) || end > 1e12 {
		return "1 in " + comma(int64(start)), "", ""
	}
	return "1 in " + comma(int64(start)), "1 in " + comma(int64(end)), ""
}

// tileBox is the drawing area for one diagram. Roughly 2.6:1, because a
// to-scale wingspan runs up to ~2.5x body length and product.crossbarAtVerticalScale draws it at the
// vertical scale rather than shrinking it to fit.
var tileBox = view.Box{W: 380, H: 148}

// filterSpecies applies every filter the address carries to the home page's
// birds, and returns the ones every active filter admits, in dataset order,
// with the families selected (product.filtersCompose, product.nextView).
func (s *server) filterSpecies(opt options) ([]*dataset.Species, map[string]bool) {
	// No family named selects every family.
	selected := opt.Families
	if !opt.HasSelection {
		selected = make(map[string]bool, len(s.fams))
		for _, f := range s.fams {
			selected[f.Name] = true
		}
	}
	// Family and Genus: nothing selected means every family and genus.
	// When either or both are selected, a species matches if its family
	// is selected or its genus is selected (decisions.genusFilters).
	inTaxon := func(sp *dataset.Species) bool {
		if !opt.HasSelection && !opt.HasGenuses {
			return true
		}
		if opt.HasSelection && opt.Families[sp.Family] {
			return true
		}
		if opt.HasGenuses && opt.Genuses[genusOf(sp)] {
			return true
		}
		return false
	}
	// Region works the same way, and composes with family (product.filtersCompose): a bird is
	// shown when every active filter admits it.
	inRegion := func(sp *dataset.Species) bool {
		if !opt.HasRegions {
			return true
		}
		for _, id := range sp.Regions {
			if opt.Regions[id] {
				return true
			}
		}
		// A chosen county is read from the counties, held apart from the species (decisions.countiesServedApart).
		for id := range opt.Regions {
			if e, ok := opt.Counties.entry(sp, id); ok && !e.Below() {
				return true
			}
		}
		return false
	}
	// Months narrow the list as every other filter does (product.regionAndMonthFilter, decisions.monthPresence).
	// A species is shown when SOME selected region admits it in SOME
	// selected month, which is the same "any" the region and habitat
	// filters use: picking two places asks for birds in either.
	allMonths := !opt.HasMonths || len(opt.Months) == month.Count
	// shown says whether a species listed in a region is there in a selected month, given its
	// months there, the region's monthly totals, and the months eBird withholds it there.
	shown := func(months, totals [12]int64, withheld [12]bool) bool {
		// A month eBird withholds this species here is missing by
		// policy, so it is not judged: the species is shown, and its
		// tile says why (decisions.ebirdSilenceNotAbsence). Painted Bunting was hidden from
		// Florida in January this way -- eBird publishes none of its
		// Florida records from October to March.
		for m := range withheld {
			if withheld[m] && opt.Months[m] {
				return true
			}
		}
		in, ok := month.Present(months, totals)
		if !ok {
			// Too thin to say when. Shown in every month rather than
			// hidden from any, and the tile says so (decisions.monthPresence).
			return true
		}
		for m := range in {
			if in[m] && opt.Months[m] {
				return true
			}
		}
		return false
	}
	inMonth := func(sp *dataset.Species) bool {
		if allMonths {
			return true
		}
		for i, id := range sp.Regions {
			if opt.HasRegions && !opt.Regions[id] {
				continue
			}
			if i >= len(sp.RegionMonths) {
				continue
			}
			if shown(sp.RegionMonths[i], s.ds.RegionMonthlyTotals[id], sp.WithheldIn(id)) {
				return true
			}
		}
		for id := range opt.Regions {
			e, ok := opt.Counties.entry(sp, id)
			if !ok || e.Below() {
				continue
			}
			ct, _ := opt.Counties.county(id)
			if shown(e.Monthly(), ct.Monthly, e.Withheld()) {
				return true
			}
		}
		return false
	}
	// Habitat and niche compose the same way (product.habitatAndDietFilters, product.filtersCompose). A species
	// matches when ANY of its assignments is selected, and the assignment's
	// origin is irrelevant here: a habitat BirdView added is still a habitat
	// the bird uses, and filtering it out would make the addition pointless.
	anyAssigned := func(as []dataset.Assignment, want map[string]bool, active bool) bool {
		if !active {
			return true
		}
		for _, a := range as {
			if want[a.Value] {
				return true
			}
		}
		return false
	}
	// Reporting frequency: at least 1 in Common of the observations in the regions and months in view, the
	// share each tile states (product.reportingFrequencyFilter).
	common := func(sp *dataset.Species) bool {
		if opt.Common == 0 {
			return true
		}
		num, den := shareIn(sp, s.ds, opt)
		return den > 0 && num*int64(opt.Common) >= den
	}
	// A bird is in the chosen habitats when any of its habitats, AVONET's or BirdView's, is one.
	inHabitat := func(sp *dataset.Species) bool {
		if !opt.HasHabitats {
			return true
		}
		for _, a := range sp.Habitats {
			if opt.Habitats[a.Value] {
				return true
			}
		}
		return false
	}
	matchesQuery := func(sp *dataset.Species) bool {
		if opt.Query == "" {
			return true
		}
		return searchMatches(s.search[sp.ID], opt.Query)
	}
	var filtered []*dataset.Species
	for i := range s.ds.Species {
		sp := &s.ds.Species[i]
		if inTaxon(sp) && inRegion(sp) && inMonth(sp) &&
			inHabitat(sp) &&
			anyAssigned(sp.Niches, opt.Niches, opt.HasNiches) && common(sp) && matchesQuery(sp) {
			filtered = append(filtered, sp)
		}
	}
	return filtered, selected
}

type detailData struct {
	S *dataset.Species
	// Name is the species' English name in the reader's locale (product.englishNameChoice).
	Name    string
	Metrics []metricRow
	// Categories is every group the bird is sorted into, with who decided
	// each (product.categoryProvenance).
	Categories []categoryRow
	// SameAs names the other drawn species with the same measurements
	// (product.borrowedMeasurementsSaySo).
	SameAs []seam
	Opt    options
	// Home is the home page with the address's settings, where Back goes
	// from a shared link or without JavaScript (product.nextView).
	Home template.URL

	// EBirdURL and EBirdMapURL are empty when the species has no eBird code, and
	// the template then renders nothing at all rather than a placeholder
	// (product.ebirdLink, decisions.speciesPageRegionListAndMap).
	EBirdURL    string
	EBirdMapURL string

	// FoldNote explains why a folded-neck bird's figure is shorter than its total length, with
	// its own numbers; empty for a bird drawn at full extent (product.labeledDetailDiagram).
	FoldNote string

	// Tile is the species page's tile: the home page's, larger (product.tileOpensDetail).
	Tile tile

	// ReportMetrics and ReportCategories open a new issue about each table, filled in; empty
	// with no tracker set (product.reportDataIssue).
	ReportMetrics, ReportCategories template.URL
}

type metricRow struct {
	Label, Value, Kind, Detail string
	Errata                     bool
}

func (s *server) detail(w http.ResponseWriter, r *http.Request) {
	wanted := strings.TrimPrefix(r.URL.Path, "/species/")
	sp, ok := s.byID[wanted]
	if !ok {
		// A bird the derivation classified and left out of scope gets a page
		// naming it and the measured reason, at 404 (product.undrawnSpeciesAnswer, decisions.speciesUrlOutlivesSpecies). Anything
		// else gets the bare 404: this page is for a bird BirdView knows of
		// and chose not to draw, and it would be a fabrication for a typo.
		if u, known := s.undrawnByID[wanted]; known {
			s.undrawn(w, r, u)
			return
		}
		// Another of the species' codes: the page lives at its own
		// (product.ebirdLink, tech.stableUrls).
		if id, known := s.aliasOf[wanted]; known {
			to := "/species/" + id
			if r.URL.RawQuery != "" {
				to += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, to, http.StatusMovedPermanently)
			return
		}
		http.NotFound(w, r)
		return
	}
	opt := s.optionsFor(r)
	// The home page's tile, larger (product.tileOpensDetail): the same box, drawn to the bird's
	// own scale, so the bird is as large as the view allows whatever scale
	// the home page drew it at. Beside a swan a small bird is a few pixels
	// tall by design, and carrying that into the one view devoted to it would
	// leave nothing to look at. The page's CSS sets the tile's width.

	// A detail page compares nothing, so the bird is its own scope and the
	// unit is whichever suits it.
	one := unitsFor(opt.Metric3, sp.Mass.Value)
	rows := []metricRow{
		row("Total length", sp.TotalLength, view.ByLength, one),
		row("Wingspan", sp.Wingspan, view.ByWingspan, one),
		row("Wing chord", sp.WingChord, view.ByLength, one),
	}
	if mm, ok := innerSpan(sp); ok {
		// The tile calls it Inner; the table has room to say what (decisions.innerSpanDerived).
		rows = append(rows, metricRow{Label: "Inner span", Value: one.format(mm, view.ByLength),
			Kind: "derived", Detail: innerSpanWhy(sp)})
	}
	rows = append(rows, []metricRow{
		row("Mass", sp.Mass, view.ByMass, one),
		row("Bill", sp.Segments.Bill, view.ByLength, one),
		row("Head", sp.Segments.Head, view.ByLength, one),
		row("Neck", sp.Segments.Neck, view.ByLength, one),
		row("Body", sp.Segments.Body, view.ByLength, one),
		row("Tail", sp.Segments.Tail, view.ByLength, one),
	}...)
	// Each row says what it measures before where it came from (product.everydayDefinitions).
	for i := range rows {
		name := rows[i].Label
		switch name {
		case "Total length":
			name = "Length"
		case "Wing chord":
			name = "Chord"
		case "Inner span":
			name = "Inner"
		}
		rows[i].Detail = defined(name, rows[i].Detail)
	}
	t := newTile(sp, view.Layout(sp, sp.TotalLength.Value, sp.Wingspan.Value, tileBox), tileBox, one, opt.Locale)
	t.Big = true
	t.Commonest = s.shareWithSeams(sp, opt)
	t.FamilyURL = s.familyToggle(r.URL.Query(), sp.Family)
	t.GenusURL = s.genusToggle(r.URL.Query(), sp.Family, t.Genus)
	t.FamilyTitle = "Filter by " + sp.Family
	t.GenusTitle = "Filter by " + t.Genus

	cats := s.categories(sp, opt)
	var mlines, clines []string
	for _, m := range rows {
		mlines = append(mlines, fmt.Sprintf("%s: %s (%s)", m.Label, m.Value, m.Kind))
	}
	label := ""
	for _, c := range cats {
		if c.Label != "" {
			label = c.Label
		}
		clines = append(clines, fmt.Sprintf("%s: %s (%s)", label, c.Value, c.Origin))
	}
	s.render(w, "detail.html", detailData{
		S: sp, Name: t.Name, Tile: t,
		Metrics: rows, Categories: cats, Opt: opt, Home: homeLink(r),
		EBirdURL: t.EBirdURL, EBirdMapURL: ebirdMapURL(sp),
		SameAs:           s.sameMeasurements(sp, opt.Locale),
		FoldNote:         foldNote(sp, t.Geom, one),
		ReportMetrics:    s.reportURL(r, t.Name, sp.ScientificName, "measurements", mlines),
		ReportCategories: s.reportURL(r, t.Name, sp.ScientificName, "categories", clines),
	})
}

// reportURL opens a new issue in the tracker about one table on a species page, its title naming
// the bird and the table (product.reportDataIssue).
func (s *server) reportURL(r *http.Request, name, scientific, table string, lines []string) template.URL {
	return s.issueURL(r, fmt.Sprintf("Data issue: %s (%s) %s", name, scientific, table),
		"The "+table+" as shown", lines)
}

// issueURL opens a new issue in the tracker with its body filled in: the page's address, a place for
// the reader's words, the lines given under the heading about, and the versions the data and the
// server were built from (product.reportDataIssue). An empty title is left to the reader. It is
// empty with no tracker set; checkFeedback has made sure any tracker set can be filled in.
func (s *server) issueURL(r *http.Request, title, about string, lines []string) template.URL {
	if s.feedback == "" {
		return ""
	}
	base := strings.TrimSuffix(s.feedback, "/")
	scheme, host := "http", r.Host
	if r.TLS != nil {
		scheme = "https"
	}
	if s.canonical != "" {
		scheme, host = "https", s.canonical
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**Page:** %s://%s%s\n\n", scheme, host, r.URL.RequestURI())
	b.WriteString("**What is wrong, and a source if you have one:**\n\n\n\n")
	fmt.Fprintf(&b, "**%s:**\n\n", about)
	for _, l := range lines {
		// A row as long as a continent's regions would push the address past what the tracker
		// accepts; the page's address carries the rest.
		if r := []rune(l); len(r) > reportLineMax {
			l = string(r[:reportLineMax]) + "… (shortened; see the page)"
		}
		b.WriteString("- " + l + "\n")
	}
	b.WriteString("\n**Built from:**\n\n")
	keys := make([]string, 0, len(s.ds.SourceVersions))
	for k := range s.ds.SourceVersions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "- %s: %s\n", k, s.ds.SourceVersions[k])
	}
	rev := s.revision
	if rev == "" {
		rev = "not recorded"
	}
	fmt.Fprintf(&b, "- BirdView server: %s\n", rev)
	q := url.Values{}
	if title != "" {
		q.Set("title", title)
	}
	q.Set("body", b.String())
	return template.URL(base + "/new?" + q.Encode())
}

// githubIssues is a GitHub repository's issue list, the one kind of tracker a link can fill in.
var githubIssues = regexp.MustCompile(`^https://github\.com/[\w.-]+/[\w.-]+/issues/?$`)

// checkFeedback refuses a tracker setting that is not a GitHub issue list: every report link opens
// a filled-in issue, and no other tracker can be filled in from a link (product.reportDataIssue).
func checkFeedback(v string) error {
	if v != "" && !githubIssues.MatchString(v) {
		return fmt.Errorf("-feedback %q is not a GitHub issue list (https://github.com/<owner>/<repo>/issues); "+
			"report links must open a filled-in issue (product.reportDataIssue)", v)
	}
	return nil
}

// reportLineMax is the longest table row a report quotes in full.
const reportLineMax = 400

// revision is set at link time, -ldflags "-X main.revision=<commit>", by the image build from the
// REVISION file the deploy writes (tech.imageRecordsRevision).
var revision string

// buildRevision is the commit the server was built from: the one linked in, else the one the Go
// toolchain recorded from a checkout, or "" when there is neither, as in an image built without a
// REVISION file.
func buildRevision() string {
	if r := strings.TrimSpace(revision); r != "" {
		if len(r) > 12 {
			r = r[:12]
		}
		return r
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, dirty := "", false
	for _, st := range info.Settings {
		switch st.Key {
		case "vcs.revision":
			rev = st.Value
		case "vcs.modified":
			dirty = st.Value == "true"
		}
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if rev != "" && dirty {
		rev += " (modified)"
	}
	return rev
}

// foldNote is the sentence that explains a folded neck on the detail page, or "" when the neck is
// drawn straight. The figure of a folded-neck bird spans less height than its total length
// (decisions.foldedNeckAsS), and the page labels that total length beneath it, so without this a
// careful reader sees two numbers that disagree.
func foldNote(sp *dataset.Species, g view.Geometry, u units) string {
	group := view.FoldedNeckGroup(sp.Family)
	if !g.NeckFolded || group == "" {
		return ""
	}
	return fmt.Sprintf("%s fly with the neck folded, so the %s neck is drawn as an S and the figure is "+
		"shorter than the bird's total length of %s.",
		group, u.format(sp.Segments.Neck.Value, view.ByLength), u.format(sp.TotalLength.Value, view.ByLength))
}

// undrawnData is the page for a bird the derivation rejected (product.undrawnSpeciesAnswer).
//
// The prose is assembled in Go rather than branched in the template, because
// the three verdicts say genuinely different things and a template that tries
// to interleave them ends up asserting the intersection — which for `absent`
// would be counts that were never measured.
type undrawnData struct {
	// Feedback opens a new issue about this bird, filled in; empty with no tracker set
	// (product.reportDataIssue).
	Feedback template.URL
	Home     template.URL
	Opt      options

	Name string
	// AlsoCalled is the other locale's English name, present only when it
	// differs. A reader who followed a stale link may have it under the other
	// one (product.englishNameChoice).
	AlsoCalled string
	U          *dataset.Undrawn
	// Verdict is the one-line answer, and Why the paragraph behind it.
	Verdict string
	Why     string
	// Evidence is the measured sentence, empty for verdicts that measure no counts.
	Evidence string
	// Note closes the Why section with what could change this verdict.
	Note string
}

// undrawn renders the page for a species the status table classified and
// scope rejected, at 404 (product.undrawnSpeciesAnswer, decisions.speciesUrlOutlivesSpecies).
//
// 404 and not 410: scope is regenerated from live occurrence data, so a bird
// that misses the recurrence bar on one run can clear it on the next, and
// "gone permanently" is a claim this derivation does not support.
//
// Verifies: product.undrawnSpeciesAnswer.
func (s *server) undrawn(w http.ResponseWriter, r *http.Request, u *dataset.Undrawn) {
	opt := s.optionsFor(r)
	name := u.Name(opt.Locale)
	other := u.Names[dataset.LocaleNA]
	if opt.Locale == dataset.LocaleNA {
		other = u.Names[dataset.LocaleWorld]
	}
	if other == name {
		other = ""
	}

	where := u.Region
	if rg, ok := s.regions.Get(u.Region); ok {
		where = rg.Name
	}
	// Both thresholds are read from the derivation rather than written out
	// here. A page quoting "three episodes across three years" beside a rule
	// that had moved to four would be a confident, checkable lie.
	bar := fmt.Sprintf("%d episodes across %d years", status.MinEpisodes, status.MinYears)
	recurs := fmt.Sprintf("%s episodes across %s years in %s, from %s records",
		comma(int64(u.Episodes)), comma(int64(u.Years)), where, comma(u.Records))

	d := undrawnData{
		Home: homeLink(r), Opt: opt,
		Name: name, AlsoCalled: other, U: u,
		Note: "This can change as more observations are published",
	}
	switch u.Status {
	case string(status.Vagrant):
		d.Verdict = "it has turned up, but it does not come back"
		d.Evidence = "Recorded in " + recurs + "."
		d.Why = "BirdView draws the birds whose records recur, at least " + bar +
			" in one region. This bird has not reached that."
	case string(status.Historical):
		d.Verdict = "its records recur, but they stopped"
		d.Evidence = "Recorded in " + recurs + ", the last of them on " + prettyDate(u.LastSeen) + "."
		d.Why = fmt.Sprintf("A bird last recorded more than %d years before the records "+
			"end is counted as historical, not present.", status.RecentYears)
	case "extinct":
		d.Verdict = "it is extinct, and AVONET carries no measurements for it"
		d.Why = "AviList v2025b lists this species as extinct. BirdView draws birds from AVONET's " +
			"published specimen measurements, and AVONET omits most extinct species."
		d.Note = "Drawing extinct species without AVONET rows requires an openly licensed specimen trait dataset"
	case "unmeasured":
		d.Verdict = "AVONET carries no measurements for it yet"
		if lbl := dataset.ExtinctLabel(u.Extinct); lbl != "" {
			d.Why = "AviList v2025b also lists this species as " + strings.ToLower(lbl) + ". "
		}
		d.Why += "BirdView draws birds from AVONET's published specimen measurements. " +
			"This species is recognized by AviList v2025b and has no matching row in AVONET v7."
		d.Note = "This can change when a newer trait dataset or taxonomic mapping is added"
	default:
		d.Verdict = "the open record holds nothing that can be measured"
		d.Why = "There are too few dated records of it, anywhere BirdView covers, to judge."
	}

	lines := []string{"Not drawn: " + d.Verdict + " (" + u.Status + ")"}
	if d.Evidence != "" {
		lines = append(lines, d.Evidence)
	}
	d.Feedback = s.issueURL(r, fmt.Sprintf("Data issue: %s (%s) not drawn", name, u.ScientificName),
		"What the page says about "+name+" ("+u.ScientificName+")", lines)

	// The body says what the status code says, and the status code is set
	// before a byte of it is written.
	w.WriteHeader(http.StatusNotFound)
	s.render(w, "undrawn.html", d)
}

// prettyDate turns an ISO date from the dataset into one a reader reads.
// Falls back to the input, which is already legible, rather than to a blank.
func prettyDate(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.Format("2 January 2006")
}

// homeLink is the home page with the request's settings (product.nextView).
func homeLink(r *http.Request) template.URL {
	return nextURL(r.URL.Query())
}

// massCube is the cube of water that weighs what the bird weighs, drawn in the
// lower-left in oblique projection (product.labeledDetailDiagram, decisions.massAsWaterCube).
//
// X,Y is the top-left of the FRONT FACE, and the face's base sits on the
// bottom of the drawing area in every diagram. That is what makes two cubes
// comparable at a glance: the projection grows up and to the right from a
// corner that never moves, so only the cube's size differs between birds.
type massCube struct {
	X, Y, Side, Depth float64
	Est               bool // mass not measured -- dashed, per product.measuredVersusModeled
	Title             string
}

// massCubeDepth is the oblique projection's depth, as a fraction of the side,
// offset at 45 degrees.
//
// Cabinet projection's conventional 0.5 also fits -- measured over all 841
// species, neither value lets the cube reach the crossbar -- but it leaves
// only 14px of clearance on Western Grebe against this one's 21px, and the
// unit tests cannot see that margin because the fixture holds five birds and
// no grebe. The looser value is the one that survives a data change.
const massCubeDepth = 0.4

// massCubeSide is the side of that cube, in millimeters, for a mass in grams.
//
// One gram of water is one cubic centimeter, by the historical definition of
// the gram, so this is a unit conversion and not a model: it assumes nothing
// about the density of birds. That is what lets the square share the diagram's
// own scale instead of needing one of its own, which product.crossbarAtVerticalScale would refuse.
func massCubeSide(massG float64) float64 {
	if massG <= 0 {
		return 0
	}
	return 10 * math.Cbrt(massG) // cm -> mm
}

// massCubeMargin insets the cube from the corner of the drawing area.
const massCubeMargin = 8

// newMassCube places the cube of water in the lower-left of a drawing area
// drawH tall, at pxPerMm (product.labeledDetailDiagram, decisions.massAsWaterCube), its face standing on the floor so
// two cubes share an origin. Its label is the tile's (massLabel).
func newMassCube(sp *dataset.Species, drawH, pxPerMm float64) massCube {
	side := massCubeSide(sp.Mass.Value) * pxPerMm
	if side <= 0 {
		return massCube{}
	}
	base := drawH - massCubeMargin
	c := massCube{
		X: massCubeMargin, Y: base - side, Side: side, Depth: side * massCubeDepth,
		Est:   sp.Mass.Prov.Kind != dataset.Measured,
		Title: "Mass as water: a cube of water weighing the same, to scale",
	}
	return c
}

// row turns a metric into a display line, stating its provenance in plain
// language (product.metricProvenanceExplained).
func row(label string, m dataset.Metric, as view.Metric, u units) metricRow {
	r := metricRow{Label: label, Value: u.format(m.Value, as), Kind: string(m.Prov.Kind), Errata: m.Prov.Errata}
	switch m.Prov.Kind {
	case dataset.Measured:
		r.Detail = "measured, from " + m.Prov.Source
		if m.Prov.SourceTaxon != "" {
			r.Detail += " (" + m.Prov.SourceTaxon + ")"
		}
	case dataset.NearMatch:
		r.Detail = "measured on " + m.Prov.SourceTaxon +
			", a different species this one was split from \u2014 no measurement exists for it. Source: " +
			m.Prov.Source
	default:
		r.Detail = "estimated: " + m.Prov.Model
	}
	if m.Min > 0 && m.Max > 0 {
		r.Detail += fmt.Sprintf(" Reported range %s\u2013%s.",
			u.format(m.Min, as), u.format(m.Max, as))
	}
	return r
}

func (s *server) render(w http.ResponseWriter, name string, data any) {
	tmpl := s.tmpl
	// In dev mode the templates are re-parsed per request, which is the whole
	// point: parsing once at startup is exactly how an edited template goes on
	// serving its old self until someone restarts. Serving from a directory
	// without this fixes the CSS and leaves the HTML stale, which is worse
	// than not having the flag -- it looks like it works.
	if s.devDir != "" {
		t, err := template.New("").Funcs(funcs).ParseFS(assetFS, "static/*.html")
		if err != nil {
			log.Printf("birdview: dev re-parse failed, serving the last good templates: %v", err)
		} else {
			tmpl = t
		}
	}
	if s.onRender != nil {
		s.onRender(name)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("birdview: rendering %s: %v", name, err)
	}
}

// format renders a value in the selected unit system.
//
// Mass in imperial means ounces and pounds. An earlier version returned
// kilograms above a kilogram regardless of the toggle, so "imperial" showed a
// metric unit for exactly the birds where it mattered most.
// gramsPerOunce converts to the avoirdupois ounce.
const gramsPerOunce = 28.349523125

// units fixes how every number in one comparison is written.
//
// The mass unit is a property of the SCOPE, not of the value. Chosen per
// value, a section could print "14.5 oz" beside "1.2 lb" for two birds of
// the same length -- arithmetic the reader has to do, on the page whose
// whole purpose is comparison. Length never switches, so only mass needs
// this.
//
// The scope is what the page is comparing: a section or the whole set on the
// index, depending on the scale setting, and the birds named in the address
// on the comparison page. A detail page compares nothing, so its scope is
// the one bird.
type units struct {
	// metric selects centimeters and grams/kilograms over inches and ounces/pounds.
	metric bool
}

// unitsFor returns the unit formatter for the chosen system. Each bird's mass
// uses its own natural unit (< 16 oz in oz, >= 16 oz in lb; < 1,000 g in g,
// >= 1,000 g in kg) so a bird's mass reads identically across every page
// (decisions.perBirdMassUnit).
func unitsFor(metric bool, _ ...float64) units {
	return units{metric: metric}
}

func (u units) format(v float64, as view.Metric) string {
	return u.formatDigits(v, as, 0)
}

// histBar is one tier's bar in the histogram under the count line
// (product.tierHistogram): its height as a percentage of the largest tier's
// count, and a label saying which tier it is. An Empty bar is a step of the
// scale that no bird falls in.
type histBar struct {
	Index, Percent int
	Label          string
	Empty          bool
}

// histogram builds one bar per section, each labeled as its heading reads.
// Under the size orderings every tier is one step of the scale, so a stretch
// with no birds becomes one empty bucket per whole step it spans: without
// them two tiers far apart would stand side by side as if they abutted.
// Frequency's bands are fixed and need none.
func histogram(metric string, secs []sectionView, raw []view.Section, m view.Metric, stepPercent float64) []histBar {
	largest := 1 // not 0: a search can hide every bird, and a bar is then 0%, not NaN
	for _, sv := range secs {
		largest = max(largest, sv.Count)
	}
	out := make([]histBar, 0, len(secs))
	step := 1 + stepPercent/100
	for i, sv := range secs {
		if m != view.ByFrequency && i > 0 && i < len(raw) {
			gap := math.Floor(math.Log(raw[i].Min/(raw[i-1].Min*step)) / math.Log(step))
			for k := 0; k < int(gap); k++ {
				out = append(out, histBar{Empty: true})
			}
		}
		var span string
		switch {
		case sv.Note != "":
			span = sv.Note
		case sv.Min == sv.Max:
			span = sv.Min
		case sv.Max != "":
			span = sv.Min + " – " + sv.Max
		default:
			span = sv.Min + " and beyond"
		}
		out = append(out, histBar{Index: sv.Index,
			Percent: int(math.Round(100 * float64(sv.Count) / float64(largest))),
			Label:   fmt.Sprintf("%s Tier %d: %s, %d species", metric, sv.Index, span, sv.Count)})
	}
	return out
}

// tierSpan is a section heading's range before it is written: the tier's
// smallest and largest bird, in the section's units.
type tierSpan struct {
	lo, hi float64
	u      units
}

// headingDigits is the fewest extra decimals, up to three, that keep every
// stated value apart when all the page's headings share them: each tier's two
// ends, and each tier's end from the next tier's start, which is always
// higher. One decimal of an inch is 2.5 mm, and a tier of small bills is
// narrower than that; written alike, two neighbors would read as sharing a
// bird (product.sectionHeadersStateRange).
func headingDigits(spans []tierSpan, m view.Metric) int {
	type val struct {
		v float64
		u units
	}
	var seq []val
	for _, sp := range spans {
		seq = append(seq, val{sp.lo, sp.u}, val{sp.hi, sp.u})
	}
	extra := 0
	for ; extra < 3; extra++ {
		apart := true
		for i := 1; i < len(seq); i++ {
			a, b := seq[i-1], seq[i]
			if a.v != b.v && a.u.formatDigits(a.v, m, extra) == b.u.formatDigits(b.v, m, extra) {
				apart = false
				break
			}
		}
		if apart {
			break
		}
	}
	return extra
}

// formatDigits is format with extra decimal places.
func (u units) formatDigits(v float64, as view.Metric, extra int) string {
	f := func(decimals int, x float64, unit string) string {
		return strconv.FormatFloat(x, 'f', decimals+extra, 64) + " " + unit
	}
	if as == view.ByMass {
		if u.metric {
			if v >= 1000 {
				return f(2, v/1000, "kg")
			}
			return f(0, v, "g")
		}
		oz := v / gramsPerOunce
		switch {
		case oz >= 16:
			return f(1, oz/16, "lb")
		case oz >= 1:
			return f(1, oz, "oz")
		default:
			// A 3 g hummingbird is 0.11 oz; one decimal would erase the
			// difference between the smallest birds entirely.
			return f(2, oz, "oz")
		}
	}
	if u.metric {
		return f(1, v/10, "cm")
	}
	return f(1, v/25.4, "in")
}

// hereSlot is the placeholder the browser replaces with the reader's region
// in the Here button's and the welcome line's templates. URL encoding leaves
// it alone once restored, and no region slug contains it.
const hereSlot = "__REGION__"

// nowSlot is the placeholder the browser replaces with its own month ("Oct")
// in the welcome line's template, as the month= value.
const nowSlot = "__MONTH__"

// stateSlot is the placeholder here.js replaces with a state or province GADM
// ID when fetching its county boundaries (decisions.herePinpointsCountyTwoStage).
const stateSlot = "__STATE__"

// boundaries serves the region boundary file at its hashed URL, and — when
// -counties is enabled — each state's county boundary file under its hashed
// prefix. The URL changes whenever the files do, so they are cached for a year
// (tech.cacheLifetimeStated's one exception, tech.regionBoundaries).
func (s *server) boundaries(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == s.boundaryURL {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Write(s.boundariesData)
		return
	}
	if s.placeMapURL != "" && r.URL.Path == s.placeMapURL {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Write(s.placeMapData)
		return
	}
	if s.subBoundaryFS != nil && s.countyBoundaryPrefix != "" && strings.HasPrefix(r.URL.Path, s.countyBoundaryPrefix) {
		rest := strings.TrimPrefix(r.URL.Path, s.countyBoundaryPrefix)
		state, ok := strings.CutSuffix(rest, ".json")
		if ok && state != "" && !strings.Contains(state, "/") {
			gzBytes, err := fs.ReadFile(s.subBoundaryFS, s.subBoundaryDir+"/"+state+".json.gz")
			if err != nil && s.world {
				// Stage 3 under -world: US/Canada county boundaries, then worldwide
				// geoBoundaries ADM2 packs (decisions.worldwideAdmin2Rollout).
				gzBytes, err = fs.ReadFile(data.CountyBoundaries, "county-boundaries/"+state+".json.gz")
				if err != nil && s.worldAdmin2BoundaryDir != "" {
					gzBytes, err = os.ReadFile(filepath.Join(s.worldAdmin2BoundaryDir, state+".json.gz"))
				}
			}
			if err == nil {
				gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
				if err == nil {
					defer gr.Close()
					raw, err := io.ReadAll(gr)
					if err == nil {
						w.Header().Set("Content-Type", "application/json")
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
						w.Write(raw)
						return
					}
				}
			}
		}
	}
	http.NotFound(w, r)
}

// robotsPolicy asks crawlers to skip every URL with a query string, which is
// every filtered view of the home page, and the route that is no page to index.
// Everything else stays open, /static/ included, since a crawler renders a
// page with its stylesheet. Wildcards are RFC 9309's.
const robotsPolicy = `# BirdView: every control is a query parameter, so filtered views are endless.
# Index the pages without one: the home page, each species, the guides.
User-agent: *
Disallow: /*?
Disallow: /boundaries/
`

// robots serves robotsPolicy (tech.crawlersSkipFilteredViews).
func robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, robotsPolicy)
}

var funcs = template.FuncMap{
	"f1":  func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
	"f2":  func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) },
	"f4":  func(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) },
	"add": func(a, b float64) float64 { return a + b },
	"sub": func(a, b float64) float64 { return a - b },
	"div": func(a, b float64) float64 { return a / b },
	// tip is a measurement's tooltip: what it measures, then where the value came from
	// (product.everydayDefinitions, product.provenancePerMetric).
	"tip": func(name string, p dataset.Provenance, own string) string {
		return defined(name, provenanceTip(p, own))
	},
}

// definitions says, in everyday words, what each measurement a tile names represents
// (product.everydayDefinitions). The requirement's table is the source; TestTooltipsSayWhatEachMeasures reads it and
// holds these to it word for word.
var definitions = map[string]string{
	"Length":   "From the tip of the bill to the tip of the tail.",
	"Bill":     "From the tip of the bill to where it meets the skull.",
	"Tail":     "From where the tail leaves the body to the tip of its longest feather.",
	"Wingspan": "From the tip of one wing to the tip of the other, across the body, with both wings fully extended.",
	"Chord":    "One folded wing, from the bend of the wing to its tip.",
	"Inner":    "The middle of the wingspan, between the bends of the two wings: the body and the inner wings.",
	"Mass":     "How much the bird weighs; the cube is the water that weighs the same.",
	"Head":     "The parts of the length between the bill and the tail.",
	"Neck":     "The parts of the length between the bill and the tail.",
	"Body":     "The parts of the length between the bill and the tail.",
}

// defined puts a measurement's definition before what is said about its value, as one or more
// sentences: "One folded wing, from the bend of the wing to its tip. Measured, from AVONET v7."
func defined(name, about string) string {
	about = strings.TrimSpace(about)
	if about == "" {
		return definitions[name]
	}
	about = strings.ToUpper(about[:1]) + about[1:]
	if !strings.HasSuffix(about, ".") {
		about += "."
	}
	if d := definitions[name]; d != "" {
		return d + " " + about
	}
	return about
}

// provenanceTip turns a provenance into a short tooltip, for every value a tile shows.
//
// A measured value names its dataset, and the name it is filed under where that differs from own,
// the species' scientific name, so the
// claim can be checked. A near-match names its donor, because that is the fact a reader can act
// on: two tiles showing an identical mass are not a coincidence when one of them borrowed it from
// the other. It does not say "estimated", which the footer cells once said for anything not
// measured, beside a stroke product.measuredVersusModeled draws SOLID because it IS a measurement.
//
// Verifies: product.provenancePerMetric, product.measuredVersusModeled.
func provenanceTip(p dataset.Provenance, own string) string {
	from := ""
	if p.Source != "" {
		from = ", from " + p.Source
	}
	switch p.Kind {
	case dataset.Measured:
		tip := "measured" + from
		if p.SourceTaxon != "" && p.SourceTaxon != own {
			tip += ", filed as " + p.SourceTaxon
		}
		return tip
	case dataset.NearMatch:
		if p.SourceTaxon != "" {
			return "measured, but on " + p.SourceTaxon + " \u2014 not this species" + from
		}
		return "measured on a related species, not this one" + from
	case dataset.Modeled:
		if p.Model != "" {
			return "estimated: " + p.Model
		}
		return "estimated"
	}
	return "estimated"
}

// regionChip is one non-wrapping clickable region pill on a species page
// (decisions.speciesPageRegionListAndMap, decisions.speciesPageRegionSubregions).
type regionChip struct {
	Name  string
	Frac  string
	Title string
	URL   template.URL
	Sub   *nextSubMenu
}

// regionZoneGroup groups a species' regions by geographic zone.
type regionZoneGroup struct {
	Zone  string
	Chips []regionChip
}

// categoryRow is one line of the detail view's category table (product.categoryProvenance): what
// the bird is sorted as, and who decided.
type categoryRow struct {
	// Label is blank on a continuation row, so two habitats read as one
	// entry with two values rather than as two unrelated facts.
	Label  string
	Value  string
	Origin string
	Detail string
	// Doc, when set, is a document BirdView serves that explains the rule.
	Doc, DocLabel string
	// RegionGroups, when set, renders structured zone-grouped region chips in
	// place of the plain Value string (decisions.speciesPageRegionListAndMap).
	RegionGroups []regionZoneGroup
	RegionCount  int
	RangeMap     *speciesRangeMap
	// MapURL, when set, links to the species' interactive eBird range map.
	MapURL string
}

// categories lists every category a species is in, with its provenance.
//
// **Regions are one row, not sixty.** Every region a bird is listed in was
// decided by the same rule over the same data, so a row apiece would repeat
// one sentence sixty times and bury the two facts that differ -- habitat and
// diet, where BirdView sometimes disagrees with AVONET. The regions
// themselves are listed inline by their postal codes.
func (s *server) categories(sp *dataset.Species, opt options) []categoryRow {
	loc := opt.Locale
	out := []categoryRow{
		{Label: "Family", Value: sp.Family + " — " + sp.FamilyCommon,
			Origin: string(dataset.Published), Detail: "AviList v2025b, CC BY 4.0"},
		{Label: "Order", Value: sp.Order,
			Origin: string(dataset.Published), Detail: "AviList v2025b, CC BY 4.0"},
	}
	if lbl := dataset.ExtinctLabel(sp.Extinct); lbl != "" {
		out = append(out, categoryRow{
			Label:  "Status",
			Value:  lbl,
			Origin: string(dataset.Published),
			Detail: "AviList v2025b, CC BY 4.0 (Extinct_or_possibly_extinct)",
		})
	}

	add := func(label string, as []dataset.Assignment, terms []trait.Term) {
		for i, a := range as {
			row := categoryRow{Value: trait.LabelOf(terms, a.Value), Origin: string(a.Origin)}
			if i == 0 {
				row.Label = label
			}
			switch a.Origin {
			case dataset.Published:
				row.Detail = a.Source + ", as " + a.Value
			default:
				row.Detail = a.Why
			}
			if a.Doc != "" {
				row.Doc, row.DocLabel = "/docs/"+a.Doc, "how BirdView adds one"
			}
			out = append(out, row)
		}
	}
	add("Habitat", sp.Habitats, trait.HabitatTerms)
	add("Diet", sp.Niches, trait.Niches)

	// One row for every region, sharing the one rule that put them all there
	// (decisions.speciesPageRegionListAndMap).
	if len(sp.Regions) > 0 {
		cat := opt.regCat()
		counties := opt.Counties.countiesIn(sp)
		inSp := make(map[string]bool, len(sp.Regions))
		for _, id := range sp.Regions {
			inSp[id] = true
		}
		baseQ := url.Values{}
		if opt.Metric3 {
			baseQ.Set("units", "metric")
		}
		if opt.Locale == dataset.LocaleWorld {
			baseQ.Set("names", string(dataset.LocaleWorld))
		}
		unitWord := "counties"
		if cat.IsWorld() {
			unitWord = "subdivisions"
		}
		var groups []regionZoneGroup
		var plain []string
		hasFrac := false
		rm := s.buildSpeciesRangeMap(sp, opt, counties)
		for _, z := range cat.Zones() {
			var chips []regionChip
			for _, rg := range cat.InZone(z) {
				if !inSp[rg.ID] {
					continue
				}
				rq := cloneValues(baseQ)
				rq.Set("region", rg.Slug())
				frac := counties[rg.ID]
				title := "View birds in " + rg.Name
				plainItem := rg.Name
				if frac != "" {
					hasFrac = true
					plainItem += " " + frac
					if m, n, ok := strings.Cut(frac, "/"); ok {
						title = fmt.Sprintf("%s: %s of %s %s (\u2265 5 records each) — view birds in %s", rg.Name, m, n, unitWord, rg.Name)
					}
				}
				plain = append(plain, plainItem)
				var sub *nextSubMenu
				if opt.Counties != nil {
					kids := cat.ChildrenOf(rg.ID)
					if len(kids) > 0 {
						sub = &nextSubMenu{
							ID:      rg.ID,
							Title:   "Choose subregions of " + rg.Name,
							AllURL:  nextURL(rq),
							AllName: "All birds in " + rg.Name,
						}
						// When the range map already embeds this region's
						// subdivisions in data-subs, detail.html populates
						// .subpop lazily on toggle to avoid duplicating the
						// list in HTML (decisions.speciesPageRegionSubregions).
						if rm == nil || !rm.SubIDs[rg.ID] {
							for _, kid := range kids {
								kq := cloneValues(baseQ)
								kq.Set("region", kid.Slug())
								e, found := opt.Counties.entry(sp, kid.ID)
								on := found && !e.Below()
								choiceTitle := "Not listed in " + kid.Name + " — view birds"
								if on {
									choiceTitle = "Present in " + kid.Name + " — view birds"
								}
								sub.Choices = append(sub.Choices, nextChoice{
									Label: kid.Name,
									Title: choiceTitle,
									On:    on,
									URL:   nextURL(kq),
								})
							}
						}
					}
				}
				chips = append(chips, regionChip{
					Name:  rg.Name,
					Frac:  frac,
					Title: title,
					URL:   nextURL(rq),
					Sub:   sub,
				})
			}
			if len(chips) > 0 {
				groups = append(groups, regionZoneGroup{Zone: z, Chips: chips})
			}
		}
		detail := "Places where this species accounts for at least 1 in 1,000,000 eBird and " +
			"iNaturalist records via GBIF. Click a lit country or sea on the map to inspect its subdivisions."
		if hasFrac {
			detail += " Brighter shading and fractions (e.g. 51/51) show how many " + unitWord +
				" list the species (at least 5 records each) out of the total."
		}
		out = append(out, categoryRow{
			Label:        fmt.Sprintf("Regions (%d)", len(plain)),
			Value:        strings.Join(plain, ", "),
			Origin:       string(dataset.Derived),
			Detail:       detail,
			Doc:          "/docs/data#regions",
			DocLabel:     "how regions are decided",
			RegionGroups: groups,
			RegionCount:  len(plain),
			RangeMap:     rm,
			MapURL:       ebirdMapURL(sp),
		})
	}

	// Every way this bird's name or record differs between AviList, which
	// supplies the names, and the occurrence data, which supplies the
	// evidence (product.namesRecordsFiledUnder). Placed before the count rows deliberately: all four
	// change how the numbers below should be read.
	//
	// All of them, not the first that matches. This was an if/else-if over
	// two of the four tables, which would have shown a shared name OR a
	// withheld note had any species ever been both. None is today, and the
	// chain was still the wrong shape: a disclosure silently suppressed by
	// another disclosure is exactly what goals.honestData forbids.
	//
	// Why a reader wants these and not just the number: a visitor who knows
	// the bird as Dryobates villosus and finds a page headed Leuconotopicus
	// has no way to tell a taxonomic update from a mistake, and no way to go
	// back to eBird and check. Naming the alias answers both.
	var seams []categoryRow
	seam := func(value, detail string) {
		seams = append(seams, categoryRow{
			Value: value, Origin: string(dataset.Derived), Detail: detail,
			Doc:      "/docs/data#when-the-sources-disagree-about-a-name",
			DocLabel: "how names are joined",
		})
	}

	// An alias: one taxon, two labels. No count is affected, which is why
	// this says so outright -- a row that merely noted a discrepancy would
	// leave a reader wondering what it cost.
	if old, ok := taxonomy.AviListRenamedFor(sp.ScientificName, s.world); ok {
		what, how := renamed(old, sp.ScientificName)
		seam(old+" — the "+what+" eBird still uses",
			how+" BirdView publishes AviList's name and joins on eBird's, so one taxon "+
				"carries two labels here: every record on this page is this bird's, and "+
				"the counts are unaffected.")
	}

	// A name whose records are this species' under the taxonomy BirdView
	// serves, because the sources draw the boundary somewhere else.
	//
	// The reason is carried per entry and not written here, because it is
	// not the same reason twice: AviList split the Whimbrel and eBird did
	// not follow, while AviList declined to split the Siberian Stonechat
	// and both databases did. One sentence covering both named the wrong
	// taxonomic event for two of the three, and claimed AviList does not
	// carry Numenius phaeopus, which it does -- as the Eurasian bird.
	for _, c := range taxonomy.CountedIntoFor(sp.ScientificName, s.world) {
		seam(c.Published+" — the name eBird files these birds under",
			c.Why+" BirdView follows AviList and counts them as this species, rather "+
				"than choosing between the two databases or publishing the bird twice.")
	}

	// A shared name: the one case where the count is not this bird's alone.
	if other, src, why, ok := taxonomy.SharedWithFor(sp.ScientificName, s.world); ok {
		name := other
		if o := s.byID[s.idOf[other]]; o != nil {
			name = fmt.Sprintf("%s (%s)", o.Name(loc), other)
		}
		seam(src+" — a name covering two species",
			why+" The counts on this page are therefore shared with "+name+
				", and BirdView does not divide them: no source says how they divide.")
	}

	// A form filed below the species. Newly true of the counts rather than
	// merely of the data: until the rank fold these trinomials matched no
	// species at all and were discarded, and now they are counted here.
	if why, ok := taxonomy.DomesticForms[sp.ScientificName]; ok {
		seam("domestic and feral birds, counted here",
			why+", below the species rank. BirdView folds a form into the species it is a "+
				"form of, so the counts on this page include those birds. They are not "+
				"separated, because no source separates them.")
	}

	// Withheld is NOT a name disagreement and must not read as one: telling
	// a reader to look for another name would send them after one that does
	// not exist (product.namesRecordsFiledUnder).
	if taxonomy.WithheldByEBird[sp.ScientificName] {
		seam("withheld by eBird",
			"eBird suppresses "+sp.Name(loc)+" from its public export, as it does for "+
				"species vulnerable to disturbance. The counts here are iNaturalist's alone, "+
				"so they are far lower than the bird's actual record. This is a gap in what "+
				"BirdView can see, not a statement about the bird.")
	}

	// Withheld in particular regions or seasons, under eBird's Sensitive
	// Species list and confirmed against the records (decisions.ebirdSilenceNotAbsence). Every region,
	// not just the ones on screen: this page is the complete record, and the
	// tile -- which names only what is on screen -- must never say more
	// (product.tileOpensDetail). A species eBird withholds everywhere already has its row above.
	if !taxonomy.WithheldByEBird[sp.ScientificName] && len(sp.RegionWithheld) > 0 {
		type where struct{ name, months string }
		var ws []where
		cat := opt.regCat()
		for id := range sp.RegionWithheld {
			name := id
			if rg, ok := cat.Get(id); ok {
				name = cat.Label(rg)
			}
			ws = append(ws, where{name, maskScope(sp.WithheldIn(id))})
		}
		sort.Slice(ws, func(i, j int) bool { return ws[i].name < ws[j].name })
		value := fmt.Sprintf("withheld by eBird in %d regions", len(ws))
		if len(ws) == 1 {
			value = "withheld by eBird in " + ws[0].name + " (" + ws[0].months + ")"
		}
		parts := make([]string, len(ws))
		for i, w := range ws {
			parts[i] = w.name + " (" + w.months + ")"
		}
		seam(value, "eBird keeps this species out of its public records in "+
			strings.Join(parts, ", ")+", to protect it from trapping, disturbance, or targeted "+
			"hunting. In those months the counts here are iNaturalist's alone and far below "+
			"the bird's real record, and the month filter does not judge them: a month with "+
			"no eBird records by policy is not a month without the bird.")
	}

	// One label over the group, continuation rows blank, as the trait rows
	// above do it.
	if len(seams) > 0 {
		seams[0].Label = "Recorded as"
		out = append(out, seams...)
	}

	// The month filter declined to judge this bird, which the tile marks
	// and so this must too (product.tileOpensDetail, decisions.monthPresence).
	if where, n, yes := s.abstains(sp, opt); yes {
		out = append(out, categoryRow{
			Label:  "Months",
			Value:  "shown in every month — too few records to say",
			Origin: string(dataset.Derived),
			Detail: fmt.Sprintf("BirdView holds %s records of this bird in %s, under the %d "+
				"it takes to tell the months a bird is present from the months nobody was "+
				"looking. Hiding it from a month on evidence that thin would state "+
				"something about the bird that is really something about the survey.",
				comma(n), where, month.MinRecords),
			Doc: "/docs/data#reporting-frequency", DocLabel: "what this measures",
		})
	}

	// The figure the tile showed, for the regions the reader had selected
	// when they clicked it (product.tileOpensDetail).
	//
	// Built by shareWithSeams, the same function the tile calls, rather
	// than recomputed here. Two call sites deriving one number from the
	// same inputs is how the index and the detail page came to disagree
	// about where a bird is commonest (decisions.honestSeaDenominator); one function cannot.
	//
	// It is NOT the row below. "Top region" is where the bird peaks, which
	// is a different scope and usually a smaller N, and a reader who saw
	// 1 in 23,393 on the tile and found only 1 in 2,986 here had no way to
	// tell that the page had changed the question.
	if cell := s.shareWithSeams(sp, opt); cell != nil {
		value, detail := cell.Note, cell.Title
		if cell.Ratio != "" {
			value = cell.Ratio + " species observations " + cell.Where
			detail = cell.Title
			for _, sm := range cell.Seams {
				detail += " " + sm.Title
			}
		}
		out = append(out, categoryRow{
			Label:  "Reporting frequency",
			Value:  value,
			Origin: string(dataset.Derived),
			Detail: detail,
			Doc:    "/docs/data#reporting-frequency", DocLabel: "what this measures",
		})
	}

	// Where the bird is the biggest share of what gets recorded (product.shareOfRecords).
	//
	// Stated as "1 in N species observations there" rather than as a percentage: the
	// share runs from 1 in 2 to 1 in 117 million across the dataset, and a
	// percentage is 0.000001% at that end and unreadable well before it.
	// The records it rests on are shown so a thin number discloses itself
	// instead of needing a minimum-evidence cutoff.
	if c := sp.Commonest; c != nil && c.OneIn() > 0 {
		where := c.Region
		if rg, ok := opt.regCat().Get(c.Region); ok {
			where = rg.Name
		}
		out = append(out, categoryRow{
			// "Top region". It began as the bare "Commonest in", which said
			// nothing about what it ranged over, and spent a while as
			// "Commonest land region" while the seas had no honest
			// denominator (decisions.seaShareDiffers). They have one now (decisions.honestSeaDenominator), so the row
			// ranges over everything again and the qualifier went -- and
			// "top" says plainly that this is the maximum of the same
			// figure the index shows, which selecting this one region there
			// reproduces exactly (app.peakAndShareOneCalculation).
			Label:  "Top region",
			Value:  fmt.Sprintf("%s — 1 in %s species observations there", where, comma(int64(c.OneIn()))),
			Origin: string(dataset.Derived),
			// Both halves of the contrast, because the first on its own only
			// says what the number is NOT. A share is where the bird is.
			Detail: fmt.Sprintf("%s of the %s species observations from %s, from eBird and "+
				"iNaturalist via GBIF: how much of what people record there is this bird, not how "+
				"many there are.",
				comma(c.Records), comma(c.RegionRecords), where),
			Doc: "/docs/data#reporting-frequency", DocLabel: "what this measures",
		})
	}
	return out
}

// shareCell is the tile's share line, pre-rendered: the region's short code,
// the share as one-in-N, and the full sentence as a tooltip.
type shareCell struct {
	// Where names the scope the share is over, already prefixed with "in":
	// the one region when exactly one is on, "every region" when all are,
	// and "the selected regions" for any set in between.
	//
	// Not "the ABA Area", which this is not. That area includes St-Pierre
	// et Miquelon, which BirdView has no region for, and excludes Johnston,
	// Palmyra, Wake, and Navassa, which it has regions for. Naming someone
	// else's boundary would also re-attribute BirdView's scope to the
	// authority decisions.scopeFromRecurrence just removed it from. The selection describes itself.
	Where string
	// Ratio is the whole left-hand phrase, "1 in 883,328" or "0 in
	// 1,225,176,035". Both forms are spelled out rather than the second
	// collapsing to an em-dash: a dash makes a reader wonder whether the
	// number is missing or the bird is, where "0 in 1,225,176,035 bird
	// records across every land region" says which, and says how hard anyone
	// looked before concluding it.
	Ratio string
	Title string
	// Note replaces the ratio when there is nothing to divide by at all --
	// the reader has selected only seas, which carry presence and no share
	// (product.shareOfRecords, decisions.seaShareDiffers). Empty whenever Ratio is set, and never both: a cell
	// either divides or explains.
	Note string
	// Seams are caveats on the figure, one line each under it: a count
	// shared with another species (product.namesRecordsFiledUnder, decisions.sharedCountShownOnBoth), a bird the month filter
	// declined to judge (decisions.monthPresence), a species eBird withholds in the regions
	// on screen (decisions.ebirdSilenceNotAbsence). They accompany the Ratio rather than replacing it:
	// suppressing a count would leave a reader unable to tell it from a bird
	// genuinely absent (goals.honestData).
	//
	// A list, and every caveat that applies is on it. The first version held
	// one, and the abstention marker replaced the shared-name marker when
	// both applied -- a disclosure silently suppressed by another, which is
	// the failure goals.honestData names.
	Seams []seam
}

// seam is one caveat line on a tile: the short text, and the tooltip that
// explains it.
type seam struct{ Text, Title string }

// shareIn gives a species' share of the species observations held by the regions
// currently on screen: its records there, over every bird observation from the
// same regions.
//
// **Computed per request, and no subaggregate is precomputed.** The obvious
// worry is combinatorial -- 69 regions is 2^69 possible selections -- but it
// never arises, because the metric is a ratio of two SUMS over the selection
// and sums compose from their parts. The per-region counts are already the
// finest-grained subaggregate there is; any selection is one pass over them.
// Measured at 2.6 ms for the worst case in a Python sketch, which is 1,081
// species against all 69 regions; in Go it does not register.
//
// A region the reader selected where the species was not reported adds to
// the denominator and nothing to the numerator, which is correct: widening
// the selection to places a bird is absent from should lower its share.
//
// **A region with no entry in totals contributes to NEITHER side** (decisions.seaShareDiffers).
// That is the whole guard, and it replaces a pair of conditions that drifted:
// the numerator ranged over the species' regions and the denominator over the
// totals, so when the marine regions turned out to have counts on one side
// and no honest denominator on the other, every pelagic's share was computed
// as sea records over land records. Deriving both sides from "is there a
// denominator for this region" makes that mismatch unrepresentable rather
// than merely fixed, which matters because the two loops read as a matching
// pair and were not one.
func shareIn(sp *dataset.Species, ds *dataset.Dataset, opt options) (num, den int64) {
	cat := opt.regCat()
	totals := ds.RegionTotals
	all := !opt.HasRegions || len(opt.Regions) == cat.Len()
	counted := func(id string) bool {
		if _, ok := totals[id]; !ok {
			return false
		}
		// A county, admin-1, or EEZ/High Seas subdivision's records are its
		// ancestors' too, so it counts only when chosen without any ancestor
		// selected alongside it (decisions.countyListingRule, decisions.worldwideAdmin2OnDemand).
		if anc := cat.Ancestors(id); len(anc) > 0 {
			if all || !opt.Regions[id] {
				return false
			}
			for _, a := range anc {
				if opt.Regions[a] {
					return false
				}
			}
			return true
		}
		if parent, ok := region.CountyParent(id); ok {
			return !all && opt.Regions[id] && !opt.Regions[parent]
		}
		if cat.IsWorld() {
			if parent, ok := region.Admin1Parent(id); ok {
				return !all && opt.Regions[id] && !opt.Regions[parent]
			}
		}
		return all || opt.Regions[id]
	}
	// Every month unless the reader said otherwise. Both halves of the
	// ratio are narrowed together, which is the whole point: a June figure
	// divided by June's birding is comparable with a December one, where
	// June's records over the year's birding would not be (product.regionAndMonthFilter).
	allMonths := !opt.HasMonths || len(opt.Months) == month.Count
	inMonth := func(m int) bool { return allMonths || opt.Months[m] }

	// The species' regions and the regions where it stays under the bar
	// both count: the bar decides where it is listed, not what it counts
	// (product.regionAndMonthFilter, decisions.belowBarCounted).
	add := func(ids []string, counts []int64, months [][12]int64) {
		for i, id := range ids {
			if !counted(id) {
				continue
			}
			if allMonths {
				if i < len(counts) {
					num += counts[i]
				}
				continue
			}
			if i < len(months) {
				for m, n := range months[i] {
					if inMonth(m) {
						num += n
					}
				}
			}
		}
	}
	add(sp.Regions, sp.RegionCounts, sp.RegionMonths)
	add(sp.BelowRegions, sp.BelowCounts, sp.BelowMonths)
	for id, n := range totals {
		if !counted(id) {
			continue
		}
		if allMonths {
			den += n
			continue
		}
		for m, v := range ds.RegionMonthlyTotals[id] {
			if inMonth(m) {
				den += v
			}
		}
	}
	// Chosen counties, read from the counties held apart (decisions.countiesServedApart): on both sides,
	// under the bar or not, and only when chosen without their state.
	if all {
		return num, den
	}
	for id := range opt.Regions {
		ct, ok := opt.Counties.county(id)
		if !ok || opt.Regions[ct.State] {
			continue
		}
		covered := false
		for _, a := range cat.Ancestors(id) {
			if opt.Regions[a] {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		e, listed := opt.Counties.entry(sp, id)
		for m := 0; m < month.Count; m++ {
			if inMonth(m) {
				den += ct.Monthly[m]
				if listed {
					num += int64(e.Months[m])
				}
			}
		}
	}
	return num, den
}

// shareOf builds the tile's "1 in N" line for the regions currently on
// or nil when there is nothing to divide.
//
// It deliberately does NOT reuse the detail page's "commonest in" figure.
// That one answers "where in North America is this bird most of what people
// see", which is trivia a reader looking at a filtered index did not ask:
// filtering to Arizona and being told about Yukon is a non sequitur. This
// answers the question the page is actually posing.
func shareOf(sp *dataset.Species, ds *dataset.Dataset, opt options) *shareCell {
	cat := opt.regCat()
	all := !opt.HasRegions || len(opt.Regions) == cat.Len()
	if opt.HasRegions && len(opt.Regions) == 0 {
		return nil // nothing selected; the page shows no birds anyway
	}
	if opt.HasMonths && len(opt.Months) == 0 {
		return nil // likewise: no month is selected, so nothing is in view
	}
	num, den := shareIn(sp, ds, opt)
	// No denominator at all means nothing on screen is a land region --
	// in practice, the reader has selected only seas, which carry presence
	// and no share (decisions.seaShareDiffers). Named for the selection rather than for the
	// sea, because that is the thing the reader can act on.
	// No denominator for anything selected. Unreachable from the UI today,
	// every region having a total -- but it is how the marine regions
	// behaved for months before decisions.honestSeaDenominator measured one, so a region added to
	// internal/region ahead of its data lands here rather than dividing by
	// zero.
	if den == 0 {
		return &shareCell{
			// NOT "no records here". The bird may have plenty: this fires
			// when BirdView lacks the REGION's total, and the numerator is
			// zero only because a region with no denominator is skipped on
			// both sides. Buller's Shearwater has 39,143 records in the
			// North Pacific, and would land here reading "no records" if
			// that sea's total ever went missing again -- which is a
			// statement about the bird, and false.
			Note:  "No data for these regions yet",
			Title: "BirdView has no record totals for these regions yet.",
		}
	}
	where, scope := "in the selected regions", "the selected regions"
	if !all && len(opt.Regions) == 1 {
		for id := range opt.Regions {
			if rg, ok := cat.Get(id); ok {
				label := cat.Label(rg)
				where, scope = "in "+label, label
			}
		}
	} else if all {
		where, scope = "(all regions)", "every region BirdView covers"
	}
	// The months the figure ranges over, where that is not the whole year.
	// Appended to both halves rather than replacing either: a reader needs
	// to know the figure narrowed, and narrowing in two dimensions at once
	// is exactly when a scope label stops being obvious (product.regionAndMonthFilter).
	if ms := monthScope(opt); ms != "" {
		if all {
			where = "(all regions, " + ms + ")"
		} else {
			// In parentheses, not after a comma: a county's name already ends in its state's
			// code, and "Queens, NY, Nov" reads as three places (product.shareOfRecords).
			where += " (" + ms + ")"
		}
		scope += " in " + ms
	}
	// Zero is stated, not dashed. "0 in 1,225,176,035 species observations across
	// every land region" carries the effort behind the absence; an em-dash
	// left a reader unable to tell a missing figure from a missing bird.
	ratio, detail := "0 in "+comma(den), "None"
	if num > 0 {
		ratio, detail = "1 in "+comma(den/num), comma(num)
	}
	return &shareCell{
		Where: where,
		Ratio: ratio,
		Title: fmt.Sprintf("%s of the %s species observations from %s are this species.",
			detail, comma(den), scope),
	}
}

// monthScope names the months a figure ranges over, or "" for the whole
// year, where the scope is the default and saying so is noise.
//
// Runs of three or more collapse to "Jun-Aug", and a run is allowed to WRAP
// the year end, so a winter selection reads "Nov-Feb" rather than
// "Jan, Feb, Nov, Dec". Winter is the one selection a birder is most likely
// to make and the one a naive renderer mangles worst.
func monthScope(opt options) string {
	if !opt.HasMonths || len(opt.Months) == 0 || len(opt.Months) == month.Count {
		return ""
	}
	var mask [month.Count]bool
	for m := range opt.Months {
		mask[m] = true
	}
	return maskScope(mask)
}

// maskScope names a set of months the way monthScope does -- runs of three
// collapsed, the year end allowed to wrap -- with two ends of its own: no
// months is "", and all twelve is "all year", because a withheld-by-eBird
// caveat covering the whole year should say so rather than say nothing.
func maskScope(mask [month.Count]bool) string {
	n := 0
	for _, on := range mask {
		if on {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case month.Count:
		return "all year"
	}
	// Find a start: a set month whose predecessor is not set. With fewer
	// than twelve set one always exists.
	start := -1
	for i := 0; i < month.Count; i++ {
		if mask[i] && !mask[(i+month.Count-1)%month.Count] {
			start = i
			break
		}
	}
	var runs [][]int
	var cur []int
	for k := 0; k < month.Count; k++ {
		i := (start + k) % month.Count
		if mask[i] {
			cur = append(cur, i)
			continue
		}
		if len(cur) > 0 {
			runs = append(runs, cur)
			cur = nil
		}
	}
	if len(cur) > 0 {
		runs = append(runs, cur)
	}
	parts := make([]string, 0, len(runs))
	for _, r := range runs {
		if len(r) >= 3 {
			parts = append(parts, month.Abbrev[r[0]]+"-"+month.Abbrev[r[len(r)-1]])
			continue
		}
		for _, i := range r {
			parts = append(parts, month.Abbrev[i])
		}
	}
	return strings.Join(parts, ", ")
}

// shareWithSeams is shareOf plus the disclosure of product.namesRecordsFiledUnder: where an
// occurrence source files two BirdView species under one name, the tile says
// so rather than presenting the count as this bird's alone.
//
// On the tile and not only on the detail page, because the index is where
// the misreading happens. A Caribbean mangrove resident ranked 51st
// most-recorded in North America looks like a fact until you open it.
func (s *server) shareWithSeams(sp *dataset.Species, opt options) *shareCell {
	cell := shareOf(sp, s.ds, opt)
	if cell == nil || cell.Ratio == "" {
		return cell
	}
	if text, title, yes := s.withheldSeam(sp, opt); yes {
		cell.Seams = append(cell.Seams, seam{text, title})
	}
	if where, n, yes := s.abstains(sp, opt); yes {
		// The reason is on the tile and not only in the tooltip: "shown in
		// every month" alone reads as a fact about the bird, which is the
		// one misreading the abstention exists to prevent (decisions.monthPresence).
		cell.Seams = append(cell.Seams, seam{"Shown in every month due to too few records",
			fmt.Sprintf("BirdView holds %s records of this bird in %s, which "+
				"is too few to tell the months it is here from the months nobody looked. It is "+
				"shown whatever months you select, rather than hidden from some on evidence "+
				"that thin.", comma(n), where)})
	}
	if other, src, _, ok := taxonomy.SharedWithFor(sp.ScientificName, s.world); ok {
		name := other
		if o := s.byID[s.idOf[other]]; o != nil {
			name = o.Name(opt.Locale)
		}
		// Sentence case, like the other caveats: each sits on its own line
		// under the figure and reads as a sentence, not as a fragment of it.
		cell.Seams = append(cell.Seams, seam{"Shared with " + name,
			fmt.Sprintf("This count is not this bird's alone. The occurrence data "+
				"files both it and %s under %s, and does not separate them, so BirdView does not "+
				"divide the records either.", name, src)})
	}
	return cell
}

// sharedRows groups the drawn species whose traits come from one AVONET row:
// the same sheet and the same filed taxon. Such species are drawn alike
// because their measurements are the same, not because the birds are (product.borrowedMeasurementsSaySo).
//
// Derived from the provenance rather than from taxonomy.NearMatches, so a
// borrowing reached any other way still gets its note.
func sharedRows(ds *dataset.Dataset) map[string][]string {
	byRow := map[string][]string{}
	for i := range ds.Species {
		p := ds.Species[i].Segments.Bill.Prov
		if p.SourceTaxon == "" {
			continue
		}
		key := p.Source + "\x00" + p.SourceTaxon
		byRow[key] = append(byRow[key], ds.Species[i].ScientificName)
	}
	out := map[string][]string{}
	for _, names := range byRow {
		if len(names) < 2 {
			continue
		}
		sort.Strings(names)
		for _, n := range names {
			for _, o := range names {
				if o != n {
					out[n] = append(out[n], o)
				}
			}
		}
	}
	return out
}

// sameMeasurements gives one caveat per other drawn species that shares this
// one's AVONET row, for the tile and the detail page (product.borrowedMeasurementsSaySo). The tooltip
// says which way the borrowing runs, because the two species are not in the
// same position: one has no measurements of its own.
func (s *server) sameMeasurements(sp *dataset.Species, loc dataset.Locale) []seam {
	var out []seam
	row := sp.Segments.Bill.Prov
	where := fmt.Sprintf("%s, %s", row.SourceTaxon, strings.TrimPrefix(row.Source, "AVONET v7, "))
	for _, other := range s.sameAs[sp.ScientificName] {
		o := s.byID[s.idOf[other]]
		if o == nil {
			continue
		}
		name := o.Name(loc)
		var why string
		switch {
		case sp.Segments.Bill.Prov.Kind == dataset.NearMatch && o.Segments.Bill.Prov.Kind != dataset.NearMatch:
			why = fmt.Sprintf("AVONET has no measurements of this bird, so it is drawn from %s's (%s).", name, where)
		case o.Segments.Bill.Prov.Kind == dataset.NearMatch && sp.Segments.Bill.Prov.Kind != dataset.NearMatch:
			why = fmt.Sprintf("AVONET has no measurements of %s, so it is drawn from this bird's (%s).", name, where)
		default:
			why = fmt.Sprintf("This bird and %s are both drawn from one AVONET row (%s).", name, where)
		}
		out = append(out, seam{"Same measurements as " + name, why})
	}
	return out
}

// withheldIn returns, for the regions and months on screen, the months eBird
// withholds a species in each region that has any (decisions.ebirdSilenceNotAbsence). Months outside
// the selection are dropped, so a June filter does not report Florida's
// winter.
func (s *server) withheldIn(sp *dataset.Species, opt options) map[string][12]bool {
	allMonths := !opt.HasMonths || len(opt.Months) == month.Count
	out := map[string][12]bool{}
	keep := func(id string, w [12]bool) {
		set := false
		for m := range w {
			if !allMonths && !opt.Months[m] {
				w[m] = false
			}
			set = set || w[m]
		}
		if set {
			out[id] = w
		}
	}
	for id := range sp.RegionWithheld {
		if opt.HasRegions && !opt.Regions[id] {
			continue
		}
		keep(id, sp.WithheldIn(id))
	}
	for id := range opt.Regions {
		if e, ok := opt.Counties.entry(sp, id); ok && !e.Below() {
			keep(id, e.Withheld())
		}
	}
	return out
}

// withheldSeam says, on the tile, that eBird withholds this species in the
// regions and months on screen, so its figure is short by however many
// records eBird kept back (decisions.ebirdSilenceNotAbsence).
//
// One region is named with its months, because that is the case a reader
// can act on: "Withheld by eBird in Florida (Oct-Mar)". Several are counted,
// because thirty-eight state names do not fit on a tile, and the detail page
// lists them.
func (s *server) withheldSeam(sp *dataset.Species, opt options) (text, title string, yes bool) {
	w := s.withheldIn(sp, opt)
	if len(w) == 0 {
		return "", "", false
	}
	title = "eBird keeps this species out of its public records here, to protect it -- " +
		"from trapping, disturbance, or targeted hunting -- so the figure counts only what " +
		"iNaturalist holds in those months and is far below the bird's real record. That " +
		"is a gap in what BirdView can see, not a statement about the bird."
	if len(w) == 1 {
		cat := opt.regCat()
		for id, months := range w {
			name := id
			if rg, ok := cat.Get(id); ok {
				name = cat.Label(rg)
			}
			text = "Withheld by eBird in " + name
			if sc := maskScope(months); sc != "" {
				text += " (" + sc + ")"
			}
		}
		return text, title, true
	}
	return fmt.Sprintf("Withheld by eBird in %d regions", len(w)), title, true
}

// abstains reports whether the month filter declined to judge this species,
// and in which region it has the most to go on (decisions.monthPresence).
//
// A species under 200 records in a region cannot have its months told apart
// from its surveys: Millerbird holds 28 in Hawaii, all in five months, and
// lives on Nihoa the year round. It is shown in every selected month, and
// saying so is the whole of the honesty here — the alternative is a page
// that hides a bird from June on the strength of nobody having sailed to
// Nihoa in June.
//
// Reported only when a month filter is actually narrowing something. With
// the whole year selected nothing was judged, so there is nothing to
// disclose and a marker would be noise on every tile.
func (s *server) abstains(sp *dataset.Species, opt options) (where string, most int64, yes bool) {
	if !opt.HasMonths || len(opt.Months) == 0 || len(opt.Months) == month.Count {
		return "", 0, false
	}
	var best string
	var bestN int64 = -1
	for i, id := range sp.Regions {
		if opt.HasRegions && !opt.Regions[id] {
			continue
		}
		if i >= len(sp.RegionMonths) {
			continue
		}
		if _, ok := month.Present(sp.RegionMonths[i], s.ds.RegionMonthlyTotals[id]); ok {
			// Some region in view had enough to judge on, so the filter did
			// its job and the species is here on its merits.
			return "", 0, false
		}
		if n := sp.RegionCounts[i]; n > bestN {
			best, bestN = id, n
		}
	}
	for id := range opt.Regions {
		e, ok := opt.Counties.entry(sp, id)
		if !ok || e.Below() {
			continue
		}
		ct, _ := opt.Counties.county(id)
		if _, ok := month.Present(e.Monthly(), ct.Monthly); ok {
			return "", 0, false
		}
		if n := e.Records(); n > bestN {
			best, bestN = id, n
		}
	}
	if bestN < 0 {
		return "", 0, false
	}
	if rg, ok := opt.regCat().Get(best); ok {
		best = rg.Name
	}
	return best, bestN, true
}

// comma groups an integer with thousands separators. The shares reach the
// hundred millions, where an ungrouped run of digits cannot be read at all.
func comma(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// served names the two document sets BirdView publishes: the user-facing
// guides and the normative spec. Both are embedded, so a provenance
// citation resolves without the network (product.categoryProvenance, tech.selfContainedServer).
var served = map[string]struct {
	fs   embed.FS
	kind string
}{
	"docs": {docs.Files, "documentation"},
}

// document serves one embedded Markdown file, rendered.
func (s *server) document(w http.ResponseWriter, r *http.Request) {
	set, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	src, ok := served[set]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if rest == "" {
		s.documentIndex(w, set)
		return
	}
	// A diagram, pre-rendered beside the page it belongs to.
	if name, ok := strings.CutSuffix(rest, ".svg"); ok && name != "" && !strings.ContainsAny(name, "/.") {
		svg, err := src.fs.ReadFile(name + ".svg")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		// Opened full size, an SVG is a document of its own; it carries no
		// script, and this says so to the browser as well (tech.selfContainedServer).
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Write(svg)
		return
	}
	// Bare names only, so there is no traversal to reason about.
	if strings.ContainsAny(rest, "/.") {
		http.NotFound(w, r)
		return
	}
	body, err := src.fs.ReadFile(rest + ".md")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	title := markdownTitle(body, rest)
	s.renderMarkdown(w, set, title, withDiagram(src.fs, set, rest, title, body))
}

// mermaidBlock is a page's diagram source. render-diagrams.py reads the same
// pattern, one block per page.
var mermaidBlock = regexp.MustCompile("(?s)```mermaid\n.*?\n```")

// withDiagram replaces a page's Mermaid source with the picture rendered
// from it.
//
// GitHub draws the source itself; BirdView would need Mermaid's script to,
// which tech.selfContainedServer rules out. A page without its rendered SVG keeps the source,
// shown as code, and TestDiagramsAreCurrent fails.
//
// The picture links to itself because it is several times the page's width:
// shrunk to fit, its field names are too small to read.
func withDiagram(fsys embed.FS, set, name, title string, body []byte) []byte {
	if _, err := fsys.ReadFile(name + ".svg"); err != nil {
		return body
	}
	src := "/" + set + "/" + name + ".svg"
	img := fmt.Sprintf("[![Diagram: %s](%s)](%s)\n\n*Select the diagram to open it full size.*",
		title, src, src)
	return mermaidBlock.ReplaceAllLiteral(body, []byte(img))
}

// documentIndex lists a set, so /docs is not a dead end.
func (s *server) documentIndex(w http.ResponseWriter, set string) {
	src := served[set]
	entries, _ := src.fs.ReadDir(".")
	var b bytes.Buffer
	fmt.Fprintf(&b, "# BirdView %s documents\n\n", src.kind)
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok {
			continue // a diagram, listed by the page it belongs to
		}
		body, _ := src.fs.ReadFile(e.Name())
		fmt.Fprintf(&b, "- [%s](/%s/%s)\n", markdownTitle(body, name), set, name)
	}
	s.renderMarkdown(w, set, "BirdView "+src.kind+" documents", b.Bytes())
}

// markdownTitle is a document's first top-level heading, falling back to
// its file name.
//
// **The first heading, not the first line.** river/README.md opens with an
// HTML comment recording where the file came from, and reading line one
// listed it in the index as "<!--".
func markdownTitle(src []byte, fallback string) string {
	for _, line := range strings.Split(string(src), "\n") {
		if t, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(t)
		}
	}
	return fallback
}

func (s *server) renderMarkdown(w http.ResponseWriter, set, title string, src []byte) {
	var buf bytes.Buffer
	if err := markdown[set].Convert(src, &buf); err != nil {
		log.Printf("birdview: rendering %q: %v", title, err)
		http.Error(w, "could not render that document", http.StatusInternalServerError)
		return
	}
	s.render(w, "docs.html", struct {
		Title string
		Body  template.HTML
	}{title, template.HTML(buf.String())})
}

// repoLinks rewrites the repository-relative links these documents carry
// into links a browser can follow.
//
// **Rewritten at render time, not in the files.** `../river/requirements/local/product/` is
// the correct link in a repository checkout, and editing the file to suit a
// browser would break it for the checkout; these documents are served
// precisely because they are the files the repository carries.
//
// **Only the guides are served** (decisions.requirementsNotServed). A link to another guide becomes
// its /docs path. A link to anything else in the repository -- the
// requirements under river/, source code, data tables, vendored inputs --
// becomes a link to that file in the published repository, because the
// site does not serve it and a citation to a 404 is worse than none.
type repoLinks struct{ base string }

// repository is where BirdView's source is published.
const repository = "https://github.com/Sajmani/birdview"

// repoURL links to path, relative to the repository root, on the code host.
// A path with no extension in its last element is a directory.
func repoURL(path, frag string) string {
	kind := "blob"
	if !strings.Contains(pathpkg.Base(path), ".") {
		kind = "tree"
	}
	return repository + "/" + kind + "/main/" + path + frag
}

func (t repoLinks) Transform(doc *goldmarkast.Document, reader goldmarktext.Reader, _ goldmarkparser.Context) {
	_ = goldmarkast.Walk(doc, func(n goldmarkast.Node, entering bool) (goldmarkast.WalkStatus, error) {
		link, ok := n.(*goldmarkast.Link)
		if !entering || !ok {
			return goldmarkast.WalkContinue, nil
		}
		if dest := t.rewrite(string(link.Destination)); dest != "" {
			link.Destination = []byte(dest)
		}
		return goldmarkast.WalkContinue, nil
	})
}

// rewrite maps one repository-relative destination to where a browser
// should go, or returns "" to leave it alone: anything absolute, external,
// or a fragment within the page.
func (t repoLinks) rewrite(dest string) string {
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return ""
	}
	frag := ""
	if u.Fragment != "" {
		frag = "#" + u.Fragment
	}
	// Resolve against the directory the document lives in, as a checkout would.
	path := pathpkg.Clean(t.base + "/" + u.Path)
	if strings.HasPrefix(path, "../") || path == ".." {
		return "" // outside the repository; nothing sensible to point at
	}
	if name, ok := strings.CutPrefix(path, "docs/"); ok && !strings.Contains(name, "/") {
		if stem, isDoc := strings.CutSuffix(name, ".md"); isDoc {
			return "/docs/" + stem + frag
		}
	}
	if path == "docs" {
		return "/docs/" + frag
	}
	return repoURL(path, frag)
}

// markdown renders the served documents. GFM tables are enabled because the
// documents use them heavily -- the source tables and the work-arising list
// are tables -- and without the extension they render as runs of pipes.
//
// Raw HTML in the source is NOT passed through: these files are ours, but a
// renderer that emits whatever HTML it is given is a habit worth not having.
var markdown = map[string]goldmark.Markdown{
	"docs": newMarkdown("docs"),
}

func newMarkdown(base string) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify),
		goldmark.WithParserOptions(
			// Heading ids, so a provenance citation can point at the
			// section that answers it rather than at the whole document
			// and a hope (product.categoryProvenance).
			goldmarkparser.WithAutoHeadingID(),
			goldmarkparser.WithASTTransformers(
				goldmarkutil.Prioritized(repoLinks{base}, 100))),
		// No hard wraps: the sources are wrapped at 100 columns, and turning
		// each newline into <br> broke every paragraph mid-sentence, unlike
		// the same file on a code host.
	)
}

// added lists every category BirdView assigned itself, in one place.
//
// The detail pages already say it bird by bird, which answers "why is this
// robin a frugivore" and not "what has this project decided on its own
// account". Those are different questions, and the second is the one
// somebody auditing the project would ask. Published assignments are
// excluded: there are 1,678 of them and they are AVONET's, not news.
func (s *server) added(w http.ResponseWriter, r *http.Request) {
	type catRow struct{ kind, species, id, value, origin, why string }
	type errRow struct{ species, id, metric, kind, why string }
	var bvRows, derRows []catRow
	var errRows []errRow

	for i := range s.all.Species {
		sp := &s.all.Species[i]
		name := sp.Name(dataset.LocaleNA)
		for _, a := range sp.Habitats {
			if a.Origin == dataset.Published {
				continue
			}
			r := catRow{"Habitat", name, sp.ID, trait.LabelOf(trait.HabitatTerms, a.Value), string(a.Origin), a.Why}
			if a.Origin == dataset.BirdView {
				bvRows = append(bvRows, r)
			} else {
				derRows = append(derRows, r)
			}
		}
		for _, a := range sp.Niches {
			if a.Origin == dataset.Published {
				continue
			}
			r := catRow{"Diet", name, sp.ID, trait.LabelOf(trait.Niches, a.Value), string(a.Origin), a.Why}
			if a.Origin == dataset.BirdView {
				bvRows = append(bvRows, r)
			} else {
				derRows = append(derRows, r)
			}
		}
		for _, m := range []struct {
			label string
			m     dataset.Metric
		}{
			{"Bill", sp.Segments.Bill},
			{"Tail", sp.Segments.Tail},
			{"Wing chord", sp.WingChord},
			{"Mass", sp.Mass},
			{"Wingspan", sp.Wingspan},
		} {
			if !m.m.Prov.Errata {
				continue
			}
			why := m.m.Prov.Model
			if why == "" {
				why = m.m.Prov.Source
			}
			errRows = append(errRows, errRow{name, sp.ID, m.label, string(m.m.Prov.Kind), why})
		}
	}
	sortCats := func(rows []catRow) {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].kind != rows[j].kind {
				return rows[i].kind > rows[j].kind // Habitat before Diet
			}
			if rows[i].species != rows[j].species {
				return rows[i].species < rows[j].species
			}
			return rows[i].value < rows[j].value
		})
	}
	sortCats(bvRows)
	sortCats(derRows)
	sort.Slice(errRows, func(i, j int) bool {
		if errRows[i].species != errRows[j].species {
			return errRows[i].species < errRows[j].species
		}
		return errRows[i].metric < errRows[j].metric
	})

	var b bytes.Buffer
	b.WriteString("# What BirdView adds to its sources\n\n")
	fmt.Fprintf(&b, "Every category and measurement on this site comes from a published source except these %d category assignments and %d upstream measurement errata overrides. "+
		"`birdview` means BirdView decided a category addition; `derived` means computed from published data by a stated rule; "+
		"`errata` means BirdView corrected or modeled around a documented error in an upstream dataset.\n\n",
		len(bvRows)+len(derRows), len(errRows))

	fmt.Fprintf(&b, "- [`birdview` — Editorial category additions (%d)](#birdview)\n", len(bvRows))
	fmt.Fprintf(&b, "- [`derived` — Rule-derived categories (%d)](#derived)\n", len(derRows))
	fmt.Fprintf(&b, "- [`errata` — Upstream measurement errata (%d)](#errata)\n\n", len(errRows))

	writeCatTable := func(heading, intro string, rows []catRow) {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", heading, intro)
		if len(rows) == 0 {
			b.WriteString("None in this dataset.\n\n")
			return
		}
		b.WriteString("| | Species | Category | Origin | Why |\n|---|---|---|---|---|\n")
		for _, r := range rows {
			fmt.Fprintf(&b, "| %s | [%s](/species/%s) | %s | `%s` | %s |\n",
				r.kind, r.species, r.id, r.value, r.origin, r.why)
		}
		b.WriteString("\n")
	}

	writeCatTable("birdview", "Categories added by BirdView beyond AVONET's single primary value.", bvRows)
	writeCatTable("derived", "Categories computed from published occurrence or geographic data by a stated rule.", derRows)

	b.WriteString("## errata\n\nMeasurements adjusted or recomputed by BirdView to correct documented upstream dataset errata.\n\n")
	if len(errRows) == 0 {
		b.WriteString("None in this dataset.\n")
	} else {
		b.WriteString("| Species | Metric | Kind | Why |\n|---|---|---|---|\n")
		for _, r := range errRows {
			fmt.Fprintf(&b, "| [%s](/species/%s) | %s | %s | %s |\n",
				r.species, r.id, r.metric, r.kind, r.why)
		}
	}
	s.renderMarkdown(w, "docs", "What BirdView adds to its sources", b.Bytes())
}

// excluded lists every bird left off the index, with its reason and its
// records, each linked to its detail page (product.escapedBirdsListed). A bird a reader has seen
// should not vanish without a word; this is the word.
func (s *server) excluded(w http.ResponseWriter, r *http.Request) {
	var rows []*dataset.Species
	for i := range s.all.Species {
		if sp := &s.all.Species[i]; sp.Exotic != "" {
			rows = append(rows, sp)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Name(dataset.LocaleNA) < rows[j].Name(dataset.LocaleNA)
	})
	var b bytes.Buffer
	b.WriteString("# Birds left off the index\n\n")
	fmt.Fprintf(&b, "These %d birds pass BirdView's scope rule, but their records here are of "+
		"escaped, released, or kept birds, with no population of their own, so they are left off "+
		"the index. Each keeps its own page. The list is BirdView's judgment; long-feral "+
		"populations, such as Indian Peafowl in Florida, are not on it. See "+
		"[how the data is made](/docs/data#scope).\n\n", len(rows))
	b.WriteString("| Bird | Scientific name | Records | Why it is left off |\n|---|---|---:|---|\n")
	for _, sp := range rows {
		var n int64
		for _, c := range sp.RegionCounts {
			n += c
		}
		for _, c := range sp.BelowCounts {
			n += c
		}
		fmt.Fprintf(&b, "| [%s](/species/%s) | *%s* | %s | %s |\n",
			sp.Name(dataset.LocaleNA), sp.ID, sp.ScientificName, comma(n), sp.Exotic)
	}
	s.renderMarkdown(w, "docs", "Birds left off the index", b.Bytes())
}
