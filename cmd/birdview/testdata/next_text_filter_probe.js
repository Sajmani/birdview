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

// Drives /'s text filter and find box for TestTextFilterInTheBrowser.
// Behavior is selected by #textprobe=submit | active | phone in the fragment.
window.addEventListener("load", function () {
  var params = new URLSearchParams(location.hash.slice(1));
  var mode = params.get("textprobe");
  if (!mode) return;
  var form = document.querySelector("form.search");
  var box = document.querySelector('form.search input[name="q"]');
  var out = { mode: mode };
  function done() {
    document.documentElement.setAttribute("data-probe", JSON.stringify(out));
  }
  if (!form || !box) {
    out.error = "missing search form or box";
    done();
    return;
  }
  box.focus();
  box.dispatchEvent(new Event("focus"));
  setTimeout(function () {
    if (mode === "submit") {
      box.value = "";
      var evEmpty = new Event("submit", { bubbles: true, cancelable: true });
      var okEmpty = form.dispatchEvent(evEmpty);
      out.emptyPrevented = evEmpty.defaultPrevented && !okEmpty;

      box.value = "   ---   ";
      var evPunct = new Event("submit", { bubbles: true, cancelable: true });
      var okPunct = form.dispatchEvent(evPunct);
      out.punctPrevented = evPunct.defaultPrevented && !okPunct;

      box.value = "  crow  ";
      var evValid = new Event("submit", { bubbles: true, cancelable: true });
      var okValid = form.dispatchEvent(evValid);
      out.validPrevented = evValid.defaultPrevented || !okValid;
      out.validValue = box.value;
      out.formEntries = Array.from(new FormData(form).entries());

      box.value = "a";
      box.dispatchEvent(new Event("input", { bubbles: true }));
      var f = document.querySelector(".finds .found");
      var x = f && f.querySelector("a.findclose");
      var fl = f && f.querySelector("a.btn.findfilter");
      out.overLimitFound = f ? f.textContent.replace(x ? x.textContent : "", "") : "";
      out.overLimitFilterHref = fl ? fl.getAttribute("href") : "";
      done();
      return;
    }

    if (mode === "active") {
      out.initialValue = box.value;
      var chip = document.querySelector(".qchip");
      var clear = document.querySelector(".qchip a.qclear");
      out.chipText = chip ? chip.textContent.replace(/\s+/g, " ").trim() : "";
      out.clearHref = clear ? clear.getAttribute("href") : "";

      box.value = "crow";
      box.dispatchEvent(new Event("input", { bubbles: true }));
      out.pinHrefs = [];
      document.querySelectorAll(".finds li a.pin").forEach(function (a) {
        out.pinHrefs.push(a.getAttribute("href"));
      });
      var fl2 = document.querySelector(".finds .found a.btn.findfilter");
      out.filterHref = fl2 ? fl2.getAttribute("href") : "";
      done();
      return;
    }

    if (mode === "phone") {
      function checkBoxFit(el, boxEl) {
        var br = boxEl.getBoundingClientRect();
        var cs = getComputedStyle(boxEl);
        var left = br.left + parseFloat(cs.borderLeftWidth);
        var right = br.right - parseFloat(cs.borderRightWidth);
        var walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
        var n, bad = [];
        while ((n = walker.nextNode())) {
          if (!n.nodeValue.trim()) continue;
          var r = document.createRange();
          r.selectNodeContents(n);
          var tr = r.getBoundingClientRect();
          if (tr.width < 1 || tr.height < 1) continue;
          if (tr.right > right + 1 || tr.left < left - 1) {
            bad.push({ text: n.nodeValue.trim(), left: tr.left, right: tr.right, boxLeft: left, boxRight: right });
          }
        }
        return bad;
      }
      function snapshot(q) {
        if (q !== null) {
          box.value = q;
          box.dispatchEvent(new Event("input", { bubbles: true }));
        }
        var w = document.documentElement.clientWidth;
        var sw = document.documentElement.scrollWidth;
        var maxRight = 0;
        document.querySelectorAll(".searchrow, .searchrow *, .finds, .finds *").forEach(function (el) {
          var r = el.getBoundingClientRect();
          if (r.width > 0 && r.right > maxRight) maxRight = r.right;
        });
        var boxBleed = [];
        [".qchip", ".qclear", ".finds .findfilter", ".finds .findclose"].forEach(function (sel) {
          var el = document.querySelector(sel);
          if (el) boxBleed = boxBleed.concat(checkBoxFit(el, el));
        });
        var sizes = {};
        [".qchip", ".qclear", ".finds .found", ".finds .findfilter", ".finds .findclose", 'form.search input[name="q"]'].forEach(function (sel) {
          var el = document.querySelector(sel);
          if (el) sizes[sel] = Math.round(parseFloat(getComputedStyle(el).fontSize) * 10) / 10;
        });
        var f = document.querySelector(".finds .found");
        var x = f && f.querySelector("a.findclose");
        var fl = f && f.querySelector("a.btn.findfilter");
        return {
          query: q,
          width: w,
          scrollWidth: sw,
          bodyFontSize: Math.round(parseFloat(getComputedStyle(document.body).fontSize) * 10) / 10,
          maxRight: Math.round(maxRight * 10) / 10,
          boxBleed: boxBleed,
          sizes: sizes,
          found: f ? f.textContent.replace(x ? x.textContent : "", "") : "",
          filterHref: fl ? fl.getAttribute("href") : "",
          listCount: document.querySelectorAll(".finds li").length
        };
      }
      out.states = [snapshot(null), snapshot("a"), snapshot("crow")];
      done();
      return;
    }

    out.error = "unknown mode " + mode;
    done();
  }, 1000);
});
