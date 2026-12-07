// LoadTest Studio client glue: form toggles, dynamic rows, live run polling.
(function () {
  "use strict";

  // ---------- mode + executor + auth toggles ----------
  function syncMode() {
    const mode = (document.querySelector('input[name="mode"]:checked') || {}).value;
    document.querySelectorAll(".mode-preset").forEach(el => el.classList.toggle("hidden", mode !== "preset"));
    document.querySelectorAll(".mode-custom").forEach(el => el.classList.toggle("hidden", mode !== "custom"));
    document.querySelectorAll(".only-custom").forEach(el => el.classList.toggle("hidden", mode !== "custom"));
    syncExecutor();
  }
  function syncExecutor() {
    const ex = (document.querySelector('input[name="executor"]:checked') || {}).value;
    document.querySelectorAll(".exec").forEach(el => {
      el.classList.toggle("hidden", !el.classList.contains("exec-" + ex));
    });
  }
  function syncAuth() {
    const am = (document.querySelector('input[name="auth_mode"]:checked') || {}).value;
    document.querySelectorAll(".auth").forEach(el => {
      el.classList.toggle("hidden", !el.classList.contains("auth-" + am));
    });
  }
  document.querySelectorAll('input[name="mode"], input[name="executor"], input[name="auth_mode"]').forEach(el =>
    el.addEventListener("change", () => { syncMode(); syncAuth(); }));
  syncMode();
  syncAuth();

  // ---------- stages ----------
  const stagesTable = document.querySelector(".stages");
  const addStage = document.getElementById("add-stage");
  if (stagesTable && addStage) {
    addStage.addEventListener("click", () => {
      const row = stagesTable.querySelector("tr.stage-row").cloneNode(true);
      row.querySelectorAll("input").forEach(i => (i.value = ""));
      stagesTable.appendChild(row);
    });
    stagesTable.addEventListener("click", e => {
      if (e.target.classList.contains("remove-stage")) {
        const rows = stagesTable.querySelectorAll("tr.stage-row");
        if (rows.length > 1) e.target.closest("tr").remove();
      }
    });
  }

  // ---------- endpoint select-all ----------
  const selectAll = document.getElementById("select-all");
  if (selectAll) {
    selectAll.addEventListener("change", () => {
      document.querySelectorAll(".epcheck").forEach(c => (c.checked = selectAll.checked));
    });
  }

  // ---------- catalog add-row ----------
  const addEndpoint = document.getElementById("add-endpoint");
  const rowTemplate = document.getElementById("new-row-template");
  const catalogTable = document.getElementById("catalog-table");
  if (addEndpoint && rowTemplate && catalogTable) {
    addEndpoint.addEventListener("click", () => {
      catalogTable.appendChild(rowTemplate.content.cloneNode(true));
    });
  }

  // ---------- form submit feedback ----------
  const form = document.getElementById("new-test-form");
  if (form) {
    form.addEventListener("submit", () => {
      const btn = document.getElementById("start-btn");
      const hint = document.getElementById("form-hint");
      if (btn) {
        btn.disabled = true;
        btn.textContent = "⏳ Starting…";
      }
      if (hint) hint.textContent = "k6 is being launched — you will land on the live run page.";
      // Failsafe: if navigation is slow or blocked, restore the button.
      setTimeout(() => {
        if (btn) {
          btn.disabled = false;
          btn.textContent = "▶ Start test";
        }
      }, 8000);
    });
  }

  // ---------- live run polling ----------
  function poll() {
    const el = document.querySelector("[data-run-id][data-run-status]");
    if (!el) return;
    const id = el.getAttribute("data-run-id");
    const status = el.getAttribute("data-run-status");
    if (status !== "running" && status !== "pending") return;

    fetch("/api/runs/" + id)
      .then(r => r.json())
      .then(s => {
        document.querySelectorAll(".elapsed").forEach(e => (e.textContent = s.elapsed));
        // Progress bar: percent from k6's own `load [ 37% ] 4 VUs 04.5s/12s` lines.
        document.querySelectorAll(".progress-fill").forEach(f => {
          f.style.width = (s.progress || 0) + "%";
        });
        const label = s.progress
          ? s.progress + "% — " + (s.stage || "") + (s.total ? " / " + s.total : "")
          : "starting…";
        document.querySelectorAll(".progress-label").forEach(l => (l.textContent = label));
        document.querySelectorAll("#progress-label").forEach(l => (l.textContent = label));
        const log = document.getElementById("live-log");
        if (log && s.log_tail) log.textContent = s.log_tail;
        const terminal = ["completed", "breached", "failed", "canceled", "interrupted"];
        if (terminal.includes(s.status)) {
          setTimeout(() => location.reload(), 800);
        } else {
          setTimeout(poll, 1500);
        }
      })
      .catch(() => setTimeout(poll, 3000));
  }
  poll();
})();
