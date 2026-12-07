// Simulated live telemetry console for the landing page (UI-07).
// Progressive enhancement only: the server already renders the initial lines,
// so the page stays meaningful without JavaScript. All text is inserted with
// textContent (never innerHTML) and labels come from data-* attributes rendered
// by the localized template, so no copy is hard-coded here.
(() => {
  "use strict";

  const output = document.getElementById("live-console-output");
  if (!output) {
    return;
  }

  const toggleBtn = document.getElementById("console-toggle");
  const labels = {
    pause: toggleBtn?.dataset.labelPause || "Pause",
    resume: toggleBtn?.dataset.labelResume || "Resume",
  };

  const feed = [
    "PCB  bus-1 voltage=3.30V ripple=2.1mV status=NOMINAL",
    "PROBE GET /healthz -> 200 OK (latency=0.4ms)",
    "PROBE GET /readyz  -> 200 OK (stateless=true)",
    "SEC  headers verified: CSP=self nosniff=on",
    "LAB  ceng-dsp pipeline throughput=4.8Gbps crc=PASS",
    "NET  graceful-shutdown trap=SIGTERM budget=20s",
    "I18N fonts=self-hosted cdn-requests=0",
    "SYS  mem-footprint=14MB goroutines=6 status=OK",
  ];

  const linePattern = /^\[(\d{2}:\d{2})\]\s+([A-Z0-9]+)\s+(.*)$/;
  const tagPattern = /^([A-Z0-9]+)\s+(.*)$/;
  const okPattern = /\b(PASS|OK|NOMINAL|200)\b/g;
  const maxLines = 18;
  const intervalMs = 2400;

  let tick = output.children.length + 1;
  let timerId = null;

  const pad = (n) => String(n).padStart(2, "0");

  // appendMessage splits text so success tokens can be colored, without
  // ever interpreting the text as markup.
  const appendMessage = (row, message) => {
    let last = 0;
    for (const match of message.matchAll(okPattern)) {
      row.append(message.slice(last, match.index));
      const ok = document.createElement("span");
      ok.className = "log-ok";
      ok.textContent = match[0];
      row.append(ok);
      last = match.index + match[0].length;
    }
    row.append(message.slice(last));
  };

  const renderLine = (row, time, tag, message) => {
    row.textContent = "";
    const timeEl = document.createElement("span");
    timeEl.className = "log-time";
    timeEl.textContent = `[${time}] `;
    const tagEl = document.createElement("span");
    tagEl.className = "log-tag";
    tagEl.dataset.tag = tag;
    tagEl.textContent = tag;
    row.append(timeEl, tagEl, " ");
    appendMessage(row, message);
  };

  // Upgrade server-rendered lines in place.
  for (const row of output.querySelectorAll(".console-line")) {
    const match = linePattern.exec(row.textContent.trim());
    if (match) {
      renderLine(row, match[1], match[2], match[3]);
    }
  }

  const appendLine = () => {
    const entry = feed[tick % feed.length];
    const [, tag = "SYS", message = entry] = tagPattern.exec(entry) || [];
    const row = document.createElement("div");
    row.className = "console-line console-line-new";
    renderLine(row, `${pad(Math.floor(tick / 60))}:${pad(tick % 60)}`, tag, message);
    output.append(row);

    while (output.children.length > maxLines) {
      output.firstElementChild.remove();
    }
    output.scrollTop = output.scrollHeight;
    tick += 1;
  };

  const updateButton = (running) => {
    if (toggleBtn) {
      // Visible label changes between Pause/Resume; do not pair with aria-pressed.
      toggleBtn.textContent = running ? labels.pause : labels.resume;
    }
  };

  const start = () => {
    if (timerId === null) {
      timerId = window.setInterval(appendLine, intervalMs);
    }
    updateButton(true);
  };

  const stop = () => {
    if (timerId !== null) {
      window.clearInterval(timerId);
      timerId = null;
    }
    updateButton(false);
  };

  toggleBtn?.addEventListener("click", () => {
    if (timerId === null) {
      start();
    } else {
      stop();
    }
  });

  // Respect prefers-reduced-motion by defaulting to a paused static view.
  const motionQuery = window.matchMedia("(prefers-reduced-motion: reduce)");
  if (motionQuery.matches) {
    stop();
  } else {
    start();
  }
  motionQuery.addEventListener("change", (event) => {
    if (event.matches) {
      stop();
    }
  });

  // Save work while the tab is hidden.
  document.addEventListener("visibilitychange", () => {
    if (document.hidden && timerId !== null) {
      window.clearInterval(timerId);
      timerId = null;
      output.dataset.resume = "true";
    } else if (!document.hidden && output.dataset.resume === "true") {
      delete output.dataset.resume;
      start();
    }
  });

  output.scrollTop = output.scrollHeight;
})();
