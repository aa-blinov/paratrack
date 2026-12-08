// The landing's job ticket: working timers, their union, and the invoice
// those same minutes produce. Demonstration data only; no request leaves the page.
(function () {
  'use strict';

  const RATE = 350000; // 3 500 ₽ in kopecks
  const initialSeconds = { layout: 7500, call: 1500, mockups: 13200 };
  const rows = Array.from(document.querySelectorAll('.timer-row'));
  if (!rows.length) return;

  const now = () => Math.floor(Date.now() / 1000) * 1000;
  const state = {};
  const started = now();
  rows.forEach(function (row) {
    state[row.dataset.id] = {
      segments: [[started - initialSeconds[row.dataset.id] * 1000, started]],
      running: true,
      stopped: false
    };
  });

  const pad = function (n) { return String(n).padStart(2, '0'); };
  const clock = function (seconds) {
    const s = Math.max(0, Math.floor(seconds));
    return Math.floor(s / 3600) + ':' + pad(Math.floor(s / 60) % 60) + ':' + pad(s % 60);
  };
  const totalSeconds = function (item, at) {
    let total = 0;
    item.segments.forEach(function (segment, index) {
      const end = item.running && index === item.segments.length - 1 ? at : segment[1];
      total += Math.max(0, end - segment[0]);
    });
    return Math.floor(total / 1000);
  };
  const money = function (kopecks) {
    const value = (kopecks / 100).toFixed(2).split('.');
    return value[0].replace(/\B(?=(\d{3})+(?!\d))/g, ' ') + ',' + value[1] + ' ₽';
  };
  const hoursText = function (hundredths) { return (hundredths / 100).toFixed(2).replace('.', ','); };

  function unionSeconds(intervals) {
    if (!intervals.length) return 0;
    intervals.sort(function (a, b) { return a[0] - b[0]; });
    let start = intervals[0][0];
    let end = intervals[0][1];
    let total = 0;
    for (let i = 1; i < intervals.length; i++) {
      if (intervals[i][0] <= end) {
        end = Math.max(end, intervals[i][1]);
      } else {
        total += end - start;
        start = intervals[i][0];
        end = intervals[i][1];
      }
    }
    return total + end - start;
  }

  function pause(item, at) {
    if (!item.running || item.stopped) return;
    item.segments[item.segments.length - 1][1] = at;
    item.running = false;
  }

  function resume(item, at) {
    if (item.running || item.stopped) return;
    item.segments.push([at, at]);
    item.running = true;
  }

  function render() {
    const at = now();
    const intervals = [];
    let running = 0;
    let sum = 0;

    rows.forEach(function (row) {
      const item = state[row.dataset.id];
      const seconds = totalSeconds(item, at);
      item.segments.forEach(function (segment, index) {
        intervals.push(item.running && index === item.segments.length - 1 ? [segment[0], at] : segment.slice());
      });
      sum += seconds;
      if (item.running) running++;

      row.classList.toggle('is-paused', !item.running && !item.stopped);
      row.classList.toggle('is-stopped', item.stopped);
      row.querySelector('.timer-clock').textContent = clock(seconds);
      row.querySelector('.timer-state').textContent = item.stopped ? 'стоп' : item.running ? 'идёт' : 'пауза';
      const toggle = row.querySelector('[data-action="toggle"]');
      toggle.textContent = item.running ? 'Пауза' : 'Продолжить';
      toggle.disabled = item.stopped;
      row.querySelector('[data-action="focus"]').disabled = item.stopped;
      row.querySelector('[data-action="stop"]').disabled = item.stopped;
    });

    const union = Math.floor(unionSeconds(intervals) / 1000);
    document.getElementById('running-count').textContent = running;
    document.getElementById('sum-seconds').textContent = clock(sum);
    document.getElementById('union-seconds').textContent = clock(union);
    document.getElementById('overlap-seconds').textContent = clock(Math.max(0, sum - union));

    let invoiceHundredths = 0;
    let invoiceKopecks = 0;
    document.querySelectorAll('[data-line]').forEach(function (row) {
      const id = row.dataset.line;
      const seconds = totalSeconds(state[id], at);
      const hundredths = Math.round(seconds / 36);
      const kopecks = Math.round(hundredths * RATE / 100);
      row.querySelectorAll('td')[1].textContent = hoursText(hundredths);
      row.querySelectorAll('td')[2].textContent = money(kopecks);
      invoiceHundredths += hundredths;
      invoiceKopecks += kopecks;
    });
    document.getElementById('invoice-hours').textContent = hoursText(invoiceHundredths);
    document.getElementById('invoice-total').textContent = money(invoiceKopecks);
  }

  document.getElementById('timer-list').addEventListener('click', function (event) {
    const button = event.target.closest('button');
    if (!button) return;
    const row = button.closest('.timer-row');
    const item = state[row.dataset.id];
    const at = now();
    if (button.dataset.action === 'toggle') {
      item.running ? pause(item, at) : resume(item, at);
    } else if (button.dataset.action === 'stop') {
      pause(item, at);
      item.stopped = true;
    } else if (button.dataset.action === 'focus') {
      Object.keys(state).forEach(function (id) {
        if (id === row.dataset.id) resume(state[id], at);
        else pause(state[id], at);
      });
    }
    render();
  });

  document.querySelector('[data-action="pause-all"]').addEventListener('click', function () {
    const at = now();
    Object.keys(state).forEach(function (id) { pause(state[id], at); });
    render();
  });

  render();
  window.setInterval(render, 1000);
})();
