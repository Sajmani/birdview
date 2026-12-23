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

// The home page's Place search box (product.nextView,
// decisions.placeControlUnifiesRegionsAndCounties), inlined into the page.
//
// As the reader types, it ranks states, provinces, islands, and seas ahead of
// counties and lists the top matches (always showing them even when more match,
// with a note naming the total). Clicking a match toggles it in region= with
// state/county replacement, matching Go's placeMatches and placeToggle.
// TestPlaceSearchInTheBrowser holds this to the server.
(function () {
  var box = document.querySelector('form.placesearch input[name="place"]');
  var out = document.querySelector(".placefinds");
  if (!box || !out) return;
  var limit = parseInt(out.getAttribute("data-limit"), 10) || 12;
  var placesURL = out.getAttribute("data-places") || "/places.json";
  var baseQuery = out.getAttribute("data-base") || "";
  var closeURL = out.getAttribute("data-close") || "/";
  var narrowHint = out.getAttribute("data-narrow") || "add a state or province to narrow";
  var selected = (out.getAttribute("data-selected") || "").split(" ").filter(Boolean).map(function (s) {
    var i = s.indexOf("|");
    return { slug: i >= 0 ? s.slice(0, i) : s, parent: i >= 0 ? s.slice(i + 1) : "" };
  });
  var selMap = {};
  selected.forEach(function (s) { selMap[s.slug] = true; });
  var places = null, loading = null, parentOf = {};

  function normalize(s) {
    return s.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "")
      .replace(/\u0142/g, "l")
      .replace(/[\u0111\u00f0]/g, "d")
      .replace(/\u00f8/g, "o")
      .replace(/\u00df/g, "ss")
      .replace(/\u00e6/g, "ae")
      .replace(/\u0153/g, "oe")
      .replace(/\u00fe/g, "th")
      .replace(/\u0131/g, "i")
      .replace(/\u0127/g, "h")
      .replace(/\u0167/g, "t")
      .replace(/[^a-z0-9]+/g, " ").trim();
  }
  function load() {
    if (!loading) {
      loading = fetch(placesURL)
        .then(function (r) { return r.json(); })
        .then(function (p) {
          places = p;
          parentOf = {};
          for (var i = 0; i < p.length; i++) {
            if (p[i][2]) parentOf[p[i][0]] = p[i][2];
          }
          render();
        });
    }
    return loading;
  }
  function isDescendant(slug, ancestor) {
    var cur = parentOf[slug];
    for (var hop = 0; cur && hop < 4; hop++) {
      if (cur === ancestor) return true;
      cur = parentOf[cur];
    }
    return false;
  }
  function depthOf(slug) {
    var d = 0, cur = parentOf[slug];
    for (; cur && d < 4; d++) cur = parentOf[cur];
    return d;
  }
  // Builds the exact same sorted query string as Go's url.Values.Encode().
  function toggleURL(slug, parent) {
    var next = [];
    var found = false;
    selected.forEach(function (item) {
      if (item.slug === slug) { found = true; return; }
      next.push(item);
    });
    if (!found) {
      next = next.filter(function (item) {
        if (parent && item.slug === parent) return false;
        if (item.parent === slug) return false;
        if (isDescendant(slug, item.slug) || isDescendant(item.slug, slug)) return false;
        return true;
      });
      next.push({ slug: slug, parent: parent });
    }
    var params = {};
    if (baseQuery) {
      new URLSearchParams(baseQuery).forEach(function (v, k) {
        (params[k] = params[k] || []).push(v);
      });
    }
    if (next.length > 0) {
      params.region = next.map(function (item) { return item.slug; });
    }
    var keys = Object.keys(params).sort();
    if (keys.length === 0) return "/";
    var parts = [];
    keys.forEach(function (k) {
      params[k].forEach(function (v) {
        var sp = new URLSearchParams();
        sp.set(k, v);
        parts.push(sp.toString());
      });
    });
    return "/?" + parts.join("&");
  }
  function matchName(names, q, exact) {
    if (exact ? names === q : names.indexOf(q) === 0) return true;
    if (names.indexOf("|") < 0) return false;
    var parts = names.split("|");
    for (var i = 0; i < parts.length; i++) {
      if (exact ? parts[i] === q : parts[i].indexOf(q) === 0) return true;
    }
    return false;
  }
  function rank(e, q, toks) {
    var code = e[3], name = e[4], label = e[5], full = e[6];
    if (matchName(name, q, true) || (code && code === q) || label === q) return 0;
    if (matchName(name, q, false) || label.indexOf(q) === 0) return 1;
    var padded = " " + full;
    var allWords = true;
    for (var i = 0; i < toks.length; i++) {
      if (padded.indexOf(" " + toks[i]) < 0) { allWords = false; break; }
    }
    if (allWords) return 2;
    if (full.indexOf(q) >= 0) return 3;
    return -1;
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
    if (!places) { load(); return; }
    var toks = q.split(" ");
    var hits = [];
    for (var i = 0; i < places.length; i++) {
      var r = rank(places[i], q, toks);
      if (r >= 0) hits.push({ e: places[i], r: r });
    }
    hits.sort(function (a, b) {
      var ac = depthOf(a.e[0]), bc = depthOf(b.e[0]);
      if (ac !== bc) return ac - bc;
      if (a.r !== b.r) return a.r - b.r;
      return a.e[1] < b.e[1] ? -1 : a.e[1] > b.e[1] ? 1 : 0;
    });
    var n = hits.length;
    var p = el("p", "found");
    var x = el("a", "findclose", "\u00d7");
    x.href = closeURL;
    x.title = "Clear place search";
    x.setAttribute("aria-label", x.title);
    x.addEventListener("click", function (ev) {
      ev.preventDefault();
      box.value = "";
      out.textContent = "";
      box.focus();
    });
    p.appendChild(x);
    if (n === 0) {
      p.appendChild(document.createTextNode("No place matches \u201c" + typed + "\u201d."));
      out.appendChild(p);
      return;
    }
    var msg = n === 1 ? "1 place matches."
      : n > limit ? "Showing " + limit + " of " + n + " matches \u2014 " + narrowHint + "."
      : n + " places match.";
    p.appendChild(document.createTextNode(msg));
    out.appendChild(p);
    var list = el("div", "popgroup");
    var shown = Math.min(n, limit);
    for (var j = 0; j < shown; j++) {
      var item = hits[j].e;
      var on = !!selMap[item[0]];
      var a = el("a", on ? "btn on" : "btn", item[1]);
      a.href = toggleURL(item[0], item[2]);
      a.setAttribute("rel", "nofollow");
      list.appendChild(a);
    }
    out.appendChild(list);
  }
  var ctl = box.closest && box.closest("details.ctl");
  var pmWrap = ctl && ctl.querySelector(".pm-wrap[data-map]");
  var pmLoaded = false, pmLoading = false;

  function pointInPoly(px, py, poly) {
    var inside = false;
    for (var i = 0, j = poly.length - 1; i < poly.length; j = i++) {
      var xi = poly[i][0], yi = poly[i][1];
      var xj = poly[j][0], yj = poly[j][1];
      if (((yi > py) !== (yj > py)) && (px < (xj - xi) * (py - yi) / (yj - yi) + xi)) {
        inside = !inside;
      }
    }
    return inside;
  }

  function multiURL(slugs) {
    var params = new URLSearchParams(baseQuery);
    params.delete("region");
    params.delete("place");
    params.delete("page");
    for (var i = 0; i < slugs.length; i++) params.append("region", slugs[i]);
    var qs = params.toString();
    return qs ? "/?" + qs : "/";
  }

  function initPlaceMap() {
    if (!pmWrap || pmLoaded || pmLoading) return;
    pmLoading = true;
    var mapURL = pmWrap.getAttribute("data-map");
    var stage = pmWrap.querySelector(".pm-stage");
    var status = pmWrap.querySelector(".pm-status");
    var lassoBtn = pmWrap.querySelector(".pm-lasso");
    var active = {};
    (pmWrap.getAttribute("data-active") || "").split("|").forEach(function (p) {
      if (!p) return;
      var eq = p.indexOf("=");
      if (eq > 0) active[p.slice(0, eq)] = p.slice(eq + 1);
    });
    fetch(mapURL).then(function (r) { return r.json(); }).then(function (d) {
      pmLoaded = true;
      pmLoading = false;
      var ns = "http://www.w3.org/2000/svg";
      function svgel(tag, attrs) {
        var e = document.createElementNS(ns, tag);
        for (var k in attrs) e.setAttribute(k, attrs[k]);
        return e;
      }
      var svg = svgel("svg", {
        "class": "pm-svg",
        viewBox: "0 0 " + d.w + " " + d.h,
        role: "img",
        "aria-label": "Interactive world map for selecting places"
      });
      if (d.o) svg.appendChild(svgel("path", { "class": "pm-ocean", d: d.o }));
      var items = [];
      (d.l || []).forEach(function (r) {
        var st = active[r.s] || "";
        var cls = "pm-land" + (st ? " " + st : "");
        var path = svgel("path", { "class": cls, d: r.d, "data-slug": r.s, "data-name": r.n });
        var t = svgel("title", {});
        t.textContent = r.n;
        path.appendChild(t);
        svg.appendChild(path);
        items.push({ el: path, slug: r.s, name: r.n, x: r.cx, y: r.cy });
      });
      (d.m || []).forEach(function (m) {
        var st = active[m.s] || "";
        var cls = "pm-sea" + (st ? " " + st : "");
        var c = svgel("circle", { "class": cls, cx: m.x, cy: m.y, r: "4.2", "data-slug": m.s, "data-name": m.n });
        var t = svgel("title", {});
        t.textContent = m.n;
        c.appendChild(t);
        svg.appendChild(c);
        items.push({ el: c, slug: m.s, name: m.n, x: m.x, y: m.y });
      });
      var loopEl = svgel("path", { "class": "pm-loop", d: "" });
      svg.appendChild(loopEl);
      stage.textContent = "";
      stage.appendChild(svg);

      var defaultMsg = "Click a region, or circle several";
      var lassoMode = false;
      var drawing = false;
      var poly = [];

      function setLasso(on) {
        lassoMode = on;
        lassoBtn.setAttribute("aria-pressed", on ? "true" : "false");
        lassoBtn.classList.toggle("on", on);
        svg.classList.toggle("lasso", on);
        status.textContent = on ? "Drag a loop around regions to select" : defaultMsg;
      }
      lassoBtn.addEventListener("click", function () { setLasso(!lassoMode); });

      function svgPoint(e) {
        var rect = svg.getBoundingClientRect();
        return [
          (e.clientX - rect.left) / rect.width * d.w,
          (e.clientY - rect.top) / rect.height * d.h
        ];
      }

      svg.addEventListener("pointerover", function (e) {
        if (lassoMode || drawing) return;
        var s = e.target && e.target.getAttribute && e.target.getAttribute("data-slug");
        if (!s) return;
        var nm = e.target.getAttribute("data-name") || s;
        status.textContent = nm + (active[s] === "on" ? " \u2014 click to remove" : " \u2014 click to select");
      });
      svg.addEventListener("pointerleave", function () {
        if (!lassoMode && !drawing) status.textContent = defaultMsg;
      });
      svg.addEventListener("click", function (e) {
        if (lassoMode) return;
        var s = e.target && e.target.getAttribute && e.target.getAttribute("data-slug");
        if (!s) return;
        location.href = toggleURL(s, "");
      });

      svg.addEventListener("pointerdown", function (e) {
        if (!lassoMode || (e.button && e.button !== 0)) return;
        e.preventDefault();
        drawing = true;
        poly = [svgPoint(e)];
        loopEl.setAttribute("d", "M" + poly[0][0].toFixed(1) + " " + poly[0][1].toFixed(1));
        if (svg.setPointerCapture) { try { svg.setPointerCapture(e.pointerId); } catch (err) {} }
      });
      svg.addEventListener("pointermove", function (e) {
        if (!drawing) return;
        var pt = svgPoint(e);
        var prev = poly[poly.length - 1];
        if ((pt[0] - prev[0]) * (pt[0] - prev[0]) + (pt[1] - prev[1]) * (pt[1] - prev[1]) < 9) return;
        poly.push(pt);
        var parts = ["M" + poly[0][0].toFixed(1) + " " + poly[0][1].toFixed(1)];
        for (var i = 1; i < poly.length; i++) parts.push("L" + poly[i][0].toFixed(1) + " " + poly[i][1].toFixed(1));
        parts.push("Z");
        loopEl.setAttribute("d", parts.join(""));
        var hits = 0;
        for (var j = 0; j < items.length; j++) {
          var inside = poly.length >= 3 && pointInPoly(items[j].x, items[j].y, poly);
          items[j].el.classList.toggle("pick", inside);
          if (inside) hits++;
        }
        status.textContent = hits === 0 ? "Keep circling regions\u2026" : (hits === 1 ? "1 region circled \u2014 release to apply" : hits + " regions circled \u2014 release to apply");
      });
      function finishLoop(e) {
        if (!drawing) return;
        drawing = false;
        if (svg.releasePointerCapture) { try { svg.releasePointerCapture(e.pointerId); } catch (err) {} }
        var picked = [];
        for (var j = 0; j < items.length; j++) {
          if (poly.length >= 3 && pointInPoly(items[j].x, items[j].y, poly)) {
            picked.push(items[j].slug);
          }
          items[j].el.classList.remove("pick");
        }
        loopEl.setAttribute("d", "");
        if (picked.length > 0) {
          location.href = multiURL(picked);
        } else {
          status.textContent = "No regions inside loop \u2014 try a wider circle";
        }
      }
      svg.addEventListener("pointerup", finishLoop);
      svg.addEventListener("pointercancel", finishLoop);
    }).catch(function () { pmLoading = false; });
  }

  if (ctl) {
    ctl.addEventListener("toggle", function () {
      if (ctl.open) { load(); initPlaceMap(); }
    });
    if (ctl.open) { load(); initPlaceMap(); }
  }
  box.addEventListener("focus", load);
  box.addEventListener("input", render);

  // Dynamic "Find a family" filter inside the Family popover (decisions.familySearchBox)
  // and the Taxonomy "Jump to family" popover (decisions.orderByTaxonomy).
  function bindFamilyFilter(inputSel, statusSel, isJump) {
    var inp = document.querySelector(inputSel);
    if (!inp) return;
    var pop = inp.closest && inp.closest(".pop");
    var det = inp.closest && inp.closest("details.ctl");
    var status = pop && pop.querySelector(statusSel);
    var groups = pop ? Array.prototype.slice.call(pop.querySelectorAll(".popgroup")) : [];
    groups = groups.filter(function (g) { return !!g.querySelector(".lbl"); });
    var items = groups.map(function (g) {
      var ord = isJump && g.querySelector(".lbl") ? (g.querySelector(".lbl").textContent || "") : "";
      var btns = Array.prototype.slice.call(g.querySelectorAll(".chipwrap, a.btn, a.chip")).filter(function (el) {
        if (el.classList.contains("chipwrap")) return true;
        return !el.closest(".chipwrap");
      }).map(function (el) {
        var a = el.classList.contains("chipwrap") ? el.querySelector("a.chip, a.btn") : el;
        var parts = Array.prototype.map.call(a.childNodes, function (n) { return n.textContent || ""; });
        parts.push(a.getAttribute("title") || "");
        if (ord) parts.push(ord);
        return { el: el, norm: normalize(parts.join(" ")) };
      });
      return { grp: g, btns: btns };
    });
    function filter() {
      var raw = inp.value.trim();
      var q = normalize(raw);
      var toks = q ? q.split(" ") : [];
      var shown = 0;
      items.forEach(function (g) {
        var grpShown = 0;
        g.btns.forEach(function (b) {
          var ok = true;
          for (var i = 0; i < toks.length; i++) {
            if (b.norm.indexOf(toks[i]) < 0) { ok = false; break; }
          }
          b.el.hidden = !ok;
          if (ok) { grpShown++; shown++; }
        });
        g.grp.hidden = grpShown === 0;
      });
      if (status) {
        if (!raw) status.textContent = "";
        else if (shown === 0) status.textContent = "No family matches \u201c" + raw + "\u201d.";
        else status.textContent = shown === 1 ? "1 family matches." : shown + " families match.";
      }
    }
    inp.addEventListener("input", filter);
    inp.addEventListener("keydown", function (e) {
      if (e.key === "Escape") {
        if (inp.value) {
          e.stopPropagation();
          inp.value = "";
          filter();
        } else if (isJump && det) {
          det.open = false;
        }
      } else if (e.key === "Enter" && isJump) {
        for (var i = 0; i < items.length; i++) {
          for (var j = 0; j < items[i].btns.length; j++) {
            if (!items[i].btns[j].el.hidden) {
              e.preventDefault();
              if (det) det.open = false;
              location.href = items[i].btns[j].el.getAttribute("href");
              return;
            }
          }
        }
      }
    });
    if (isJump && det) {
      det.addEventListener("toggle", function () {
        if (det.open) inp.focus();
      });
      pop.addEventListener("click", function (e) {
        if (e.target.closest && e.target.closest("a.chip, a.btn")) {
          det.open = false;
        }
      });
      document.addEventListener("click", function (e) {
        if (det.open && !det.contains(e.target)) det.open = false;
      });
    }
  }
  bindFamilyFilter(".famfilter", ".famstatus", false);
  bindFamilyFilter(".jumpfilter", ".jumpstatus", true);

  // Lazy-load genus choices from /genera.json and anchor every .subpop directly
  // below its clicked chip inside tall .popgroup blocks (decisions.genusFilters).
  var generaCache = null;
  var generaReq = null;
  function loadGenera(url, cb) {
    if (generaCache) { cb(generaCache); return; }
    if (!generaReq) {
      generaReq = fetch(url).then(function (r) {
        if (!r.ok) throw new Error(r.status);
        return r.json();
      }).then(function (d) { generaCache = d; return d; });
    }
    generaReq.then(cb, function () {});
  }
  function genusToggleURL(fam, g) {
    var sp = new URLSearchParams(window.location.search);
    sp.delete("page");
    var curFams = sp.getAll("family").filter(function (f) { return f && f !== fam; });
    var curGen = sp.getAll("genus").filter(Boolean);
    var idx = curGen.indexOf(g);
    if (idx >= 0) curGen.splice(idx, 1);
    else curGen.push(g);
    sp.delete("family");
    curFams.forEach(function (f) { sp.append("family", f); });
    sp.delete("genus");
    curGen.forEach(function (x) { sp.append("genus", x); });
    var qs = sp.toString();
    return qs ? "/?" + qs : "/";
  }
  function populateGenera(det) {
    if (det.getAttribute("data-loaded") === "1") return;
    var fam = det.getAttribute("data-sub");
    var ctl = det.closest('details[data-ctl="Family"]');
    var url = ctl && ctl.getAttribute("data-genera");
    var pop = det.querySelector(".subpop");
    if (!fam || !url || !pop) return;
    det.setAttribute("data-loaded", "1");
    loadGenera(url, function (data) {
      var list = data && data[fam];
      if (!list || !list.length) return;
      var active = new Set(new URLSearchParams(window.location.search).getAll("genus"));
      var frag = document.createDocumentFragment();
      for (var i = 0; i < list.length; i++) {
        var row = list[i];
        var a = document.createElement("a");
        a.className = "btn genus-opt" + (active.has(row[0]) ? " on" : "");
        a.href = genusToggleURL(fam, row[0]);
        a.rel = "nofollow";
        if (row[2]) a.title = row[2];
        var it = document.createElement("i");
        it.textContent = row[0];
        a.appendChild(it);
        if (row[1]) {
          a.appendChild(document.createTextNode(" "));
          var em = document.createElement("em");
          em.textContent = row[1];
          a.appendChild(em);
        }
        frag.appendChild(a);
      }
      pop.appendChild(frag);
    });
  }
  function positionSubpop(det) {
    var pop = det.querySelector(".subpop");
    var grp = det.closest(".popgroup");
    if (!pop || !grp) return;
    var anchor = det.closest(".chipwrap") || det;
    pop.style.top = (anchor.offsetTop + anchor.offsetHeight + 4) + "px";
  }
  document.addEventListener("toggle", function (e) {
    var det = e.target;
    if (!det || !det.classList || !det.classList.contains("subdrop") || !det.open) return;
    positionSubpop(det);
    if (det.getAttribute("data-lazy") === "genera") populateGenera(det);
  }, true);
})();
