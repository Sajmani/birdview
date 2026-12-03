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

// The home page's find box (product.nextView, decisions.textFilterFromFindBox),
// inlined into the page.
//
// As the reader types, it says how many birds match, offers Filter list to
// narrow the main list (q=), and lists matches once there are few enough, each
// with its pin. The rule is Go's: the names file carries each bird's normalized
// search text, and this only checks that what is typed, normalized as
// normalizeSearch does, occurs in it. The pins go to the server's bird= toggle,
// which decides what pinning means, keeping both any active q= and the typed
// find= text until its × closes it (dropping only find). A pin elsewhere on
// the page carries the text too. Pressing Enter submits q= on the server, with
// empty or punctuation-only queries prevented here.
// TestNextFindInTheBrowser and TestTextFilterInTheBrowser hold this to Go.
(function () {
  var box = document.querySelector('form.search input[name="q"]');
  var out = document.querySelector(".finds");
  if (!box || !out) return;
  var limit = parseInt(out.getAttribute("data-limit"), 10) || 8;
  var toggle = out.getAttribute("data-toggle");
  var close = out.getAttribute("data-close");
  var detail = out.getAttribute("data-detail") || "";
  // Form-encoded, as Go's url.QueryEscape writes it.
  function enc(s) { return new URLSearchParams({ v: s }).toString().slice(2); }
  // Sorted query parameters matching Go's url.Values.Encode().
  function filterURL(typed) {
    var u = new URL(toggle, location.href);
    u.searchParams.set("q", typed);
    u.searchParams.sort();
    return u.pathname + u.search;
  }
  var pinned = {};
  (out.getAttribute("data-pinned") || "").split(" ").forEach(function (id) {
    if (id) pinned[id] = true;
  });
  var icon = document.getElementById("pinicon");
  var birds = null, loading = null;

  function normalize(s) {
    return s.toLowerCase().replace(/[^a-z0-9]+/g, " ").trim();
  }
  function load() {
    if (!loading) {
      loading = fetch(out.getAttribute("data-birds"))
        .then(function (r) { return r.json(); })
        .then(function (b) { birds = b; render(); });
    }
    return loading;
  }
  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text) e.textContent = text;
    return e;
  }
  function render() {
    var typed = box.value.trim(), q = normalize(typed);
    out.textContent = "";
    if (!q) return;
    if (!birds) { load(); return; }
    var found = birds.filter(function (b) { return b[3].indexOf(q) >= 0; });
    var n = found.length;
    var p = el("p", "found");
    var x = el("a", "findclose", "\u00d7");
    x.href = close;
    x.title = "Close the list";
    x.setAttribute("aria-label", x.title);
    p.appendChild(x);
    if (n === 0) {
      p.appendChild(document.createTextNode("No bird\u2019s name contains \u201c" + typed + "\u201d."));
      out.appendChild(p);
      return;
    }
    p.appendChild(document.createTextNode(n === 1 ? "1 bird matches. " : n + " birds match. "));
    var fl = el("a", "btn findfilter", "Filter list");
    fl.href = filterURL(typed);
    fl.setAttribute("rel", "nofollow");
    fl.title = "Filter the main list to birds matching \u201c" + typed + "\u201d";
    p.appendChild(fl);
    if (n > limit) {
      p.appendChild(document.createTextNode(" or type more to list here."));
    }
    out.appendChild(p);
    if (n > limit) return;
    var ul = el("ul");
    found.forEach(function (b) {
      var li = el("li");
      var on = !!pinned[b[0]];
      var a = el("a", on ? "pin on" : "pin");
      a.href = toggle + "find=" + enc(typed) + "&bird=" + encodeURIComponent(b[0]);
      a.setAttribute("aria-pressed", on ? "true" : "false");
      a.title = (on ? "Unpin " : "Pin ") + b[1];
      a.setAttribute("aria-label", a.title);
      if (icon) a.appendChild(icon.content.cloneNode(true));
      li.appendChild(a);
      li.appendChild(document.createTextNode(" "));
      // The name opens the bird's species page, as on the server's list.
      var sp = el("a", "sp", b[1]);
      sp.href = "/species/" + b[0] + detail;
      li.appendChild(sp);
      li.appendChild(document.createTextNode(" "));
      if (b[4]) {
        li.appendChild(el("span", "code", b[4]));
        li.appendChild(document.createTextNode(" "));
      }
      li.appendChild(el("span", "code", "(" + b[0] + ")"));
      li.appendChild(document.createTextNode(" "));
      li.appendChild(el("i", "", b[2]));
      ul.appendChild(li);
    });
    out.appendChild(ul);
  }
  var form = box.closest && box.closest("form.search");
  if (form) {
    form.addEventListener("submit", function (e) {
      var typed = box.value.trim();
      if (!normalize(typed)) {
        e.preventDefault();
        return;
      }
      box.value = typed;
    });
  }
  // A pin on a tile or in the pinned list keeps the list open too.
  document.addEventListener("click", function (e) {
    var a = e.target.closest && e.target.closest("a.pin");
    var typed = box.value.trim();
    if (!a || !normalize(typed) || out.contains(a)) return;
    var u = new URL(a.href, location.href);
    u.searchParams.set("find", typed);
    a.href = u.pathname + u.search;
  }, true);
  box.addEventListener("focus", load);
  box.addEventListener("input", render);
})();
