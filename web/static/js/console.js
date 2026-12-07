(function () {
  "use strict";

  var output = document.getElementById("live-console-output");
  if (!output) {
    return;
  }

  var feed = [
    "PCB  bus-1 voltage=3.30V ripple=2.1mV status=NOMINAL",
    "PROBE GET /healthz -> 200 OK (latency=0.4ms)",
    "PROBE GET /readyz  -> 200 OK (stateless=true)",
    "SEC  headers verified: CSP=self nosniff=on",
    "LAB  ceng-dsp pipeline throughput=4.8Gbps crc=PASS",
    "NET  graceful-shutdown trap=SIGTERM budget=20s",
    "I18N fonts=self-hosted cdn-requests=0",
    "SYS  mem-footprint=14MB goroutines=6 status=OK"
  ];

  var tick = 9;
  var maxLines = 18;

  function pad(n) {
    return n < 10 ? "0" + String(n) : String(n);
  }

  function appendLine() {
    var idx = tick % feed.length;
    var minutes = Math.floor(tick / 60);
    var seconds = tick % 60;
    var row = document.createElement("div");
    row.className = "console-line";
    row.textContent = "[" + pad(minutes) + ":" + pad(seconds) + "] " + feed[idx];
    output.appendChild(row);

    while (output.children.length > maxLines) {
      output.removeChild(output.firstChild);
    }
    output.scrollTop = output.scrollHeight;
    tick += 1;
  }

  output.scrollTop = output.scrollHeight;
  window.setInterval(appendLine, 2400);
})();
