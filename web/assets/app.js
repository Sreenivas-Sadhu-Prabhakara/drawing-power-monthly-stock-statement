/* Drawing power & monthly stock statement — interface.
   All arithmetic happens on the server in integer paise; this file only shows
   what it returns and sends what was typed, as typed. Every user-typed string
   goes into the page through textContent, never innerHTML. */
(function () {
  "use strict";

  var state = null, current = 0, editing = { stock: 0, debtors: 0, creditors: 0 };
  var $ = function (id) { return document.getElementById(id); };

  // ---------- helpers ----------
  function h(tag, attrs) {
    var el = document.createElement(tag);
    if (attrs) for (var k in attrs) {
      if (attrs[k] == null || attrs[k] === false) continue;
      if (k === "text") el.textContent = attrs[k];
      else if (k === "class") el.className = attrs[k];
      else if (k.slice(0, 2) === "on") el.addEventListener(k.slice(2), attrs[k]);
      else el.setAttribute(k, attrs[k] === true ? "" : attrs[k]);
    }
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c == null) continue;
      if (Array.isArray(c)) c.forEach(function (x) { if (x != null) el.appendChild(typeof x === "string" ? document.createTextNode(x) : x); });
      else el.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return el;
  }
  function clear(el) { while (el.firstChild) el.removeChild(el.firstChild); return el; }

  // Paise to Indian-grouped rupees. Integers only.
  function rs(p) {
    var neg = p < 0; if (neg) p = -p;
    var whole = Math.floor(p / 100), frac = p % 100, d = String(whole);
    if (d.length > 3) {
      var head = d.slice(0, -3), tail = d.slice(-3), parts = [];
      while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
      parts.unshift(head); d = parts.join(",") + "," + tail;
    }
    return (neg ? "-" : "") + "₹" + d + "." + (frac < 10 ? "0" : "") + frac;
  }
  // Paise back to plain text for an edit box ("123456.78"), so it parses again.
  function plain(p) { return Math.floor(p / 100) + "." + (p % 100 < 10 ? "0" : "") + (p % 100); }
  function pct(bp) { var s = (bp / 100).toFixed(2).replace(/\.?0+$/, ""); return s + "%"; }

  function flash(msg, level) {
    var f = $("flash"); f.textContent = msg; f.hidden = !msg;
    if (level) f.setAttribute("data-level", level); else f.removeAttribute("data-level");
  }

  function api(method, url, body, raw) {
    var opt = { method: method, headers: {} };
    if (body != null) { opt.body = raw ? body : JSON.stringify(body); opt.headers["Content-Type"] = raw ? "text/csv" : "application/json"; }
    return fetch(url, opt).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) throw new Error(j.error || ("the tool answered " + r.status));
        return j;
      });
    });
  }
  function act(method, url, body, okMsg, raw) {
    return api(method, url, body, raw).then(function (j) { flash(okMsg, "ok"); return load().then(function () { return j; }); })
      .catch(function (e) { flash(e.message, "bad"); $("flash").scrollIntoView({ block: "center" }); throw e; });
  }

  function view() {
    if (!state) return null;
    for (var i = 0; i < state.statements.length; i++) if (state.statements[i].statement.id === current) return state.statements[i];
    return null;
  }
  function isDraft() { var v = view(); return v && v.statement.status === "draft"; }

  function statusText(st) {
    if (st.status === "draft") return st.revises ? "Draft revision of no. " + st.revises : "Draft";
    if (st.supersededBy) return "Finalised, superseded by no. " + st.supersededBy;
    return "Finalised";
  }

  // A table that stacks into labelled rows on a phone.
  function table(cols, rows, opts) {
    opts = opts || {};
    var thead = h("thead", null, h("tr", null, cols.map(function (c) { return h("th", { class: c.num ? "num" : null, text: c.label }); })));
    var tbody = h("tbody");
    rows.forEach(function (r) {
      var tr = h("tr", { class: r._class || null });
      cols.forEach(function (c, i) {
        var v = r[i], td = h("td", { "data-label": c.label, class: c.num ? "num" : (r._cellClass && r._cellClass[i]) || null });
        if (v instanceof Node) td.appendChild(v); else td.textContent = v == null ? "" : String(v);
        tr.appendChild(td);
      });
      tbody.appendChild(tr);
    });
    var tfoot = null;
    if (opts.total) {
      tfoot = h("tfoot", null, h("tr", { class: "total" }, opts.total.map(function (v, i) { return h("td", { "data-label": cols[i].label, class: cols[i].num ? "num" : null, text: v }); })));
    }
    return h("div", { class: "tablewrap", tabindex: "0", role: "region", "aria-label": opts.label || "table" }, h("table", { class: "breakdown stack" }, thead, tbody, tfoot));
  }

  function fillSelect(sel, list, blank) {
    clear(sel);
    if (blank) sel.appendChild(h("option", { value: "", text: blank }));
    list.forEach(function (o) { sel.appendChild(h("option", { value: o.code, text: o.label })); });
  }

  // ---------- loading ----------
  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      $("data-file").textContent = s.dataFile; $("data-path").textContent = s.dataFile;
      var ids = s.statements.map(function (v) { return v.statement.id; });
      if (ids.indexOf(current) < 0) current = s.latestId || ids[0] || 0;
      render();
    }).catch(function (e) { flash("Could not load the statements: " + e.message, "bad"); });
  }

  function render() {
    var pick = clear($("pick"));
    if (!state.statements.length) pick.appendChild(h("option", { value: "", text: "No statement yet: start one under Statements" }));
    state.statements.forEach(function (v) {
      var st = v.statement;
      pick.appendChild(h("option", { value: String(st.id), text: "No. " + st.id + " · as on " + st.asOf + " · " + statusText(st) }));
    });
    pick.value = current ? String(current) : "";
    var v = view();
    $("pick-status").textContent = v ? (isDraft() ? "Draft: you can edit it." : "Finalised: read only. Revise it to correct it.") : "";
    renderList(); renderTerms(); renderStock(); renderDebtors(); renderCreditors(); renderDP(); renderPrint();
    document.querySelectorAll("#panel-terms input, #panel-stock form input, #panel-stock form select, #panel-stock form button, #panel-debtors form input, #panel-debtors form select, #panel-debtors form button, #panel-creditors form input, #panel-creditors form button, #panel-dp form input, #panel-dp form button, #panel-terms button, .importbox input, .importbox button")
      .forEach(function (el) { el.disabled = !isDraft(); });
  }

  function noStatement(el) {
    clear(el).appendChild(h("p", { class: "empty", text: "No statement is open. Start one under Statements." }));
  }

  // ---------- statements ----------
  function renderList() {
    var el = clear($("list"));
    if (!state.statements.length) { el.appendChild(h("p", { class: "empty", text: "No statements yet. Pick the date the figures are as on and start one." })); return; }
    var rows = state.statements.map(function (v) {
      var st = v.statement, r = v.result, acts = h("span", { class: "acts" });
      acts.appendChild(h("button", { type: "button", class: "mini", text: "Open", onclick: function () { current = st.id; render(); showTab("dp"); } }));
      if (st.status === "draft") {
        acts.appendChild(h("button", { type: "button", class: "mini", text: "Finalise", onclick: function () {
          if (!confirm("Finalise statement no. " + st.id + " as on " + st.asOf + "? It cannot be edited afterwards, only revised.")) return;
          act("POST", "api/finalise?id=" + st.id, null, "Statement no. " + st.id + " finalised.");
        } }));
        acts.appendChild(h("button", { type: "button", class: "mini danger", text: "Delete draft", onclick: function () {
          if (!confirm("Delete draft statement no. " + st.id + " and every line in it?")) return;
          act("DELETE", "api/statement?id=" + st.id, null, "Draft deleted.");
        } }));
      } else if (!st.supersededBy) {
        acts.appendChild(h("button", { type: "button", class: "mini", text: "Revise", onclick: function () {
          act("POST", "api/revise?id=" + st.id, null, "A draft revision is open. Correct it, confirm the terms and finalise it.").then(function (j) { current = j.id; render(); });
        } }));
      }
      var dpText = r.missing.length ? "incomplete" : r.issues.some(function (i) { return i.level === "block"; }) ? "unreliable: has errors" : rs(r.availableDP);
      return ["No. " + st.id, st.asOf, statusText(st) + (r.stale && !st.supersededBy ? " · older than three months" : ""), dpText, r.verdict.head, acts];
    });
    el.appendChild(table([{ label: "No." }, { label: "As on" }, { label: "Status" }, { label: "Drawing power", num: true }, { label: "Verdict" }, { label: "Actions" }], rows, { label: "Statements" }));
  }

  // ---------- terms ----------
  function renderTerms() {
    var v = view(), note = $("terms-state");
    var ids = ["t-borrower", "t-account", "t-bank", "t-branch", "t-sref", "t-sdate", "t-limit", "t-cutoff", "t-smargin", "t-dmargin"];
    if (!v) { ids.forEach(function (i) { $(i).value = ""; }); $("t-confirmed").checked = false; note.textContent = "Start a statement first."; return; }
    var t = v.statement.terms;
    $("t-borrower").value = t.borrower; $("t-account").value = t.accountRef; $("t-bank").value = t.bank; $("t-branch").value = t.branch;
    $("t-sref").value = t.sanctionRef; $("t-sdate").value = t.sanctionDate || "";
    $("t-limit").value = t.limit == null ? "" : plain(t.limit);
    $("t-cutoff").value = t.cutoffDays == null ? "" : String(t.cutoffDays);
    $("t-smargin").value = t.stockMargin == null ? "" : String(t.stockMargin / 100);
    $("t-dmargin").value = t.debtorMargin == null ? "" : String(t.debtorMargin / 100);
    $("t-confirmed").checked = t.confirmed;
    note.className = "note" + (t.confirmed ? " ok" : " bad");
    note.textContent = t.confirmed ? "Confirmed against the sanction letter (recorded " + t.confirmedAt + ")."
      : "Not confirmed: every result for this statement is a DRAFT and it cannot be finalised." + (v.result.missing.length ? " Still to enter: " + v.result.missing.join("; ") + "." : "");
  }
  // Any change to a figure un-ticks the box: a confirmation is of particular numbers.
  document.querySelectorAll("#terms-form .fig").forEach(function (el) { el.addEventListener("input", function () { $("t-confirmed").checked = false; }); });
  $("terms-form").addEventListener("submit", function (e) {
    e.preventDefault();
    act("PUT", "api/terms?id=" + current, {
      borrower: $("t-borrower").value, accountRef: $("t-account").value, bank: $("t-bank").value, branch: $("t-branch").value,
      sanctionRef: $("t-sref").value, sanctionDate: $("t-sdate").value, limit: $("t-limit").value, cutoffDays: $("t-cutoff").value,
      stockMargin: $("t-smargin").value, debtorMargin: $("t-dmargin").value, confirmed: $("t-confirmed").checked
    }, "Sanction terms saved.").catch(function () {});
  });

  // ---------- lines ----------
  function lineButtons(section, line, fill) {
    if (!isDraft()) return h("span", { class: "hint", text: "read only" });
    return h("span", { class: "acts" },
      h("button", { type: "button", class: "mini", text: "Edit", "aria-label": "Edit line " + line.id, onclick: function () { editing[section] = line.id; fill(line); } }),
      h("button", { type: "button", class: "mini danger", text: "Delete", "aria-label": "Delete line " + line.id, onclick: function () {
        act("DELETE", "api/line?id=" + current + "&section=" + section + "&line=" + line.id, null, "Line deleted.");
      } }));
  }
  function setEditing(section, saveId, cancelId, addText) {
    $(saveId).textContent = editing[section] ? "Save changes to line " + editing[section] : addText;
    $(cancelId).hidden = !editing[section];
  }

  function fillStock(l) {
    $("s-category").value = l.category; $("s-description").value = l.description; $("s-quantity").value = l.quantity;
    $("s-unit").value = l.unit; $("s-value").value = plain(l.value); $("s-exclude").value = l.exclude; $("s-note").value = l.note;
    setEditing("stock", "stock-save", "stock-cancel", "Add stock line"); $("s-description").focus();
  }
  function renderStock() {
    var el = $("stock-table"), v = view();
    setEditing("stock", "stock-save", "stock-cancel", "Add stock line");
    if (!v) return noStatement(el);
    var r = v.result; clear(el);
    if (!r.stockRows.length) { el.appendChild(h("p", { class: "empty", text: "No stock entered for this statement." })); return; }
    var cat = {}; state.categories.forEach(function (c) { cat[c.code] = c.label; });
    var rows = r.stockRows.map(function (l) {
      var row = [cat[l.category] || l.category, l.description, l.quantity ? l.quantity + (l.unit ? " " + l.unit : "") : "—", rs(l.value),
        l.counted ? "Counted" : "Left out: " + l.why + (l.note ? " (" + l.note + ")" : ""), lineButtons("stock", l, fillStock)];
      row._cellClass = { 4: l.counted ? null : "warncell" };
      return row;
    });
    el.appendChild(table([{ label: "Category" }, { label: "Description" }, { label: "Quantity" }, { label: "Value", num: true }, { label: "Drawing power" }, { label: "" }], rows,
      { label: "Stock lines", total: ["Total", "", "", rs(r.stockTotal), "Counted " + rs(r.stockCounted), ""] }));
  }
  function stockBody() {
    return { category: $("s-category").value, description: $("s-description").value, quantity: $("s-quantity").value, unit: $("s-unit").value,
      value: $("s-value").value, exclude: $("s-exclude").value, note: $("s-note").value };
  }

  function fillDebtor(d) {
    $("d-party").value = d.party; $("d-invoice").value = d.invoice; $("d-date").value = d.invoiceDate;
    $("d-amount").value = plain(d.amount); $("d-exclude").value = d.exclude; $("d-note").value = d.note;
    setEditing("debtors", "debtor-save", "debtor-cancel", "Add book debt"); $("d-party").focus();
  }
  function renderDebtors() {
    var el = $("debtor-table"), ages = clear($("debtor-ages")), v = view();
    setEditing("debtors", "debtor-save", "debtor-cancel", "Add book debt");
    if (!v) return noStatement(el);
    var r = v.result, t = v.statement.terms; clear(el);
    $("d-date").max = v.statement.asOf;
    if (!r.debtorRows.length) { el.appendChild(h("p", { class: "empty", text: "No book debts entered for this statement." })); return; }
    ages.appendChild(h("div", { class: "stats" }, r.buckets.map(function (b) {
      return h("div", { class: "stat" }, h("div", { class: "k", text: b.label }), h("div", { class: "v", text: rs(b.amount) }), h("div", { class: "s", text: b.count + (b.count === 1 ? " bill" : " bills") }));
    })));
    var label = { eligible: "Counted", "over-age": "Over age", "left-out": "Left out", invalid: "Error", pending: "Not yet counted" };
    var rows = r.debtorRows.map(function (d) {
      var row = [d.party, d.invoice, d.invoiceDate, String(d.ageDays), rs(d.amount),
        label[d.status] + (d.why ? ": " + d.why : "") + (d.note ? " (" + d.note + ")" : ""), lineButtons("debtors", d, fillDebtor)];
      row._cellClass = { 5: d.status === "eligible" ? null : (d.status === "invalid" ? "badcell" : "warncell") };
      return row;
    });
    el.appendChild(table([{ label: "Customer" }, { label: "Invoice" }, { label: "Date" }, { label: "Age (days)", num: true }, { label: "Amount", num: true }, { label: "Drawing power" }, { label: "" }], rows,
      { label: "Book debts", total: ["Total", "", "", "", rs(r.debtorsTotal), "Eligible " + rs(r.debtorsEligible) + (t.cutoffDays == null ? " (age limit not entered)" : " (up to " + t.cutoffDays + " days)"), ""] }));
  }
  function debtorBody() {
    return { party: $("d-party").value, invoice: $("d-invoice").value, invoiceDate: $("d-date").value, amount: $("d-amount").value, exclude: $("d-exclude").value, note: $("d-note").value };
  }

  function fillCreditor(c) {
    $("c-party").value = c.party; $("c-ref").value = c.ref; $("c-amount").value = plain(c.amount);
    setEditing("creditors", "creditor-save", "creditor-cancel", "Add creditor"); $("c-party").focus();
  }
  function renderCreditors() {
    var el = $("creditor-table"), v = view();
    setEditing("creditors", "creditor-save", "creditor-cancel", "Add creditor");
    if (!v) return noStatement(el);
    var st = v.statement; clear(el);
    if (!st.creditors.length) { el.appendChild(h("p", { class: "empty", text: "No creditors entered. If suppliers are owed for any of the stock, enter them: leaving them out overstates drawing power." })); return; }
    el.appendChild(table([{ label: "Supplier" }, { label: "Bill" }, { label: "Amount", num: true }, { label: "" }],
      st.creditors.map(function (c) { return [c.party, c.ref || "—", rs(c.amount), lineButtons("creditors", c, fillCreditor)]; }),
      { label: "Creditors", total: ["Total", "", rs(v.result.creditorsTotal), ""] }));
  }

  function wireLineForm(formId, section, body, cancelId, resetFn) {
    $(formId).addEventListener("submit", function (e) {
      e.preventDefault();
      var line = editing[section], url = "api/line?id=" + current + "&section=" + section + (line ? "&line=" + line : "");
      act("PUT", url, body(), line ? "Line " + line + " saved." : "Line added.").then(function () {
        editing[section] = 0; $(formId).reset(); resetFn(); render();
      }).catch(function () {});
    });
    $(cancelId).addEventListener("click", function () { editing[section] = 0; $(formId).reset(); render(); });
  }

  // ---------- drawing power ----------
  function renderDP() {
    var v = view(), vd = clear($("verdict")), iss = clear($("issues")), wk = clear($("workings"));
    if (!v) { $("p-outstanding").value = ""; $("p-planned").value = ""; return noStatement(vd); }
    var r = v.result, st = v.statement, t = st.terms;
    $("p-outstanding").value = st.position.outstanding == null ? "" : plain(st.position.outstanding);
    $("p-planned").value = st.position.planned ? plain(st.position.planned) : "";
    var level = r.verdict.level;
    vd.appendChild(h("div", { class: "verdict " + level, role: "status" },
      h("div", { class: "vhead", text: (level === "ok" ? "✓ " : level === "unknown" ? "? " : "! ") + r.verdict.head }),
      h("p", { text: r.verdict.text })));
    // No figure tiles while a figure is missing, a line is in error or the statement is stale: an
    // inflated "can still be drawn" beside a "not reliable" verdict is still read as an answer.
    if (level !== "unknown" && !r.stale) {
      vd.appendChild(h("div", { class: "stats" },
        stat("Drawing power available", rs(r.availableDP), r.limitBinds ? "capped at the sanctioned limit" : "computed; under the limit", ""),
        stat("Balance outstanding", r.hasOutstanding ? rs(r.outstanding) : "not entered", r.hasOutstanding ? "utilisation " + pct(r.utilisationBP) : "enter it above", r.excessOverDP > 0 ? "bad" : ""),
        stat(r.excessOverDP > 0 ? "Over drawing power by" : "Can still be drawn", r.hasOutstanding ? rs(r.excessOverDP > 0 ? r.excessOverDP : r.headroom) : "—", r.planned ? "before the planned " + rs(r.planned) : "", r.excessOverDP > 0 ? "bad" : (r.excessPlanned > 0 ? "risk" : "ok"))));
    }
    if (r.draft) iss.appendChild(h("li", { class: "warn", text: "DRAFT: the sanction figures have not been confirmed against the sanction letter (Sanction terms tab)." }));
    r.issues.forEach(function (i) { iss.appendChild(h("li", { class: i.level === "block" ? "bad" : "warn", text: (i.level === "block" ? "Must fix: " : "Check: ") + i.text })); });
    if (r.stale) iss.appendChild(h("li", { class: "bad", text: "This statement is as on " + st.asOf + ", more than three months ago (it ran to " + r.staleAfter + ")." }));
    else iss.appendChild(h("li", { class: "info", text: "This statement can support drawing power until " + r.staleAfter + " (three months from its date)." }));
    var m = function (bp) { return bp == null ? "margin not entered" : "margin " + pct(bp); };
    var rows = [
      ["Stock entered", rs(r.stockTotal)],
      ["Less: stock left out", rs(r.stockLeftOut)],
      ["Stock counted", rs(r.stockCounted)],
      ["Less: unpaid creditors", rs(r.creditorsTotal)],
      ["Paid stock", rs(r.paidStock)],
      ["Less: " + m(t.stockMargin), rs(r.stockMargin)],
      ["Drawing power on stock", rs(r.stockDP)],
      ["Book debts entered", rs(r.debtorsTotal)],
      ["Less: older than " + (t.cutoffDays == null ? "the age limit (not entered)" : t.cutoffDays + " days"), rs(r.debtorsOverAge)],
      ["Less: left out by you", rs(r.debtorsLeftOut)],
      ["Less: lines in error", rs(r.debtorsInvalid)],
      ["Eligible book debts", rs(r.debtorsEligible)]
    ];
    if (r.excessCredit > 0) rows.push(["Less: creditors beyond the stock", rs(r.excessCredit)]);
    rows.push(["Less: " + m(t.debtorMargin), rs(r.debtorMargin)], ["Drawing power on book debts", rs(r.debtorDP)],
      ["Drawing power computed", rs(r.computedDP)], ["Sanctioned limit", t.limit == null ? "not entered" : rs(r.limit)], ["Drawing power available", rs(r.availableDP)]);
    var bold = { "Paid stock": 1, "Drawing power on stock": 1, "Eligible book debts": 1, "Drawing power on book debts": 1, "Drawing power available": 1 };
    wk.appendChild(h("h3", { class: "sub", text: level === "unknown" ? "Workings so far (not an answer: see above)" : "Workings" }));
    wk.appendChild(h("div", { class: "tablewrap", tabindex: "0", role: "region", "aria-label": "Workings" },
      h("table", { class: "breakdown workings" }, h("tbody", null, rows.map(function (x) {
        return h("tr", { class: bold[x[0]] ? "rowmain" : null }, h("th", { scope: "row", text: x[0] }), h("td", { class: "num", text: x[1] }));
      })))));
  }
  function stat(k, v, s, cls) {
    return h("div", { class: "stat " + (cls || "") }, h("div", { class: "k", text: k }), h("div", { class: "v", text: v }), s ? h("div", { class: "s", text: s }) : null);
  }
  $("position-form").addEventListener("submit", function (e) {
    e.preventDefault();
    act("PUT", "api/position?id=" + current, { outstanding: $("p-outstanding").value, planned: $("p-planned").value }, "Balance saved.").catch(function () {});
  });

  // ---------- print ----------
  function renderPrint() {
    var el = clear($("doc")); $("layout-notice").textContent = state.layoutNotice;
    if (!current) return noStatement(el);
    api("GET", "api/print?id=" + current).then(function (d) {
      clear(el);
      var paper = h("article", { class: "paper-doc" });
      if (d.stamp) paper.appendChild(h("p", { class: "stamp", text: d.stamp }));
      paper.appendChild(h("h2", { class: "doc-title", text: d.title }));
      paper.appendChild(h("dl", { class: "doc-head" }, d.header.map(function (kv) { return [h("dt", { text: kv[0] }), h("dd", { text: kv[1] })]; }).flat()));
      d.sections.forEach(function (s) {
        paper.appendChild(h("h3", { class: "doc-sec", text: s.title }));
        if (!s.rows || !s.rows.length) { paper.appendChild(h("p", { class: "empty", text: s.empty || "Nothing entered." })); return; }
        var cols = s.columns.map(function (c, i) { return { label: c, num: s.num[i] }; });
        paper.appendChild(table(cols, s.rows, { label: s.title, total: s.total && s.total.length ? s.total : null }));
      });
      paper.appendChild(h("h3", { class: "doc-sec", text: "E. Drawing power" }));
      paper.appendChild(h("div", { class: "tablewrap", tabindex: "0", role: "region", "aria-label": "Drawing power summary" },
        h("table", { class: "breakdown workings" }, h("tbody", null, d.summary.map(function (kv) { return h("tr", null, h("th", { scope: "row", text: kv[0] }), h("td", { class: "num", text: kv[1] })); })))));
      paper.appendChild(h("ul", { class: "doc-notes" }, d.notes.map(function (n) { return h("li", { text: n }); })));
      paper.appendChild(h("p", { class: "doc-notice", text: d.notice }));
      paper.appendChild(h("div", { class: "sign" }, h("p", { text: d.sign[0] }), h("div", { class: "signrow" }, h("span", { text: d.sign[1] }), h("span", { text: d.sign[2] }))));
      el.appendChild(paper);
    }).catch(function (e) { el.appendChild(h("p", { class: "empty", text: "Could not lay out the statement: " + e.message })); });
  }
  $("print-btn").addEventListener("click", function () { window.print(); });

  // ---------- imports ----------
  document.querySelectorAll(".importbox").forEach(function (box) {
    var section = box.getAttribute("data-section"), id = "imp-" + section;
    var input = h("input", { type: "file", id: id, accept: ".csv,text/csv" });
    box.appendChild(h("div", { class: "field" }, h("label", { for: id, text: "CSV file" }), input));
    box.appendChild(h("p", { class: "hint", text: "Importing REPLACES every " + (section === "debtors" ? "book debt" : section === "stock" ? "stock line" : "creditor") + " in this draft. One wrong row and nothing is imported. Columns are listed under Rules & data." }));
    box.appendChild(h("button", { type: "button", class: "btn ghost", text: "Import and replace", onclick: function () {
      var f = input.files && input.files[0];
      if (!f) { flash("Choose a CSV file first.", "bad"); return; }
      if (!confirm("Replace this section of statement no. " + current + " with the rows in " + f.name + "?")) return;
      f.text().then(function (txt) {
        return act("POST", "api/import?id=" + current + "&section=" + section, txt, "", true);
      }).then(function (j) { flash("Imported " + j.rows + " row(s) from " + f.name + ".", "ok"); input.value = ""; }).catch(function () {});
    } }));
  });

  // ---------- tabs and start ----------
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false"); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) { b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); }); });

  $("pick").addEventListener("change", function () {
    current = parseInt($("pick").value, 10) || 0;
    // A line being edited belongs to the statement it came from: drop it.
    editing = { stock: 0, debtors: 0, creditors: 0 };
    ["stock-form", "debtor-form", "creditor-form"].forEach(function (f) { $(f).reset(); });
    render();
  });
  $("new-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "api/statements", { asOf: $("new-asof").value }).then(function (j) {
      current = j.id; $("new-asof").value = ""; flash("Statement no. " + j.id + " started. Check the sanction terms next.", "ok");
      return load().then(function () { showTab("terms"); });
    }).catch(function (err) { flash(err.message, "bad"); });
  });

  wireLineForm("stock-form", "stock", stockBody, "stock-cancel", function () {});
  wireLineForm("debtor-form", "debtors", debtorBody, "debtor-cancel", function () {});
  wireLineForm("creditor-form", "creditors", function () { return { party: $("c-party").value, ref: $("c-ref").value, amount: $("c-amount").value }; }, "creditor-cancel", function () {});

  api("GET", "api/state").then(function (s) {
    fillSelect($("s-category"), s.categories);
    fillSelect($("s-exclude"), s.stockExclusions, "Yes, counted");
    fillSelect($("d-exclude"), s.debtorExclusions, "Yes, counted (unless over age)");
    var tb = $("csv-help").querySelector("tbody");
    ["stock", "debtors", "creditors"].forEach(function (k) { tb.appendChild(h("tr", null, h("td", { "data-label": "Section", text: k }), h("td", { "data-label": "Header line" }, h("code", { text: s.csvHeaders[k] })))); });
    var codes = function (l) { return l.map(function (o) { return o.code + " (" + o.label + ")"; }).join(", "); };
    $("codes-help").textContent = "Stock categories: " + codes(s.categories) + ". Stock left out because: " + codes(s.stockExclusions) + ". Book debts left out because: " + codes(s.debtorExclusions) + ".";
  }).then(load);
})();
