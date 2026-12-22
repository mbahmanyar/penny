// Draws the clicks over time with uPlot, from the table below the chart. The
// table is open on the page and is closed only once the chart is drawn, so it
// stays in view if this script or uPlot cannot do that.
(() => {
  const chart = document.querySelector("[data-chart]");
  const table = document.querySelector("[data-chart-table]");
  if (!chart || !table || !window.uPlot) return;

  const rows = Array.from(table.querySelectorAll("tr[data-clicks]"));
  const clicks = rows.map((row) => Number(row.dataset.clicks));
  const ticks = rows.map((row) => row.dataset.tick);
  const names = rows.map((row) => row.querySelector("th").textContent);
  const height = 220;
  // Clicks and rows are whole numbers, so the axes step in whole numbers.
  const whole = [];
  for (let power = 1; power <= 1e8; power *= 10) whole.push(power, 2 * power, 5 * power);
  const dark = window.matchMedia("(prefers-color-scheme: dark)");
  const reading = document.createElement("p");
  reading.className = "chart-reading";
  let plot;
  let drawn = false;

  function draw() {
    const style = getComputedStyle(document.documentElement);
    const colour = (name) => style.getPropertyValue(name).trim();
    const axis = {
      stroke: colour("--muted"),
      grid: { stroke: colour("--line"), width: 1 },
      ticks: { stroke: colour("--line"), width: 1 },
      incrs: whole,
    };
    const options = {
      width: chart.clientWidth,
      height,
      padding: [8, 24, 0, 0],
      legend: { show: false },
      cursor: { y: false, points: { show: false }, drag: { x: false, y: false } },
      scales: {
        // Half a row on each side, which also gives a single day its room.
        x: { time: false, range: () => [-0.5, rows.length - 0.5] },
        y: { range: (u, min, max) => [0, Math.max(max, 1) * 1.1] },
      },
      axes: [
        { ...axis, space: 90, grid: { show: false }, values: (u, at) => at.map((i) => ticks[i] ?? "") },
        { ...axis, space: 40, values: (u, at) => at.map(String) },
      ],
      series: [
        {},
        { fill: colour("--accent"), width: 0, points: { show: false }, paths: uPlot.paths.bars({ size: [0.7, 80] }) },
      ],
      hooks: {
        // The row under the pointer, in words.
        setCursor: [(u) => {
          const i = u.cursor.idx;
          reading.textContent = i == null ? "" : `${names[i]}: ${clicks[i]} ${clicks[i] === 1 ? "click" : "clicks"}`;
        }],
        ready: [() => {
          // Only the first time: later, the person decides about the table.
          if (!drawn) table.open = false;
          drawn = true;
        }],
      },
    };
    plot?.destroy();
    chart.replaceChildren();
    plot = new uPlot(options, [rows.map((row, i) => i), clicks], chart);
    chart.append(reading);
  }

  function tryToDraw() {
    try {
      draw();
    } catch (error) {
      plot = undefined;
      chart.replaceChildren();
      table.open = true;
      console.warn("The chart could not be drawn.", error);
    }
  }

  tryToDraw();
  // The colours are those of the page, which follow light and dark.
  dark.addEventListener("change", tryToDraw);
  new ResizeObserver(() => {
    if (plot && chart.clientWidth && chart.clientWidth !== plot.width) {
      plot.setSize({ width: chart.clientWidth, height });
    }
  }).observe(chart);
})();
