// Live sprint board: polls the board's JSON endpoint every 5 seconds and
// redraws the columns when anything changed. Text is set with textContent
// only, so requirement titles can never inject markup. Without JavaScript
// the server-rendered board still works; it just needs a reload.
(() => {
  "use strict";

  const board = document.querySelector("[data-board-src]");
  if (!board) {
    return;
  }

  const source = board.dataset.boardSrc;
  const projectBase = board.dataset.projectBase;
  const statusText = board.querySelector("[data-board-status-text]");
  const statusLine = board.querySelector("[data-board-status]");
  const announcer = board.querySelector("[data-board-announcer]");
  const columns = ["waiting", "failed", "verified"];
  const codePattern = /^[a-z_]+$/;
  const intervalMs = 5000;
  const maxFailures = 5;

  let timer = null;
  let failures = 0;
  let lastBody = "";
  let placement = currentPlacement();

  // currentPlacement maps requirement id -> column from the rendered page.
  function currentPlacement() {
    const map = new Map();
    for (const status of columns) {
      const list = board.querySelector(`[data-column="${status}"]`);
      if (!list) {
        continue;
      }
      for (const item of list.querySelectorAll("[data-id]")) {
        map.set(item.dataset.id, status);
      }
    }
    return map;
  }

  function card(requirement) {
    const item = document.createElement("li");
    item.className = "board-card";
    item.dataset.id = String(requirement.id);

    const link = document.createElement("a");
    link.className = "board-card-link";
    link.href = `${projectBase}/requirements/${encodeURIComponent(String(requirement.id))}`;
    const code = document.createElement("span");
    code.className = "code";
    code.textContent = requirement.code;
    const title = document.createElement("span");
    title.textContent = requirement.title;
    link.append(code, " ", title);

    const meta = document.createElement("span");
    meta.className = "board-card-meta";
    const priority = document.createElement("span");
    priority.className = "priority-badge";
    if (codePattern.test(requirement.priority)) {
      priority.classList.add(`priority-${requirement.priority}`);
    }
    priority.textContent = requirement.priority_label;
    const tests = document.createElement("span");
    tests.className = "meta-line";
    const testLabel = requirement.test_count === 1 ? board.dataset.testLabelOne : board.dataset.testLabel;
    tests.textContent = `${requirement.test_count} ${testLabel}`;
    meta.append(priority, tests);

    item.append(link, meta);
    return item;
  }

  function render(data) {
    const next = new Map();
    const moved = [];
    for (const column of data.columns) {
      if (!columns.includes(column.status)) {
        continue;
      }
      const list = board.querySelector(`[data-column="${column.status}"]`);
      const count = board.querySelector(`[data-count="${column.status}"]`);
      const empty = board.querySelector(`[data-empty="${column.status}"]`);
      if (!list) {
        continue;
      }
      list.replaceChildren(...column.requirements.map(card));
      if (count) {
        count.textContent = String(column.requirements.length);
      }
      if (empty) {
        empty.hidden = column.requirements.length > 0;
      }
      for (const requirement of column.requirements) {
        const id = String(requirement.id);
        next.set(id, column.status);
        const before = placement.get(id);
        if (before && before !== column.status) {
          moved.push(`${requirement.code}: ${column.label}`);
        }
      }
    }
    placement = next;
    if (moved.length > 0 && announcer) {
      announcer.textContent = moved.join(". ");
    }
  }

  function setStatus(text, stopped) {
    if (statusText) {
      statusText.textContent = text;
    }
    if (statusLine) {
      statusLine.classList.toggle("is-stopped", stopped);
    }
  }

  function stop() {
    window.clearTimeout(timer);
    timer = null;
    setStatus(board.dataset.stoppedLabel, true);
  }

  function schedule() {
    window.clearTimeout(timer);
    timer = window.setTimeout(refresh, intervalMs * Math.min(failures + 1, 4));
  }

  async function refresh() {
    if (document.hidden) {
      return;
    }
    try {
      const response = await fetch(source, {
        headers: { Accept: "application/json" },
        credentials: "same-origin",
        cache: "no-store",
      });
      if (response.status === 401 || response.status === 403 || response.status === 404) {
        stop();
        return;
      }
      if (!response.ok) {
        throw new Error(`board: status ${response.status}`);
      }
      const body = await response.text();
      if (body !== lastBody) {
        lastBody = body;
        render(JSON.parse(body));
      }
      failures = 0;
      const time = new Date().toLocaleTimeString();
      setStatus(`${board.dataset.updatedLabel} ${time}`, false);
    } catch {
      failures += 1;
      if (failures >= maxFailures) {
        stop();
        return;
      }
    }
    schedule();
  }

  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && timer !== null) {
      refresh();
    }
  });

  schedule();
})();
