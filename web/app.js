'use strict';

// The whole UI in one file, read top to bottom:
//   1. helpers          h(), icons, formatting
//   2. api & dialogs    talking to the server, the pop-up forms
//   3. pages            Overview, Hosts, Host detail, Users, Groups, Group detail, Settings
//   4. login & sidebar
//   5. the loop         pick the page from the URL, fetch, draw, repeat every 2 s
//
// Admin buttons are hidden from non-admins here only for convenience. The
// server refuses their requests anyway (admin-only routes), so nothing here
// is a security boundary.

// ---------------------------------------------------------------- helpers

// h("div", {class: "x"}, "text", child) builds a DOM element.
// Strings become text nodes, never HTML. Hostnames, kernels and so on come
// from agents, so a host named "<img src=x onerror=...>" must show up as plain
// text instead of running. Never put agent data into innerHTML (D-19).
function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs || {})) {
    if (value != null && value !== false) el.setAttribute(name, value);
  }
  // flat(Infinity): children may be arrays of arrays, like the dt/dd pairs.
  for (const child of children.flat(Infinity)) {
    if (child != null && child !== false) el.append(child);
  }
  return el;
}

// An icon is one SVG path in a 16x16 box. Built with createElementNS because
// SVG elements need their own namespace, and still without innerHTML.
function icon(pathData) {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  const path = document.createElementNS(ns, 'path');
  path.setAttribute('d', pathData);
  svg.append(path);
  return svg;
}
const ICON_HOSTS = 'M3.5 3h9A1.5 1.5 0 0 1 14 4.5v5a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 9.5v-5A1.5 1.5 0 0 1 3.5 3zM5.5 14h5M8 11v3';
const ICON_USERS = 'M8 8a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM3 14c.6-2.6 2.6-4 5-4s4.4 1.4 5 4';
// Pictures for the file manager's toolbar and file actions. Each is one SVG path
// in the same 16x16 box as the sidebar icons.
const ICON_BACK = 'M13 8H3M7 4L3 8l4 4';
const ICON_REFRESH = 'M2.5 8a5.5 5.5 0 0 1 9.4-3.9L13.5 5.7M13.5 2.5v3.2h-3.2M13.5 8a5.5 5.5 0 0 1-9.4 3.9L2.5 10.3M2.5 13.5v-3.2h3.2';
const ICON_FOLDER = 'M2 4.5A1.5 1.5 0 0 1 3.5 3h2.6l1.4 1.5h5A1.5 1.5 0 0 1 14 6v5.5a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 11.5z';
const ICON_NEW_FOLDER ='M2 4.5A1.5 1.5 0 0 1 3.5 3h2.6l1.4 1.5h5A1.5 1.5 0 0 1 14 6v5.5a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 11.5zM8 7v4M6 9h4';
const ICON_UPLOAD = 'M8 11V3M4.5 6.5L8 3l3.5 3.5M3 13h10';
const ICON_DOWNLOAD = 'M8 3v8M4.5 7.5L8 11l3.5-3.5M3 13h10';
const ICON_RENAME = 'M3 13l.7-3L10.5 3.2a1.4 1.4 0 0 1 2 2L5.7 12.3zM9.5 4.2l2.3 2.3';
const ICON_DELETE = 'M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.6 8.5h5.8l.6-8.5M7 7v4M9 7v4';
const ICON_CHEVRON = 'M6 3l5 5-5 5';
const ICON_COPY_PATH = 'M6 6h7v7.5H6zM3 10V2.5h7';
const ICON_MORE = 'M3 8h1.2M7.4 8h1.2M11.8 8h1.2';
const ICON_TRANSFERS ='M5 2v12M2 5l3-3 3 3M11 14V2M8 11l3 3 3-3';
const ICON_AUDIT ='M3.5 2.5h9v11h-9zM5.5 5.5h5M5.5 8h5M5.5 10.5h3';
const ICON_UPLOADS = 'M4 2h5l3 3v9H4zM9 2v3h3';
const ICON_PUBLISH = 'M6.5 9.5l3-3M7 4.5l1-1a2.5 2.5 0 0 1 3.5 3.5l-1 1M9 11.5l-1 1A2.5 2.5 0 0 1 4.5 9l1-1';
const ICON_GROUPS ='M6 7a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM2 13c.4-2 1.9-3 4-3s3.6 1 4 3M11 7a1.7 1.7 0 1 0 0-3.4M11.5 10c1.6.1 2.5 1 2.8 3';
const ICON_PLAY = 'M5 3.5l7.5 4.5L5 12.5z';
const ICON_STOP = 'M4.5 4.5h7v7h-7z';
const ICON_MORE_V = 'M8 3.2v1M8 7.5v1M8 11.8v1';
const ICON_DOWN = 'M8 3v10M4.5 9.5L8 13l3.5-3.5';
const ICON_TUNNEL = 'M2.5 5.5h11M10.5 2.5l3 3-3 3M13.5 10.5h-11M5.5 7.5l-3 3 3 3'; // ⇄: traffic both ways
const ICON_DOCKER ='M1.8 8.8h10.2c.6-1.2 1.7-1.6 2.5-1.2-.3 1-.3 1.7.1 2.2-.8 2.4-2.8 3.7-6.4 3.7-3.8 0-6.2-1.8-6.4-4.7zM4.2 8.8V6.2h5.6v2.6M7 6.2v2.6M6 6.2V3.8h2.4v2.4';

const ICON_OVERVIEW = 'M2.5 2.5h4.5v4.5h-4.5zM9 2.5h4.5v4.5h-4.5zM2.5 9h4.5v4.5h-4.5zM9 9h4.5v4.5h-4.5z';
const ICON_SETTINGS ='M2.5 4.5h6M11.5 4.5h2M2.5 11.5h2M7.5 11.5h6M9.5 3v3M5.5 10v3';

// An address typed on the Profile is put in an href, so the page checks it again here, whatever the
// server said: only https. A `javascript:` address in a link would run in headnode's own page (D-81).
function safeDashboardURL(url) {
  return typeof url === 'string' && /^https:\/\/[^\s]+$/.test(url) ? url : '';
}

// A path on the person's own infra-node, or "" when they have not set one.
function infraLink(path) {
  const base = safeDashboardURL(me && me.infra_url);
  return base ? base + path : '';
}

function button(label, className, onClick) {
  const b = h('button', { class: className, type: 'button' }, label);
  b.addEventListener('click', onClick);
  return b;
}

// A toolbar button with a small picture in front of its label.
function iconButton(label, pathData, onClick) {
  const b = h('button', { class: 'btn', type: 'button' }, icon(pathData), label);
  b.addEventListener('click', onClick);
  return b;
}

// A button that is only a picture, for actions that repeat on every row. The
// words move to the tooltip and to the accessible name, so a screen reader
// still says "Delete".
function iconOnly(label, pathData, onClick, extraClass) {
  const b = h('button', {
    class: 'icon-button' + (extraClass ? ' ' + extraClass : ''), type: 'button', title: label, 'aria-label': label,
  }, icon(pathData));
  b.addEventListener('click', onClick);
  return b;
}

function formatBytes(n) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return (i === 0 || n >= 10 ? Math.round(n) : n.toFixed(1)) + ' ' + units[i];
}

function percent(used, total) {
  return total > 0 ? Math.round((100 * used) / total) : 0;
}

function formatDuration(sec) {
  const days = Math.floor(sec / 86400);
  const hours = Math.floor((sec % 86400) / 3600);
  const minutes = Math.floor((sec % 3600) / 60);
  if (days > 0) return days + 'd ' + hours + 'h';
  if (hours > 0) return hours + 'h ' + minutes + 'm';
  return minutes + 'm';
}

// "3 minutes ago" for recent times, "Nov 18" for older ones (design.md §7).
function relativeTime(iso) {
  const then = new Date(iso);
  const sec = Math.round((Date.now() - then) / 1000);
  const ago = (n, unit) => n + ' ' + unit + (n === 1 ? '' : 's') + ' ago';
  if (sec < 60) return 'just now';
  if (sec < 3600) return ago(Math.floor(sec / 60), 'minute');
  if (sec < 86400) return ago(Math.floor(sec / 3600), 'hour');
  if (sec < 7 * 86400) return ago(Math.floor(sec / 86400), 'day');
  return then.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

// The status shown next to a host: a green dot while online, otherwise when
// it was last seen. The exact time is in the tooltip.
function statusText(host) {
  if (host.online) return h('span', {}, h('span', { class: 'dot' }), 'Online');
  if (!host.last_seen_at) return h('span', { class: 'sub' }, 'Never connected');
  return h('span', { class: 'sub', title: new Date(host.last_seen_at).toLocaleString() },
    relativeTime(host.last_seen_at));
}

// design.md §5, "Usage": normal below 80 %, warning from 80 %, danger from 95 %.
function usageClass(pct) {
  if (pct >= 95) return 'danger';
  if (pct >= 80) return 'warn';
  return '';
}

function hostLink(id) {
  return '#/hosts/' + id;
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function count(n, singular, plural) {
  return n + ' ' + (n === 1 ? singular : plural);
}

// Title, optional description, and the page's buttons on the right.
function pageHead(title, description, ...actions) {
  return h('header', { class: 'page-head' },
    h('div', {}, h('h1', {}, title), description ? h('p', { class: 'desc' }, description) : null),
    h('div', { class: 'page-actions' }, actions));
}

function field(label, control) {
  return h('label', { class: 'field' }, h('span', {}, label), control);
}

const isAdmin = () => Boolean(me && me.is_admin);

// ---------------------------------------------------------- api & dialogs

// One place for talking to the server. It never throws on an HTTP error: the
// caller looks at ok / status / data. A 401 means the session ended, so go
// back to the login form from here, whoever made the request.
async function api(method, path, body) {
  const options = { method };
  if (body !== undefined) {
    options.headers = { 'Content-Type': 'application/json' };
    options.body = JSON.stringify(body);
  }
  let resp;
  try {
    resp = await fetch(path, options);
  } catch (err) {
    return { ok: false, status: 0, data: { error: 'Cannot reach the server.' } };
  }
  let data = null;
  if (resp.status !== 204) {
    try { data = await resp.json(); } catch (err) { /* not JSON: data stays null */ }
  }
  if (resp.status === 401) {
    me = null;
    routeId++;
    lastKey = null;
    refresh();
  }
  return { ok: resp.ok, status: resp.status, data };
}

// Uploads one file to the server (protocol.md §1) and reports progress as a
// fraction from 0 to 1. fetch() cannot report how much of an upload has been
// sent, XMLHttpRequest can. It resolves with the same shape api() does.
function uploadFile(file, onProgress) {
  return new Promise((resolve) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', '/api/files');
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) onProgress(event.loaded / event.total);
    };
    xhr.onload = () => {
      let data = null;
      try { data = JSON.parse(xhr.responseText); } catch (err) { /* not JSON: data stays null */ }
      if (xhr.status === 401) { // the session ended, like in api()
        me = null;
        routeId++;
        lastKey = null;
        refresh();
      }
      resolve({ ok: xhr.status >= 200 && xhr.status < 300, status: xhr.status, data });
    };
    xhr.onerror = () => resolve({ ok: false, status: 0, data: { error: 'Cannot reach the server.' } });
    const form = new FormData();
    form.append('file', file);
    xhr.send(form);
  });
}

function errorText(result) {
  return (result.data && result.data.error) || 'Request failed (HTTP ' + result.status + ').';
}

// Fetches a list for a dialog. If that fails it tells the user and returns null.
async function loadList(path) {
  const result = await api('GET', path);
  if (!result.ok) {
    messageDialog('Could not load the list', errorText(result));
    return null;
  }
  return result.data;
}

// A pop-up form on the browser's own <dialog> element: it traps focus, closes
// on Esc and dims the page without any code from us. It lives outside #view,
// so the 2-second redraw of the page never wipes what is being typed.
//
// onSubmit returns one of:
//   null / undefined  success, close the dialog
//   a string          an error to show, the dialog stays open
//   an array of nodes success with a result to show (the enroll command)
// Two optional extras for the editor: wide makes the dialog big, and canClose
// is asked before Cancel or Escape closes it (return false to keep it open, for
// "you have unsaved changes").
// onClose runs when the dialog has closed, however it closed (the password
// prompt of the screen viewer uses it to learn that it was cancelled).
function openDialog({ title, fields, submitLabel, cancelLabel = 'Cancel', danger = false, wide = false, canClose = null, onClose = null, onSubmit }) {
  const heading = h('h2', { class: 'dialog-title' }, title);
  const error = h('div', { class: 'form-error', role: 'alert' });
  const submit = h('button', { class: danger ? 'btn btn-danger' : 'btn btn-primary', type: 'submit' }, submitLabel);
  const cancel = cancelLabel ? button(cancelLabel, 'btn', () => { if (!canClose || canClose()) dlg.close(); }) : h('span');
  const form = h('form', {}, heading, fields, error, h('div', { class: 'dialog-actions' }, cancel, submit));
  const dlg = h('dialog', { class: wide ? 'dialog dialog-wide' : 'dialog' }, form);
  dlg.addEventListener('cancel', (event) => { // Escape
    if (canClose && !canClose()) event.preventDefault();
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    submit.disabled = true;
    error.textContent = '';
    const result = await onSubmit();
    if (Array.isArray(result)) {
      const done = button('Done', 'btn btn-primary', () => dlg.close());
      // replaceChildren does not unpack arrays, unlike h(), so spread the result.
      form.replaceChildren(heading, ...result, h('div', { class: 'dialog-actions end' }, done));
      return;
    }
    if (result) {
      error.textContent = result;
      submit.disabled = false;
      return;
    }
    dlg.close();
  });
  // However it was closed (Done, Cancel, Esc), show the latest data.
  dlg.addEventListener('close', () => {
    dlg.remove();
    if (onClose) onClose();
    // Show the latest data. A static page (the terminal, the file manager) keeps
    // its own state, and rebuilding it would throw away its session, so it
    // refreshes itself after a change instead.
    if (!currentRoute().static) {
      lastKey = null;
      refresh();
    }
  });

  document.body.append(dlg);
  dlg.showModal();
  return { submit }; // the Add tunnel dialog renames this button when its choices change
}

function messageDialog(title, text) {
  openDialog({ title, fields: [h('p', {}, text)], submitLabel: 'OK', cancelLabel: null, onSubmit: async () => null });
}

// "Delete X? ..." Dangerous actions always go through here and name the object
// (design.md §5).
function confirmDialog({ title, message, confirmLabel, onConfirm, onClose = null }) {
  openDialog({
    title,
    fields: [h('p', {}, message)],
    submitLabel: confirmLabel,
    danger: true,
    onClose,
    onSubmit: async () => {
      const result = await onConfirm();
      return result.ok ? null : errorText(result);
    },
  });
}

// ---------------------------------------------------------- Overview page

// The page after login (M15, D-81): what is wrong now, before the list of what exists. Nothing new on
// the server: it is made from the answers of five routes the other pages use as well.
const OVERVIEW_POLL_MS = 5000;
const ALERT_TITLES = {
  host_offline: 'Host offline', disk_full: 'Disk full', memory_full: 'Memory full',
  tunnel_down: 'Tunnel down', service_down: 'Service down', agent_outdated: 'Agent outdated',
};
const SEVERITY_RANK = { critical: 0, warning: 1, info: 2 };

function renderOverview() {
  const box = h('div', {});
  const updated = h('span', { class: 'sub num' });
  mountOverview(box, updated);
  return [pageHead('Overview', 'What needs your attention across every host you can see.', updated), box];
}

// Draws the page when its data arrives, and again every 5 seconds until the page is left. An answer that
// did not change is not drawn again (a hover or a selection survives); the minute is part of what is
// compared because "3 minutes ago" changes without the data changing.
function mountOverview(box, updated) {
  let disposed = false;
  let lastText = null;
  let answeredAt = 0; // when the last answer came, for "Updated 3 s ago"
  async function load() {
    const [hosts, alerts, tunnels, telegram, audit] = await Promise.all([
      api('GET', '/api/hosts'),
      api('GET', '/api/alerts'),
      api('GET', '/api/tunnels'),
      api('GET', '/api/me/telegram'),
      isAdmin() ? api('GET', '/api/audit?limit=8') : null, // the audit log is for administrators (M2)
    ]);
    if (disposed) return;
    answeredAt = Date.now();
    const failed = [hosts, alerts].find((r) => !r.ok);
    if (failed) {
      lastText = null;
      box.replaceChildren(h('div', { class: 'notice' }, errorText(failed)));
      return;
    }
    // Tunnels, Telegram and the log are extras: when one fails the page still shows the rest.
    const data = {
      hosts: hosts.data,
      alerts: alerts.data,
      tunnels: tunnels.ok ? tunnels.data.tunnels || [] : [],
      telegram: telegram.ok ? telegram.data : null,
      audit: audit && audit.ok ? audit.data : null,
    };
    const text = JSON.stringify(data) + '@' + Math.floor(Date.now() / 60000);
    if (text === lastText) return;
    lastText = text;
    box.replaceChildren(...overviewNodes(data, load));
  }

  load();
  const timer = setInterval(load, OVERVIEW_POLL_MS);
  const clock = setInterval(() => {
    if (answeredAt) updated.textContent = 'Updated ' + Math.round((Date.now() - answeredAt) / 1000) + ' s ago';
  }, 1000);
  pageSession = {
    dispose() {
      disposed = true;
      clearInterval(timer);
      clearInterval(clock);
    },
  };
}

function overviewNodes(d, reload) {
  // "Open alerts" counts what is wrong (critical and warning); the list also shows the info ones, last.
  const open = d.alerts.filter((a) => a.severity !== 'info');
  const nodes = [overviewCounts(d, open), h('h2', {}, 'Active alerts'), overviewAlerts(d, reload)];
  nodes.push(h('h2', {}, 'Hosts'), overviewHosts(d, open));
  if (d.audit) nodes.push(overviewActivity(d.audit));
  if (d.telegram) nodes.push(h('h2', {}, 'Notifications'), telegramCard(d.telegram, reload));
  return nodes;
}

function overviewCounts(d, open) {
  const online = d.hosts.filter((host) => host.online).length;
  const outdated = d.hosts.filter((host) => host.update_available).length;
  const active = d.tunnels.filter((t) => t.status === 'active').length;
  const hasCritical = open.some((a) => a.severity === 'critical');
  const card = (label, value, className, href) =>
    h(href ? 'a' : 'div', { class: 'count-card' + (className ? ' ' + className : ''), href },
      h('div', { class: 'count-value num' }, value),
      h('div', { class: 'sub' }, label));
  return h('div', { class: 'counts' },
    card('Hosts online', online + ' of ' + d.hosts.length, '', '#/hosts'),
    card('Open alerts', String(open.length), hasCritical ? 'danger' : open.length > 0 ? 'warn' : '', null),
    card('Agents outdated', String(outdated), outdated > 0 ? 'warn' : '', '#/hosts'),
    card('Tunnels active', active + ' of ' + d.tunnels.length, '', '#/tunnels'));
}

function overviewAlerts(d, reload) {
  const open = d.alerts;
  if (open.length === 0) return h('div', { class: 'empty small' }, 'Nothing needs attention.');
  const hostById = new Map(d.hosts.map((host) => [host.id, host]));
  // Worst first, then the newest. Array.sort is stable, so the server's order (newest first) decides ties.
  const sorted = [...open].sort((a, b) => SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity]);
  return h('table', {},
    h('thead', {}, h('tr', {},
      h('th', {}, 'Severity'),
      h('th', {}, 'Alert'),
      h('th', {}, 'Host'),
      h('th', {}, 'Since'),
      h('th', { class: 'col-act' }, ''))),
    h('tbody', {}, sorted.map((a) => {
      // An acked alert, and one of a muted host, stay in the list but are shown quieter: nothing is sent for them.
      const quiet = Boolean(a.acked_at || a.muted_until);
      return h('tr', { class: quiet ? 'static quiet' : 'static' },
        h('td', {}, h('span', { class: 'tag tag-' + a.severity }, a.severity)),
        h('td', {},
          h('div', { class: 'name' }, ALERT_TITLES[a.rule] || a.rule),
          // The detail can hold text from an agent (an error), so it is a text node like everything else (D-19).
          h('div', { class: 'sub' }, a.detail),
          a.acked_at ? h('div', { class: 'sub' }, 'Acked by ' + a.acked_by) : null,
          a.muted_until ? h('div', { class: 'sub' }, 'Host muted until ' + clockTime(a.muted_until)) : null),
        h('td', {}, h('a', { href: hostLink(a.host) }, a.host_name)),
        h('td', { class: 'sub', title: new Date(a.opened_at).toLocaleString() }, relativeTime(a.opened_at)),
        h('td', { class: 'col-act' }, alertActions(a, hostById.get(a.host), reload)));
    })));
}

const clockTime = (iso) => new Date(iso).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });

// Ack is for anyone who sees the host. Mute needs the role of a shell on it (the same as a terminal), so
// the button is only there for people it will work for; the server refuses anyone else all the same.
function alertActions(a, host, reload) {
  const actions = [];
  // An info alert is never sent, so there is nothing to ack or to mute for it.
  if (a.severity === 'info') return null;
  if (!a.acked_at) {
    actions.push(button('Ack', 'btn btn-small', async (event) => {
      event.target.disabled = true;
      const result = await api('POST', '/api/alerts/' + a.id + '/ack');
      // 409: it resolved a moment ago. Nothing to say, the next draw no longer lists it.
      if (!result.ok && result.status !== 409) messageDialog('Could not acknowledge the alert', errorText(result));
      reload();
    }));
  }
  if (host && host.can_shell) {
    if (a.muted_until) {
      actions.push(button('Unmute', 'btn btn-small', async (event) => {
        event.target.disabled = true;
        const result = await api('DELETE', '/api/hosts/' + a.host + '/mute');
        if (!result.ok) messageDialog('Could not unmute the host', errorText(result));
        reload();
      }));
    } else {
      actions.push(button('Mute…', 'btn btn-small', () => muteDialog(a, reload)));
    }
  }
  return h('div', { class: 'user-actions' }, actions);
}

function muteDialog(a, onClose) {
  const hours = h('select', { class: 'input', name: 'hours' },
    [1, 8, 24].map((n) => h('option', { value: String(n) }, count(n, 'hour', 'hours'))));
  openDialog({
    title: 'Mute ' + a.host_name + '?',
    fields: [
      h('p', {}, 'For maintenance: nothing about this host is sent to Telegram while it is muted. ' +
        'Alerts are still recorded and shown here, and what is still wrong when the time ends is sent then.'),
      field('For', hours),
    ],
    submitLabel: 'Mute',
    onClose,
    onSubmit: async () => {
      const result = await api('PUT', '/api/hosts/' + a.host + '/mute', { hours: Number(hours.value) });
      return result.ok ? null : errorText(result);
    },
  });
}

// A compact grid: one card per host, the worst first. What an alert is about is shown in its colour, so the
// eye goes from the alert above to the number that caused it.
function overviewHosts(d, open) {
  if (d.hosts.length === 0) {
    return h('div', { class: 'empty small' }, isAdmin()
      ? 'No hosts yet. Use "Add host" on the Hosts page to get the command that connects one.'
      : 'No hosts to show. Ask an administrator to add you to a group.');
  }
  const byHost = new Map(); // host id → { rule: severity }
  for (const a of open) {
    if (!byHost.has(a.host)) byHost.set(a.host, {});
    byHost.get(a.host)[a.rule] = a.severity;
  }
  const worst = (host) => Math.min(2, ...Object.values(byHost.get(host.id) || {}).map((s) => SEVERITY_RANK[s]));
  const sorted = [...d.hosts].sort((a, b) => worst(a) - worst(b));
  return h('div', { class: 'host-grid' }, sorted.map((host) => hostCard(host, byHost.get(host.id) || {}, worst(host))));
}

function hostCard(host, rules, rank) {
  const colourOf = (rule) => (rules[rule] === 'critical' ? 'danger' : rules[rule] === 'warning' ? 'warn' : '');
  const hb = host.heartbeat;
  const value = (label, pct, rule) =>
    h('span', { class: colourOf(rule) || usageClass(pct) }, label + ' ' + pct + '%');
  const status = host.online
    ? statusText(host)
    : h('span', { class: colourOf('host_offline') },
      host.last_seen_at ? 'Offline · ' + relativeTime(host.last_seen_at) : 'Never connected');
  return h('a', { class: 'host-card' + (host.online ? '' : ' host-card-offline') + (rank === 0 ? ' host-card-critical' : rank === 1 ? ' host-card-warning' : ''), href: hostLink(host.id) },
    h('div', { class: 'name' }, host.name),
    h('div', { class: 'sub' }, status),
    h('div', { class: 'host-card-usage num' }, hb
      ? [value('CPU', Math.round(hb.cpu_percent), ''), value('RAM', percent(hb.mem_used, hb.mem_total), 'memory_full'),
        value('Disk', percent(hb.disk_used, hb.disk_total), 'disk_full')]
      : h('span', { class: 'sub' }, '—')));
}

// The last few lines of the audit log, for administrators (the log is theirs alone).
function overviewActivity(entries) {
  const head = h('div', { class: 'section-head' }, h('h2', {}, 'Recent activity'), h('a', { href: '#/audit' }, 'Audit log →'));
  if (entries.length === 0) return h('div', {}, head, h('div', { class: 'empty small' }, 'Nothing has been recorded yet.'));
  return h('div', {}, head, h('table', {},
    h('thead', {}, h('tr', {},
      h('th', { class: 'col-time' }, 'Time'), h('th', {}, 'User'), h('th', {}, 'Action'), h('th', {}, 'Host'))),
    h('tbody', {}, entries.map((e) => h('tr', { class: 'static' },
      h('td', { class: 'col-time sub', title: new Date(e.at).toLocaleString() }, relativeTime(e.at)),
      h('td', {}, auditUser(e)),
      h('td', { class: 'name' }, auditLabel(e)),
      h('td', {}, auditHost(e)))))));
}

// "Connected" or "Connect Telegram": whether this person gets the alerts in their chat.
function telegramCard(t, reload) {
  const card = (...children) => h('div', { class: 'card' }, children);
  if (!t.available) {
    return card(
      h('p', {}, 'Telegram alerts are off.'),
      isAdmin()
        ? h('a', { href: '#/settings' }, 'Add the bot token in Settings')
        : h('p', { class: 'sub' }, 'An administrator can turn them on in Settings.'));
  }
  if (t.linked) {
    return card(
      h('p', {}, h('span', { class: 'dot' }), 'Telegram: connected. Alerts about the hosts you may see arrive in your chat.'),
      button('Disconnect', 'btn', async () => {
        const done = await api('DELETE', '/api/me/telegram');
        if (!done.ok) messageDialog('Could not disconnect Telegram', errorText(done));
        reload();
      }));
  }
  return card(
    h('p', {}, 'Telegram: not connected. Get a message when a host goes offline, fills its disk or loses a tunnel.'),
    button('Connect Telegram', 'btn btn-primary', () => connectTelegramDialog(reload)));
}

// Asks the server for a one-time link, and waits (looking every 3 seconds) for the person to press Start in
// Telegram, so that the dialog can say it worked. Used by the Overview and by the Profile.
async function connectTelegramDialog(onDone) {
  const result = await api('POST', '/api/me/telegram/link');
  if (!result.ok) {
    messageDialog('Could not connect Telegram', errorText(result));
    return;
  }
  const url = result.data.url;
  const status = h('p', { class: 'sub' }, 'Waiting for you to press Start in Telegram…');
  const timer = setInterval(async () => {
    const mine = await api('GET', '/api/me/telegram');
    if (mine.ok && mine.data.linked) {
      status.textContent = 'Connected. Alerts will arrive in this chat.';
      clearInterval(timer);
    }
  }, 3000);
  openDialog({
    title: 'Connect Telegram',
    fields: [
      h('p', {}, 'Open this link in Telegram and press Start. It works once, for 10 minutes.'),
      // Only the address of Telegram itself becomes a link; the server builds it, and this is a second look.
      url.startsWith('https://t.me/')
        ? h('p', {}, h('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, 'Open in Telegram'))
        : null,
      h('p', { class: 'mono sub' }, url),
      status,
    ],
    submitLabel: 'Done',
    cancelLabel: null,
    onClose: () => {
      clearInterval(timer);
      if (onDone) onDone();
    },
    onSubmit: async () => null,
  });
}

// ------------------------------------------------------------- Hosts page

function hostsQueryFromHash() {
  const qAt = location.hash.indexOf('?');
  return qAt >= 0 ? (new URLSearchParams(location.hash.slice(qAt + 1)).get('q') || '') : '';
}

function filterHeadnodeHosts(hosts, query) {
  const needle = query.trim().toLowerCase();
  if (!needle) return hosts;
  return hosts.filter((host) =>
    host.name.toLowerCase().includes(needle) ||
    (host.hostname || '').toLowerCase().includes(needle) ||
    (host.group_name || '').toLowerCase().includes(needle) ||
    (host.ips || []).some((ip) => ip.toLowerCase().includes(needle)));
}

function renderHosts(hosts) {
  const addHost = isAdmin() ? button('Add host', 'btn btn-primary', addHostDialog) : null;
  // Counted here from the list the page already has, so there is no extra request.
  const online = hosts.filter((host) => host.online).length;
  const outdated = hosts.filter((host) => host.update_available).length; // M10, D-66
  let query = hostsQueryFromHash();
  const searchInput = h('input', {
    id: 'hosts-search', class: 'input input-small hosts-search', type: 'search',
    value: query, placeholder: 'Filter hosts…', 'aria-label': 'Filter hosts',
    autocomplete: 'off', spellcheck: 'false',
  });
  const filterStatus = h('span', { class: 'sub' });
  const clearBtn = button('Clear', 'link-button', () => {
    searchInput.value = '';
    applyFilter('');
    searchInput.focus();
  });
  const filterBar = h('div', { class: 'hosts-filters' }, searchInput, filterStatus, clearBtn);
  const tableWrap = h('div');

  function applyFilter(raw, syncHash = true) {
    query = raw;
    const trimmed = raw.trim();
    if (syncHash) {
      history.replaceState(null, '', trimmed ? '#/hosts?q=' + encodeURIComponent(trimmed) : '#/hosts');
    }
    const filtered = filterHeadnodeHosts(hosts, trimmed);
    filterBar.hidden = hosts.length === 0 && !trimmed;
    clearBtn.hidden = !trimmed;
    filterStatus.textContent = trimmed ? filtered.length + ' of ' + hosts.length + ' hosts' : '';

    if (hosts.length === 0 && !trimmed) {
      tableWrap.replaceChildren(h('div', { class: 'empty' }, isAdmin()
        ? 'No hosts yet. Use "Add host" to get the command that connects one.'
        : 'No hosts to show. Ask an administrator to add you to a group.'));
      return;
    }
    if (filtered.length === 0) {
      tableWrap.replaceChildren(h('div', { class: 'empty' },
        h('div', { class: 'name' }, 'No host matches "' + trimmed + '"'),
        h('div', {}, isAdmin()
          ? 'No host with that name is enrolled in headnode yet.'
          : 'No matching host was found (hosts without a group are visible to administrators only).'),
        h('div', { class: 'empty-actions' },
          button('Show all hosts', 'btn', () => {
            searchInput.value = '';
            applyFilter('');
          }),
          isAdmin() ? button('Add host', 'btn btn-primary', addHostDialog) : null)));
      return;
    }
    tableWrap.replaceChildren(hostsTable(filtered));
  }

  searchInput.addEventListener('input', () => applyFilter(searchInput.value, true));
  applyFilter(query, false);

  return [
    pageHead('Hosts', 'Manage the machines connected to headnode.', addHost),
    h('div', { class: 'pill' }, count(hosts.length, 'host', 'hosts') + ' · ' + online + ' online' +
      (outdated > 0 ? ' · ' + outdated + ' outdated' : '')),
    filterBar,
    tableWrap,
  ];
}

// The table of hosts, used by the Hosts page and by a group's page.
function hostsTable(hosts) {
  return h('table', { class: 'hosts-table' },
    h('thead', {}, h('tr', {},
      h('th', { class: 'col-host' }, 'Host'),
      h('th', { class: 'col-addr' }, 'Addresses'),
      h('th', { class: 'col-usage' }, 'Usage'),
      h('th', {}, 'Status'),
      h('th', { class: 'col-act' }, 'Action'))),
    h('tbody', {}, hosts.map(hostRow)));
}

// "Update available" on a host whose agent is older than the newest one this server has
// (M10, D-66). It only says so: clicking it shows how to update that host by hand.
function updateBadge(host) {
  if (!host.update_available) return null;
  const badge = h('button', {
    class: 'tag tag-update', type: 'button',
    title: 'Agent ' + host.version + ', newest is ' + host.latest_version,
  }, 'Update available');
  badge.addEventListener('click', (event) => {
    event.stopPropagation(); // not also the row's own link
    updateDialog(host);
  });
  return h('div', {}, badge);
}

// The first agent that can update itself (`headnode update`, the tray's Update
// headnode…, D-67). A host on an older one is updated once with the install command.
const SELF_UPDATE_SINCE = '0.11.0';

// Whether a version like "0.9.2" is at least another, comparing number by number.
function versionAtLeast(version, minimum) {
  const a = String(version).split('.').map(Number);
  const b = minimum.split('.').map(Number);
  if (a.some(Number.isNaN)) return false;
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    const x = a[i] || 0;
    const y = b[i] || 0;
    if (x !== y) return x > y;
  }
  return true;
}

// How to update one host, for its operating system and the agent it runs. An agent from
// 0.11.0 on updates itself: it fetches the newest program from this server, checks that
// it runs, and swaps it in. An older one is updated once by the install command, which
// does the same; the address in it is the one this page was loaded from, which is the
// server the host belongs to.
function updateDialog(host) {
  const server = location.origin;
  const selfUpdate = versionAtLeast(host.version, SELF_UPDATE_SINCE);
  const fields = [
    h('p', {}, host.name + ' runs headnode-agent ' + host.version + '. This server has ' + host.latest_version + '. ' +
      'The update keeps the host\'s identity: it replaces the program and restarts the agent.'),
  ];
  if (isWindows(host)) {
    if (selfUpdate) {
      fields.push(
        h('p', {}, 'On the Windows machine, click the headnode icon in the tray and choose Update headnode…, then approve ' +
          'the prompt that asks for an administrator. Nothing else opens: the icon closes and comes back when it is done. ' +
          'From afar: the Screen tab, then the tray icon, then the same menu item.'),
        h('p', { class: 'sub' }, 'The agent restarts during the update, so a screen opened through it closes: Reconnect after a few seconds. ' +
          'If the update fails, the tray icon says why.'));
    } else {
      fields.push(
        h('p', {}, 'This agent is too old to update itself. Once, in PowerShell opened as administrator on the machine (or through the Screen tab):'),
        commandBlock('& ([scriptblock]::Create((irm ' + server + '/install.ps1)))'),
        h('p', { class: 'sub' }, 'After that, Update headnode… in the tray icon does it.'));
    }
  } else if (selfUpdate) {
    fields.push(
      h('p', {}, 'On the host, in its Shell tab here (or any terminal on it), run:'),
      commandBlock('sudo headnode update'),
      h('p', { class: 'sub' }, 'It needs sudo, so it asks for the password. The agent restarts at the end, which ends the shell ' +
        'the command was run from: open the Shell tab again after a few seconds.'));
  } else {
    fields.push(
      h('p', {}, 'This agent is too old to update itself. Once, on the host, in its Shell tab here (or any terminal on it), run:'),
      commandBlock('curl -fsSL ' + server + '/install.sh | sudo sh'),
      h('p', { class: 'sub' }, 'After that, sudo headnode update does it. The command needs sudo, so it asks for the password, and ' +
        'the agent restarts at the end, which ends the shell: open the Shell tab again after a few seconds.'));
  }
  fields.push(h('p', { class: 'sub' }, 'The badge goes away after the host reconnects with the new version.'));
  openDialog({
    title: 'Update ' + host.name,
    fields,
    submitLabel: 'Done',
    cancelLabel: null,
    onSubmit: async () => null,
  });
}

function hostRow(host) {
  const info = host.info || {};
  const ips = info.lan_ips || [];

  const row = h('tr', {},
    h('td', { class: 'col-host' },
      h('a', { class: 'name', href: hostLink(host.id) }, host.name),
      h('div', { class: 'sub' }, [info.platform || host.os, host.group_name].filter(Boolean).join(' · ')),
      // Only admins can see a host that is in no group, so this is a hint for them.
      host.group_id == null ? h('div', {}, h('span', { class: 'tag' }, 'No group')) : null,
      updateBadge(host)),
    h('td', { class: 'col-addr num' },
      // LAN: the host's own addresses (bold, they are what identifies it on its
      // network). WAN: the address the server saw the agent connect from, which
      // is how the host looks from outside. Both lines are always shown, with a
      // dash when the address is not known yet.
      h('div', { class: ips.length > 0 ? 'lan' : 'sub' }, 'LAN: ' + (ips.length > 0 ? ips.join(', ') : '—')),
      h('div', { class: 'sub' }, 'WAN: ' + (host.wan_addr || '—'))),
    h('td', { class: 'col-usage num' }, usageSummary(host)),
    h('td', {}, statusText(host)),
    h('td', { class: 'col-act' },
      h('div', { class: 'host-actions' }, filesButton(host), shellButton(host), vncButton(host), dockerButton(host),
        proxmoxButton(host, 'btn btn-small', true), tunnelButton(host))));

  // The whole row is clickable. The name is a real link too, so the page
  // still works from the keyboard.
  row.addEventListener('click', () => { location.hash = hostLink(host.id); });
  return row;
}

// Where the terminal for a host lives. The Terminal tab on the host page and the
// Shell button on the Hosts page both use it, so they always open the same page.
function terminalHref(hostId) {
  return hostLink(hostId) + '/terminal';
}

// The Shell button on a host's row. It only exists when it can work: the host
// is online and the server says this user may open a shell on it (can_shell,
// computed from the same role table as the server's check, so the button is
// never offered to someone the server would refuse).
// Windows hosts have no shell and no file manager yet (D-44, D-47): they are
// managed with a VNC server through a tunnel. Their Shell and Files buttons and
// tabs stay hidden until those work there, rather than open a page that can
// only fail.
const isWindows = (host) => host.os === 'windows';

function shellButton(host) {
  if (!host.online || !host.can_shell || isWindows(host)) return null;
  // A real link styled as a button, so it works from the keyboard and opens in
  // a new tab with a middle click, like the other links.
  // ">_" is a shell prompt, drawn as plain text in the monospace font, so there
  // is no icon file and nothing to load. It is decoration: screen readers just
  // read "Shell".
  const link = h('a', { class: 'btn btn-small', href: terminalHref(host.id) },
    h('span', { class: 'prompt', 'aria-hidden': 'true' }, '>_'),
    'Shell');
  // The whole row opens the host page when clicked. Do not let this click also
  // reach the row, or the row would send the browser to the host page instead.
  link.addEventListener('click', (event) => event.stopPropagation());
  return link;
}

// The Files button on a host's row. Every role in a group may browse files
// (files_read), and a host is only listed to people who have a role in its
// group or are admins, so no permission flag is needed: the button only needs
// the host to be online, because a files session needs the agent. What the
// person may then do is decided by the session itself (read-only or not).
function filesButton(host) {
  if (!host.online || isWindows(host)) return null;
  const link = h('a', { class: 'btn btn-small', href: filesHref(host.id) }, icon(ICON_FOLDER), 'Files');
  link.addEventListener('click', (event) => event.stopPropagation()); // not also the row's own link
  return link;
}

// Where the remote screen of a host lives (D-49): a VNC server on the host,
// reached through a tunnel, drawn by noVNC.
function screenHref(hostId) {
  return hostLink(hostId) + '/screen';
}

// Whether the host has a VNC server to show (D-50): the agent looks at
// 127.0.0.1:5900 and says so in its heartbeat. An offline host has no heartbeat,
// and an agent older than 0.8.0 does not send the flag, so both read as "no".
function hasVnc(host) {
  return Boolean(host.online && host.heartbeat && host.heartbeat.vnc);
}

// Whether this host has a screen to show at all (D-65): a Windows host always has one,
// and any other host has one if the agent found a VNC server running, or can start
// one, which it can only when a desktop is running (wayvnc or x11vnc is installed for
// it). A headless server (no display) is neither, so it gets no Screen tab and no VNC
// button. A tunnel needs the same role as a shell, so a person without it sees none either.
function hasScreen(host) {
  return Boolean(host.can_shell && (isWindows(host) || hasVnc(host) || canSwitchVnc(host)));
}

// The VNC button on a host's row. The host has to be online and have a screen. It is
// offered whether or not VNC is running (D-65): the Screen page it opens shows the
// screen, or, when VNC is switched off, a Start VNC button, or what is missing.
function vncButton(host) {
  if (!host.online || !hasScreen(host)) return null;
  const link = h('a', { class: 'btn btn-small', href: screenHref(host.id) }, icon(ICON_HOSTS), 'VNC');
  link.addEventListener('click', (event) => event.stopPropagation()); // not also the row's own link
  return link;
}

// The Docker button on a host's row: same eligibility check as the Docker tab (D-70).
function dockerButton(host) {
  if (!hasDocker(host)) return null;
  const link = h('a', { class: 'btn btn-small', href: dockerHref(host.id) }, icon(ICON_DOCKER), 'Docker');
  link.addEventListener('click', (event) => event.stopPropagation()); // not also the row's own link
  return link;
}

// The Proxmox button: a plain link to the Proxmox VE web interface of the host. Nothing
// goes through headnode and nothing is stored: the browser just opens
// https://<host address>:8006 in a new tab. Proxmox needs no agent for this, so the
// button does not wait for the host to be online.
const PROXMOX_PORT = 8006;

// A Proxmox VE host runs Proxmox's own kernel, whose version ends in "-pve" (for example
// 6.8.12-4-pve). Its /etc/os-release only says "Debian", so the kernel is the reliable
// sign; the platform name is checked too in case that ever changes.
function isProxmox(host) {
  const info = host.info || {};
  return /pve/i.test(info.kernel || '') || /proxmox/i.test(info.platform || '');
}

// Where the Proxmox web interface is, or '' when it cannot be known. The agent lists the
// host's own IPv4 addresses (virtual networks left out), and the first is the one used.
function proxmoxUrl(host) {
  const ips = (host.info && host.info.lan_ips) || [];
  return isProxmox(host) && ips.length > 0 ? 'https://' + ips[0] + ':' + PROXMOX_PORT : '';
}

// `withIcon` is for the host's row, where every button has one; the host page's buttons
// are plain text. noopener: the Proxmox page gets no handle back to this one.
function proxmoxButton(host, className, withIcon) {
  const url = proxmoxUrl(host);
  if (!url) return null;
  const link = h('a', {
    class: className, href: url, target: '_blank', rel: 'noopener noreferrer',
    title: 'Open the Proxmox web interface (' + url + ')',
  }, withIcon ? icon(ICON_HOSTS) : null, 'Proxmox');
  link.addEventListener('click', (event) => event.stopPropagation()); // not also the row's own link
  return link;
}

// Whether the agent can start and stop this host's VNC server (D-51, D-54): a
// TightVNC service on Windows (install.ps1 sets it up), or wayvnc / x11vnc on a
// Linux desktop (install.sh makes sure it is installed).
function canSwitchVnc(host) {
  return Boolean(host.online && host.can_shell && host.heartbeat && host.heartbeat.vnc_control);
}

// "CPU 3% / RAM 7% / Disk 5%", with a warning color per value. Offline hosts
// have no heartbeat, so they show a dash instead of old numbers.
function usageSummary(host) {
  const hb = host.heartbeat;
  if (!hb) return h('span', { class: 'sub' }, '—');
  const line = (label, pct) => h('div', { class: usageClass(pct) }, label + ' ' + pct + '%');
  return [
    line('CPU', Math.round(hb.cpu_percent)),
    line('RAM', percent(hb.mem_used, hb.mem_total)),
    line('Disk', percent(hb.disk_used, hb.disk_total)),
  ];
}

// "Add host" on the Hosts page: choose the group the new host joins, or no
// group. "No group" is the first and default choice: a host in the wrong group
// would be visible to people who should not see it, while an ungrouped one is
// only visible to administrators, who can move it afterwards.
async function addHostDialog() {
  const groups = await loadList('/api/groups');
  if (!groups) return;

  const select = h('select', { class: 'input', name: 'group' },
    h('option', { value: '' }, 'No group (administrators only)'),
    groups.map((g) => h('option', { value: g.id }, g.name)));
  openDialog({
    title: 'Add host',
    fields: [
      h('p', { class: 'sub' }, 'Pick the group the new host joins. You can move it to another group later.'),
      field('Group', select),
    ],
    submitLabel: 'Create enroll token',
    onSubmit: async () => {
      const result = await api('POST', '/api/enroll-tokens', {
        group_id: select.value === '' ? null : Number(select.value),
      });
      return result.ok ? enrollResult(result.data) : errorText(result);
    },
  });
}

// "Add host" on a group's page: the host joins that group, so there is nothing
// to choose. The token is created at once and the command is shown.
async function addHostToGroup(group) {
  const result = await api('POST', '/api/enroll-tokens', { group_id: group.id });
  if (!result.ok) {
    messageDialog('Could not create the enroll token', errorText(result));
    return;
  }
  openDialog({
    title: 'Add host to ' + group.name,
    fields: enrollResult(result.data),
    submitLabel: 'Done',
    cancelLabel: null,
    onSubmit: async () => null,
  });
}

// What to show once the server has made a token: the command to run on the host.
function enrollResult(data) {
  const where = data.group_name
    ? 'The host joins the group "' + data.group_name + '".'
    : 'The host will have no group, so only administrators can see it until you move it to one.';
  return [
    h('p', {}, 'Run one command on the host, in a terminal on that machine. It downloads the agent from this server, ' +
      'connects the host and keeps it running (as a service, started at boot). ' + where),
    h('h3', { class: 'command-title' }, 'Linux'),
    commandBlock(data.install_command),
    h('p', { class: 'sub' }, 'With systemd (x86-64 or ARM64). The agent runs as the user who types this (with sudo: ' +
      'that user, not root), so a terminal opened from here is that user\'s shell. Add --user NAME at the end ' +
      'to pick another account; logged in as root, the agent runs as root.'),
    // Older servers do not send this one: the Linux command is then all there is.
    // The list is spread, not nested: the dialog puts these in with replaceChildren,
    // which does not flatten arrays (see openDialog).
    ...(data.install_command_windows ? [
      h('h3', { class: 'command-title' }, 'Windows'),
      commandBlock(data.install_command_windows),
      h('p', { class: 'sub' }, 'In PowerShell opened with "Run as administrator" (64-bit Windows). ' +
        'Windows hosts show their CPU, memory and disk; their screen is reached with VNC (docs/windows.md).'),
    ] : []),
    h('p', { class: 'sub' }, 'The token is shown only now, is valid for 24 hours and works for several hosts.'),
  ];
}

// A command in a code box, with its own Copy button. A command of several lines
// (the Publish snippets) passes multiline, so its line breaks are shown.
function commandBlock(command, multiline = false) {
  const code = h('div', { class: multiline ? 'code-block multiline' : 'code-block' }, command);
  const copy = button('Copy command', 'btn', async () => {
    try {
      await navigator.clipboard.writeText(command);
      copy.textContent = 'Copied';
    } catch (err) {
      // The clipboard API only works on https:// and localhost. Elsewhere,
      // select the text so Ctrl+C works.
      const range = document.createRange();
      range.selectNodeContents(code);
      getSelection().removeAllRanges();
      getSelection().addRange(range);
      copy.textContent = 'Press Ctrl+C';
    }
  });
  return h('div', {}, code, copy);
}

// ------------------------------------------------------- Host detail page

function renderHost(host) {
  document.title = host.name + ' · headnode';
  const info = host.info || {};

  const actions = isAdmin() ? [
    button('Edit', 'btn', () => editHostDialog(host)),
    button('Delete', 'btn danger-text', () => deleteHostDialog(host)),
  ] : [];
  // The person's own infra-node, when they set one on the Profile (D-81): its host list, searched for this
  // host's name. The two apps match hosts by name, so the host should have the same name in both.
  const infra = infraLink('/#/hosts?q=' + encodeURIComponent(host.name));
  if (infra) {
    actions.unshift(h('a', { class: 'btn', href: infra, target: '_blank', rel: 'noopener noreferrer' }, 'Open in infra-node ↗'));
  }

  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null, actions),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'overview'),
  ];

  if (host.online && host.heartbeat) {
    page.push(h('h2', {}, 'Usage'), usageBlock(host.heartbeat));
  } else if (!host.online) {
    page.push(h('div', { class: 'notice' },
      'Host offline. Make sure the headnode-agent service is running on this host.'));
  }

  const facts = [
    ['Group', host.group_name || 'No group (visible to administrators only)'],
    ['Hostname', host.hostname],
    ['Platform', info.platform],
    ['Kernel', info.kernel],
    ['Architecture', host.os + '/' + host.arch],
    ['CPU', info.cpu_model ? info.cpu_model + ' · ' + info.cpu_cores + ' cores' : ''],
    ['Memory', info.mem_total ? formatBytes(info.mem_total) : ''],
    ['Addresses', (info.lan_ips || []).join(', ')],
    ['Agent version', host.version],
    ['Agent ID', h('span', { class: 'mono' }, host.id)],
    ['Enrolled', new Date(host.created_at).toLocaleString()],
    ['Last seen', host.last_seen_at ? new Date(host.last_seen_at).toLocaleString() : 'Never'],
  ];
  page.push(h('h2', {}, 'Details'), h('dl', { class: 'facts' },
    facts.map(([label, value]) => [
      h('dt', {}, label),
      h('dd', {}, value || '—'),
    ])));
  return page;
}

function usageBlock(hb) {
  const rows = [
    ['CPU', Math.round(hb.cpu_percent), Math.round(hb.cpu_percent) + '%'],
    ['Memory', percent(hb.mem_used, hb.mem_total),
      formatBytes(hb.mem_used) + ' of ' + formatBytes(hb.mem_total)],
    ['Disk /', percent(hb.disk_used, hb.disk_total),
      formatBytes(hb.disk_used) + ' of ' + formatBytes(hb.disk_total)],
  ];
  const block = h('div', { class: 'usage' }, rows.map(([label, pct, text]) => {
    const fill = h('div', { class: 'bar-fill' });
    // Set through the DOM, not a style="" attribute: the Content-Security-Policy
    // blocks inline style attributes but allows this.
    fill.style.width = Math.min(pct, 100) + '%';
    return h('div', { class: 'usage-row ' + usageClass(pct) },
      h('div', { class: 'usage-label' }, label),
      h('div', { class: 'usage-body num' }, text, h('div', { class: 'bar' }, fill)));
  }));
  block.append(
    h('div', { class: 'usage-row' },
      h('div', { class: 'usage-label' }, 'Uptime'),
      h('div', { class: 'usage-body num' }, formatDuration(hb.uptime_sec))));
  return block;
}

async function editHostDialog(host) {
  const groups = await loadList('/api/groups');
  if (!groups) return;

  const name = h('input', { class: 'input', name: 'name', value: host.name, required: '', maxlength: '255' });
  const group = h('select', { class: 'input', name: 'group' },
    h('option', { value: '' }, 'No group (administrators only)'),
    groups.map((g) => h('option', { value: g.id, selected: g.id === host.group_id ? '' : null }, g.name)));

  openDialog({
    title: 'Edit host',
    fields: [field('Name', name), field('Group', group)],
    submitLabel: 'Save',
    onSubmit: async () => {
      const result = await api('PATCH', '/api/hosts/' + host.id, {
        name: name.value,
        group_id: group.value === '' ? null : Number(group.value),
      });
      return result.ok ? null : errorText(result);
    },
  });
}

function deleteHostDialog(host) {
  confirmDialog({
    title: 'Delete host',
    message: 'Delete "' + host.name + '"? Its agent is disconnected and its credentials stop working. ' +
      'To manage the machine again you must enroll it again. This cannot be undone.',
    confirmLabel: 'Delete host',
    onConfirm: async () => {
      const result = await api('DELETE', '/api/hosts/' + host.id);
      if (result.ok) location.hash = '#/hosts'; // the page it was on no longer exists
      return result;
    },
  });
}

// ------------------------------------------------------------ Terminal page

// Unlike the other pages, the terminal and the file manager are not redrawn
// every 2 seconds: that would destroy them. Their routes are "static" (see
// refresh), and leaving the page disposes of what they hold here.
let pageSession = null; // { dispose() } of the terminal or file manager on screen

function disposePage() {
  accountChanged = () => {}; // the page that wanted to hear about the account is going
  if (pageSession) {
    pageSession.dispose();
    pageSession = null;
  }
}

// The browser's end of a session: a WebSocket to the server, which pairs it
// with the agent's end (protocol.md §4). The browser sends its login cookie
// and an Origin header by itself, and the server checks both.
function openSocket(sessionId) {
  const scheme = location.protocol === 'https:' ? 'wss://' : 'ws://';
  return new WebSocket(scheme + location.host + '/ui/sessions/' + sessionId);
}

// Overview | Terminal, on both pages of a host (design.md §6).
function hostTabs(host, active, picker = null) {
  return h('nav', { class: 'tabs' },
    h('a', { href: hostLink(host.id), class: active === 'overview' ? 'active' : null }, 'Overview'),
    // Network and Tunnels (M14, D-77) need the role of a shell: the ports a host listens on say
    // which services run there, and a tunnel reaches them. The tab of the page you are on stays.
    host.can_shell || active === 'network'
      ? h('a', { href: networkHref(host.id), class: active === 'network' ? 'active' : null }, 'Network')
      : null,
    host.can_shell || active === 'tunnels'
      ? h('a', { href: tunnelsHref(host.id), class: active === 'tunnels' ? 'active' : null }, 'Tunnels')
      : null,
    isWindows(host) ? null : h('a', { href: terminalHref(host.id), class: active === 'terminal' ? 'active' : null }, 'Terminal'),
    isWindows(host) ? null : h('a', { href: filesHref(host.id), class: active === 'files' ? 'active' : null }, 'Files'),
    // Where there is a screen (D-65): the Screen page is where VNC is started, so it
    // cannot wait for VNC to be running; but a server with no display has none. The tab of
    // the page you are on stays, so it does not vanish under you.
    hasScreen(host) || active === 'screen'
      ? h('a', { href: screenHref(host.id), class: active === 'screen' ? 'active' : null }, 'Screen')
      : null,
    // Only where the agent found a Docker Engine (D-70); the tab of the page you are on stays.
    hasDocker(host) || active === 'docker'
      ? h('a', { href: dockerHref(host.id), class: active === 'docker' ? 'active' : null }, 'Docker')
      : null,
    // Only where the server says this person may use it (M16, D-82): systemd on the host and the role of a shell.
    host.can_services || active === 'services'
      ? h('a', { href: servicesHref(host.id), class: active === 'services' ? 'active' : null }, 'Services')
      : null,
    // Last, and not a page of ours: it leaves for the host's own Proxmox web interface.
    proxmoxButton(host, null, false),
    // The account the pages of this host act as, at the right end (D-75). Only the pages that
    // are built once per visit have it: a drop-down redrawn by the 2-second poll could not be used.
    picker);
}

// What the Terminal and Files pages say when someone opens them for a Windows
// host anyway (an old link, or the address typed by hand).
function windowsNotice(host) {
  return h('div', { class: 'notice' },
    host.name + ' is a Windows host. It has no terminal or file manager yet: use the VNC button on the Hosts page ' +
    '(it appears when a VNC server runs on the host), or hnctl forward 5900:' + host.name + ':127.0.0.1:5900 with a VNC viewer. ' +
    'See docs/windows.md.');
}

function renderTerminalPage(host) {
  document.title = host.name + ' · headnode';
  const picker = host.online && !isWindows(host) ? accountPicker(host) : null;
  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'terminal', picker),
  ];
  if (isWindows(host)) {
    page.push(windowsNotice(host));
    return page;
  }
  if (!host.online) {
    page.push(h('div', { class: 'notice' },
      'Host offline. Make sure the headnode-agent service is running on this host, then reload this page.'));
    return page;
  }

  const box = h('div', { class: 'terminal' });
  const status = h('span', { class: 'sub' });
  const reconnect = h('button', { class: 'btn', type: 'button', hidden: '' }, 'Reconnect');
  // Escape is kept for the terminal in full screen (vim needs it), see fullscreenButton.
  page.push(box, h('div', { class: 'terminal-bar' }, status, reconnect, fullscreenButton(box, ['Escape'])));

  // xterm measures its box to decide how many columns fit, so the box has to be
  // on the page first. This runs right after refresh() has inserted the nodes.
  queueMicrotask(() => mountTerminal(host, box, status, reconnect));
  return page;
}

// The accounts an administrator may open a session as on this host (M13, D-73). The
// server sends them to administrators only, so for everybody else this is empty and no
// account picker is drawn: hiding it is a courtesy, the server refuses anyone else anyway.
function runAsAccounts(host) {
  return (host.info && host.info.run_as) || [];
}

// The account the pages of a host act as (M13, D-75): ONE choice for the whole stay on a
// host. The terminal, the file manager, Docker, downloads and file sends all use it, and
// moving between those tabs keeps it, so it is not asked again on each. It is kept nowhere:
// it is gone when you leave the host's pages (see the hashchange handler), and the next visit
// starts as the agent's own account. '' is the agent's own account.
let hostAccount = { hostId: null, name: '' };

// What the page that was opened wants done when the choice changes: the terminal reconnects
// as the other account, the file manager and Docker start a session for it. Set by the page
// when it is built, and cleared with it (disposePage).
let accountChanged = () => {};

function chosenAccount(host) {
  return hostAccount.hostId === host.id ? hostAccount.name : '';
}

// The picker: one drop-down of account names at the right end of the tabs, in the size of
// the other small inputs. The agent's own account first, then each account the host offers.
// null when there is nothing to choose: for everybody but administrators (the server sends
// the list to nobody else), and on a host that lists no account.
function accountPicker(host) {
  const accounts = runAsAccounts(host);
  if (accounts.length === 0) return null;
  // Only the name of the account: the host is already the title of the page.
  const select = h('select', { class: 'input input-small account-picker', 'aria-label': 'Account' },
    h('option', { value: '' }, (host.info && host.info.user) || 'agent'),
    accounts.map((name) => h('option', { value: name }, name)));
  // An account that the host no longer offers is forgotten, not shown as an empty box.
  const chosen = chosenAccount(host);
  select.value = accounts.includes(chosen) ? chosen : '';
  hostAccount = { hostId: host.id, name: select.value };
  select.addEventListener('change', () => {
    hostAccount = { hostId: host.id, name: select.value };
    accountChanged();
  });
  return select;
}

// A button that shows the terminal or the remote screen in the browser's own full-screen
// mode: `target` is the box that fills the screen, and the terminal or viewer inside it
// resizes itself (both already follow their box's size). Esc leaves full screen, which
// would be a problem for vim and for a remote desktop, so where the browser allows it
// (Chrome and Edge; hold Esc to leave) the keys in lockKeys are kept for the page
// while the box is full screen. Browsers without full screen get no button.
function fullscreenButton(target, lockKeys) {
  if (!document.fullscreenEnabled) return null;
  const b = button('Full screen', 'btn btn-small fullscreen', async () => {
    if (document.fullscreenElement) {
      await document.exitFullscreen();
      return;
    }
    try {
      await target.requestFullscreen();
    } catch (err) {
      return; // refused: nothing to do
    }
    try {
      await navigator.keyboard.lock(lockKeys);
    } catch (err) { /* no keyboard lock in this browser: Esc leaves full screen as usual */ }
    // The click moved focus to the button: put it back where typing goes.
    const typing = target.querySelector('textarea, canvas');
    if (typing) typing.focus();
  });
  return b;
}

// Given back to the browser as soon as nothing is full screen any more.
document.addEventListener('fullscreenchange', () => {
  if (!document.fullscreenElement && navigator.keyboard && navigator.keyboard.unlock) navigator.keyboard.unlock();
});

// Text from the server that will be written into the terminal: control
// characters are removed, so it cannot carry escape sequences that move the
// cursor or redraw the screen (a close reason comes from the agent).
function plain(text) {
  return String(text || '').replace(/[\u0000-\u001f\u007f]/g, '');
}

function mountTerminal(host, box, status, reconnect) {
  if (!window.Terminal || !window.FitAddon) {
    box.replaceChildren(h('div', { class: 'notice' },
      'The terminal library is missing. Download xterm.js into web/vendor (see web/vendor/README.md) and restart the server.'));
    return;
  }

  const style = getComputedStyle(document.documentElement);
  const term = new Terminal({
    cursorBlink: true,
    fontSize: 13,
    fontFamily: style.getPropertyValue('--mono'),
    scrollback: 5000,
    theme: { background: style.getPropertyValue('--terminal-bg').trim() },
  });
  const fit = new FitAddon.FitAddon();
  term.loadAddon(fit);
  term.open(box);
  fit.fit();

  const encoder = new TextEncoder();
  let ws = null;
  let disposed = false;
  const live = () => ws !== null && ws.readyState === WebSocket.OPEN;

  // Keystrokes go to the host as binary frames, resizes as a text frame
  // (protocol.md §4).
  term.onData((data) => { if (live()) ws.send(encoder.encode(data)); });
  // Some input is raw bytes, not text, for example mouse reports in vim.
  term.onBinary((data) => { if (live()) ws.send(Uint8Array.from(data, (c) => c.charCodeAt(0))); });
  term.onResize(({ cols, rows }) => { if (live()) ws.send(JSON.stringify({ type: 'resize', cols, rows })); });
  // Fit the terminal to its box whenever the box changes size (the window was resized).
  const observer = new ResizeObserver(() => fit.fit());
  observer.observe(box);

  // Who the terminal is for: the account chosen for this host, '' being the agent's own.
  const account = () => chosenAccount(host);
  // The page says whose terminal this is, NAME@host, as a shell prompt does.
  const label = () => (account() ? account() + '@' + host.name : host.name);

  // Counts the connects: an account chosen twice in a row must not leave two sockets.
  let attempt = 0;
  async function connect() {
    const mine = ++attempt;
    reconnect.hidden = true;
    status.textContent = 'Connecting…';
    const who = account();
    document.title = label() + ' · headnode';
    const params = { cols: term.cols, rows: term.rows };
    if (who) params.run_as = who;
    const result = await api('POST', '/api/hosts/' + host.id + '/sessions', { kind: 'shell', params });
    if (disposed || mine !== attempt) return; // closed, or another account was chosen meanwhile
    if (!result.ok) {
      term.write('\r\n' + plain(errorText(result)) + '\r\n');
      status.textContent = 'Not connected';
      reconnect.hidden = false;
      return;
    }

    ws = openSocket(result.data.id);
    ws.binaryType = 'arraybuffer';
    ws.onopen = () => {
      status.textContent = who ? 'Connected as ' + label() : 'Connected';
      term.focus();
    };
    ws.onmessage = (event) => {
      if (event.data instanceof ArrayBuffer) term.write(new Uint8Array(event.data));
    };
    ws.onclose = (event) => {
      if (disposed) return;
      const why = plain(event.reason);
      term.write('\r\n[session closed' + (why ? ': ' + why : '') + ']\r\n');
      status.textContent = 'Not connected';
      reconnect.hidden = false;
    };
  }
  reconnect.addEventListener('click', () => {
    term.clear();
    connect();
  });
  // Choosing another account ends this terminal and opens one for that account. The old
  // socket's close handler is taken off first: it would write "[session closed]" into
  // the terminal of the new account.
  accountChanged = () => {
    if (ws) {
      ws.onclose = null;
      ws.close(1000);
      ws = null;
    }
    term.clear();
    connect();
  };

  pageSession = {
    dispose() {
      disposed = true;
      observer.disconnect();
      // Closing the WebSocket is what ends the shell on the host: the server's
      // relay passes the close on and the agent kills the shell.
      if (ws) ws.close(1000);
      term.dispose();
    },
  };
  connect();
}

// ------------------------------------------------------------- Screen page

// The screen of a host (D-44, D-49): noVNC, a VNC viewer written in JavaScript
// (web/vendor/novnc), speaking to a VNC server on the host's own loopback
// through a `tunnel` session. The server lets a browser tunnel to this one port
// only, so a VNC server on the host is all the host needs.
const VNC_TARGET = '127.0.0.1:5900';

function renderScreenPage(host) {
  document.title = host.name + ' · headnode';
  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'screen'),
  ];
  if (!host.online) {
    page.push(h('div', { class: 'notice' },
      'Host offline. Make sure the headnode-agent service is running on this host, then reload this page.'));
    return page;
  }

  const status = h('span', { class: 'sub' }, 'Loading the viewer…');
  const cad = button('Ctrl+Alt+Del', 'btn btn-small', () => {});
  cad.disabled = true; // until connected
  const toggle = button('Disconnect', 'btn btn-small', () => {});

  // The screen is three boxes (D-65). `view` is what noVNC draws into, and it scales the
  // screen to fit `view`. `pan` is a scrolling box around it: when `view` is made bigger
  // than `pan` the picture is zoomed in, and the scrollbars move around it. That is how a
  // computer with several monitors, which is far wider than the window, can be looked at
  // closely. `box` holds both, and is what goes full screen.
  const view = h('div', { class: 'screen-view' });
  const pan = h('div', { class: 'screen-pan' }, view);
  // While Pan is on this sheet is over the screen: dragging it scrolls `pan`, and nothing
  // reaches the remote computer.
  const grab = h('div', { class: 'screen-grab', hidden: '' });
  const tools = {
    fit: button('Fit', 'btn btn-small', () => {}),
    out: button('−', 'btn btn-small', () => {}),
    in: button('+', 'btn btn-small', () => {}),
    actual: button('1:1', 'btn btn-small', () => {}),
    pan: button('Pan', 'btn btn-small', () => {}),
    label: h('span', { class: 'zoom-label' }, 'Fit'),
  };
  tools.fit.title = 'Fit the whole screen in the window';
  tools.out.title = 'Zoom out';
  tools.in.title = 'Zoom in';
  tools.actual.title = 'Actual size: one pixel of the remote screen is one pixel here';
  tools.pan.title = 'Drag the screen around while zoomed in (the scrollbars and the mouse wheel work too)';
  for (const b of [tools.fit, tools.out, tools.in, tools.actual, tools.pan]) b.disabled = true; // until connected
  // Inside the box, not in the bar above it: the bar is not there in full screen.
  const toolbar = h('div', { class: 'screen-tools', hidden: '' }, tools.fit, tools.out, tools.label, tools.in, tools.actual, tools.pan);
  tools.bar = toolbar; // shown by mountScreen while there is a screen to zoom
  const box = h('div', { class: 'screen' }, pan, grab, toolbar);

  // Stop VNC / Start VNC switches the server on the host off or on (D-51), to save
  // its resources. Its label follows the host's real state, which mountScreen
  // keeps asking for: this page is drawn once and the poll does not redraw it.
  const power = button('Stop VNC', 'btn btn-small', () => {});
  power.hidden = true; // until mountScreen knows that this host can be switched
  // In full screen a remote desktop also gets Esc, Tab, Alt and the Windows key.
  const fullscreen = fullscreenButton(box, ['Escape', 'Tab', 'AltLeft', 'AltRight', 'MetaLeft', 'MetaRight']);
  page.push(h('div', { class: 'screen-bar' }, status, h('div', { class: 'screen-actions' }, cad, toggle, power, fullscreen)), box);

  // Built after the box is on the page: noVNC measures it to scale the screen.
  queueMicrotask(() => mountScreen(host, { box, pan, view, grab, tools, status, cad, toggle, power }));
  return page;
}

// Asks for the VNC password (the VNC server's own, not a headnode one). It goes to
// the server for this connection only, and is never stored. Resolves with the
// password, or null if the person cancelled.
function askVncPassword(hostName) {
  return new Promise((resolve) => {
    const password = h('input', { class: 'input', type: 'password', name: 'password', autocomplete: 'off', required: '' });
    let answered = false;
    openDialog({
      title: 'VNC password',
      fields: [
        h('p', { class: 'sub' }, 'The password of the VNC server on ' + hostName + '. It is used for this connection and is never stored.'),
        field('Password', password),
      ],
      submitLabel: 'Connect',
      onSubmit: async () => {
        answered = true;
        resolve(password.value);
        return null;
      },
      onClose: () => { if (!answered) resolve(null); },
    });
  });
}

async function mountScreen(host, ui) {
  const { box, pan, view, grab, tools, status, cad, toggle, power } = ui;
  let disposed = false;
  let rfb = null;
  let ws = null;
  let closeReason = ''; // why the tunnel closed, from the agent: "connect: connection refused"...
  let everConnected = false; // did the screen appear at all in this attempt?
  let attempting = false;    // between "Connect" and the connection ending
  let latest = host;         // the host as the server last described it (see watchHost)
  let wasUp = hasVnc(host);
  let pending = null;        // { enabled, at } while a Start or Stop VNC is in flight
  let watcher = null;
  let sizeWatch = null;      // follows the size of the box the screen is shown in

  pageSession = {
    dispose() {
      disposed = true;
      clearInterval(watcher);
      if (sizeWatch) sizeWatch.disconnect();
      if (rfb) {
        try { rfb.disconnect(); } catch (err) { /* already gone */ }
      }
      if (ws) ws.close(1000);
    },
  };

  // noVNC is a set of ES modules, loaded when this page opens (and not on every
  // page of the dashboard). If the files are not there, say so.
  let RFB;
  try {
    RFB = (await import('/vendor/novnc/core/rfb.js')).default;
  } catch (err) {
    if (disposed) return;
    box.replaceChildren(h('div', { class: 'notice' },
      'The screen viewer library is missing. Download noVNC into web/vendor (see web/vendor/README.md) and restart the server.'));
    status.textContent = '';
    toggle.hidden = true;
    return;
  }
  if (disposed) return;

  // To see what the VNC server offers during login (the "Server security types" lines)
  // when the console shows only a failure, run  localStorage.setItem('headnode-vnc-debug', '1')
  // in the browser console and reload. Off by default: debug logging is very chatty.
  try {
    if (localStorage.getItem('headnode-vnc-debug')) {
      (await import('/vendor/novnc/core/util/logging.js')).initLogging('debug');
    }
  } catch (err) { /* no storage, or an unexpected library layout: carry on without it */ }
  if (disposed) return;

  async function connect() {
    attempting = true;
    everConnected = false;
    toggle.textContent = 'Disconnect';
    cad.disabled = true;
    status.textContent = 'Connecting…';
    closeReason = '';
    const result = await api('POST', '/api/hosts/' + host.id + '/sessions', { kind: 'tunnel', params: { target: VNC_TARGET } });
    if (disposed) return;
    if (!result.ok) {
      ended(plain(errorText(result)));
      return;
    }

    ws = openSocket(result.data.id);
    // Added before noVNC attaches its own handlers, so this runs first and the
    // reason is known by the time noVNC reports the disconnect.
    ws.addEventListener('close', (event) => { closeReason = plain(event.reason); });
    rfb = new RFB(view, ws, {});
    rfb.scaleViewport = true;   // the whole screen, scaled to `view` (which zoom resizes)
    rfb.resizeSession = false;  // never change the host's own resolution
    rfb.background = '#111010';
    // The remote screen can change size (a monitor was plugged in, the resolution was
    // changed): noVNC then changes its canvas, and the zoom has to follow.
    const canvas = view.querySelector('canvas');
    if (canvas) new MutationObserver(layout).observe(canvas, { attributes: true, attributeFilter: ['width', 'height'] });
    rfb.addEventListener('connect', () => {
      everConnected = true;
      status.textContent = 'Connected';
      cad.disabled = false;
      layout();
      rfb.focus();
    });
    rfb.addEventListener('desktopname', (event) => {
      status.textContent = 'Connected: ' + plain(event.detail.name); // text from the host: shown as text
    });
    // The VNC server's password is made by the agent each time VNC is started, and the
    // server hands it only to someone allowed to open this screen (D-64). It is tried
    // once by itself; if it is refused (VNC was restarted a moment ago, say), the
    // person is asked, as for a VNC server headnode does not manage.
    let givenPassword = result.data.vnc_password || '';
    rfb.addEventListener('credentialsrequired', async () => {
      if (givenPassword) {
        const password = givenPassword;
        givenPassword = '';
        rfb.sendCredentials({ password });
        return;
      }
      const password = await askVncPassword(host.name);
      if (disposed || !rfb) return;
      if (password === null) {
        rfb.disconnect();
        return;
      }
      rfb.sendCredentials({ password });
    });
    rfb.addEventListener('securityfailure', (event) => {
      closeReason = plain((event.detail && event.detail.reason) || 'the VNC server refused the password');
    });
    rfb.addEventListener('disconnect', (event) => {
      rfb = null;
      ws = null;
      if (disposed) return;
      layout(); // the buttons that need a screen are switched off again
      // For whoever has to find out why a connection dropped: the browser's console.
      console.info('noVNC disconnected', { clean: event.detail && event.detail.clean, tunnelReason: closeReason, everConnected });
      ended(closeReason, event.detail && event.detail.clean);
    });
  }

  // What the person is told when the connection is over, and why.
  function ended(reason, clean) {
    attempting = false;
    cad.disabled = true;
    toggle.textContent = 'Reconnect';
    if (/refused/i.test(reason)) {
      // Nothing answers on 5900. When headnode can switch the VNC server, that is
      // most likely because it is switched off.
      status.textContent = canSwitchVnc(latest)
        ? 'VNC is switched off on this host. Press Start VNC to turn it on.'
        : 'Nothing is listening on port 5900 of this host. Install a VNC server there and set it to ' +
          'accept connections from this machine only (docs/windows.md), then Reconnect.';
    } else if (reason) {
      status.textContent = 'Disconnected: ' + reason;
    } else if (!everConnected) {
      // The tunnel worked (the VNC server accepted it) but the screen never appeared:
      // the viewer could not log in, or a password was not given. The usual cause is
      // TightVNC 4, whose login (SRP) no browser viewer speaks (D-53).
      status.textContent = 'The viewer could not log in to the VNC server on this host. ' +
        'TightVNC 4 cannot be used from the browser: run the install command on the host again with -ReplaceVnc ' +
        'at the end to swap it for TightVNC 2.8.90 (docs/windows.md). The browser console (F12) has the exact reason.';
    } else {
      status.textContent = clean === false ? 'The connection was lost.' : 'Disconnected.';
    }
  }

  // ---- Start / Stop VNC, and keeping up with the host's real state
  function showPower() {
    power.hidden = !canSwitchVnc(latest);
    if (power.hidden) return;
    const up = hasVnc(latest);
    // A request is over when the host reports what was asked for (or after 20 s).
    if (pending && (pending.enabled === up || Date.now() - pending.at > 20000)) pending = null;
    power.disabled = pending !== null;
    power.textContent = pending ? (pending.enabled ? 'Starting…' : 'Stopping…') : (up ? 'Stop VNC' : 'Start VNC');
    power.classList.toggle('btn-primary', !up && !pending); // Start VNC is the thing to press when there is no screen
  }

  power.addEventListener('click', async () => {
    const enabled = !hasVnc(latest);
    pending = { enabled, at: Date.now() };
    showPower();
    if (!enabled && rfb) rfb.disconnect(); // hang up first, instead of being cut off
    const result = await api('POST', '/api/hosts/' + host.id + '/vnc', { enabled });
    if (disposed) return;
    if (!result.ok) {
      pending = null;
      status.textContent = plain(errorText(result));
      showPower();
    }
  });

  // This page is drawn once, so it asks for the host's state itself, every 2 seconds
  // (like the Hosts page does). That is how the button learns that the VNC server
  // really stopped or started, and how the screen appears by itself after Start VNC.
  async function watchHost() {
    const result = await api('GET', '/api/hosts/' + host.id);
    if (disposed || !result.ok) return;
    latest = result.data;
    const up = hasVnc(latest);
    showPower();
    if (up && !wasUp && !rfb && !attempting) {
      connect(); // it was switched on: show the screen
    } else if (!up && wasUp && canSwitchVnc(latest)) {
      status.textContent = 'VNC is switched off on this host. Press Start VNC to turn it on.';
      cad.disabled = true;
      toggle.textContent = 'Reconnect';
    }
    wasUp = up;
  }
  watcher = setInterval(watchHost, 2000);
  showPower();

  // ---- Zoom and panning (D-65). noVNC scales the screen to fit `view`; `view` is made as
  // big as the zoom asks, inside the scrolling box `pan`. Zooming by the size of the box,
  // and not by scaling the picture with CSS, keeps noVNC's own mapping of the mouse right.
  let zoom = 'fit'; // 'fit', or how many pixels here one pixel of the remote screen takes (1 = actual size)
  let panning = false;

  // The remote screen's size in pixels: noVNC's canvas has it, while a screen is shown.
  function framebuffer() {
    const canvas = rfb && view.querySelector('canvas');
    return canvas && canvas.width ? { w: canvas.width, h: canvas.height } : null;
  }
  const fitScale = (fb) => Math.min(pan.clientWidth / fb.w, pan.clientHeight / fb.h);
  const currentScale = (fb) => (zoom === 'fit' ? fitScale(fb) : zoom);

  // Sizes `view` for the zoom, which makes noVNC scale the screen to match.
  function layout() {
    const fb = framebuffer();
    for (const b of [tools.fit, tools.out, tools.in, tools.actual, tools.pan]) b.disabled = !fb;
    tools.bar.hidden = !fb;
    if (!fb) {
      view.style.width = '100%';
      view.style.height = '100%';
      tools.label.textContent = 'Fit';
      setPanning(false);
      return;
    }
    const scale = currentScale(fb);
    // Rounded down: a pixel too many would show scrollbars when the whole screen fits.
    view.style.width = Math.floor(fb.w * scale) + 'px';
    view.style.height = Math.floor(fb.h * scale) + 'px';
    tools.label.textContent = zoom === 'fit' ? 'Fit' : Math.round(scale * 100) + '%';
  }

  // Zooming in or out by a step. At or below "fit" it is fit: the whole screen is the
  // least that is shown, and the most is 8 times.
  function zoomTo(next) {
    const fb = framebuffer();
    if (!fb) return;
    zoom = next <= fitScale(fb) * 1.001 ? 'fit' : Math.min(next, 8);
    layout();
    if (rfb && !panning) rfb.focus(); // the click moved the keyboard to the button
  }
  tools.fit.addEventListener('click', () => zoomTo(0));
  tools.in.addEventListener('click', () => { const fb = framebuffer(); if (fb) zoomTo(currentScale(fb) * 1.25); });
  tools.out.addEventListener('click', () => { const fb = framebuffer(); if (fb) zoomTo(currentScale(fb) / 1.25); });
  tools.actual.addEventListener('click', () => {
    zoom = 1;
    layout();
    if (rfb && !panning) rfb.focus();
  });

  // Pan: while it is on, dragging scrolls the zoomed screen and nothing is sent to the remote computer.
  function setPanning(on) {
    panning = on;
    grab.hidden = !on;
    tools.pan.classList.toggle('active', on);
    if (!on && rfb) rfb.focus();
  }
  tools.pan.addEventListener('click', () => setPanning(!panning));
  let drag = null;
  grab.addEventListener('pointerdown', (event) => {
    drag = { x: event.clientX, y: event.clientY, left: pan.scrollLeft, top: pan.scrollTop };
    grab.setPointerCapture(event.pointerId);
    grab.classList.add('dragging');
  });
  grab.addEventListener('pointermove', (event) => {
    if (!drag) return;
    pan.scrollLeft = drag.left - (event.clientX - drag.x);
    pan.scrollTop = drag.top - (event.clientY - drag.y);
  });
  const endDrag = () => {
    drag = null;
    grab.classList.remove('dragging');
  };
  grab.addEventListener('pointerup', endDrag);
  grab.addEventListener('pointercancel', endDrag);
  grab.addEventListener('wheel', (event) => {
    event.preventDefault();
    pan.scrollBy(event.deltaX, event.deltaY);
  }, { passive: false });

  // The box changes size with the window, and in full screen.
  sizeWatch = new ResizeObserver(layout);
  sizeWatch.observe(pan);

  // VNC is not running on this host: say what to do, instead of trying a connection that cannot work.
  function showOff() {
    cad.disabled = true;
    toggle.textContent = 'Reconnect';
    status.textContent = canSwitchVnc(latest)
      ? 'VNC is switched off on this host. Press Start VNC to turn it on.'
      : 'No VNC server is running on this host. Install one that accepts connections from this machine only ' +
        '(docs/windows.md, docs/linux-screen.md), then press Reconnect.';
  }

  toggle.addEventListener('click', () => {
    if (rfb) rfb.disconnect(); // ends the session on the host: the tunnel closes with it
    else connect();
  });
  cad.addEventListener('click', () => { if (rfb) rfb.sendCtrlAltDel(); });
  if (hasVnc(host)) connect();
  else showOff();
}

// -------------------------------------------------------------- Files page

function filesHref(hostId) {
  return hostLink(hostId) + '/files';
}

function joinPath(dir, name) {
  return dir === '/' ? '/' + name : dir + '/' + name;
}

function renderFilesPage(host) {
  document.title = host.name + ' · headnode';
  const picker = host.online && !isWindows(host) ? accountPicker(host) : null; // admins only (D-75)
  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'files', picker),
  ];
  if (isWindows(host)) {
    page.push(windowsNotice(host));
    return page;
  }
  if (!host.online) {
    page.push(h('div', { class: 'notice' },
      'Host offline. Make sure the headnode-agent service is running on this host, then reload this page.'));
    return page;
  }
  const box = h('div', { class: 'files' });
  page.push(box);
  // Like the terminal: built once the box is on the page, and never redrawn by the poll.
  queueMicrotask(() => mountFiles(host, box));
  return page;
}

// The file manager talks to the agent over one session WebSocket. It sends a
// JSON request with an id, and the agent answers with the same id (protocol.md
// §4), so several requests can be in flight and each answer finds its caller.
function mountFiles(host, box) {
  let ws = null;
  let disposed = false;
  let readonly = true;  // until the server says otherwise
  let dir = null;       // the folder on show
  let nextId = 1;
  const pending = new Map(); // request id -> { resolve, reject }
  const backStack = [];      // the folders visited before this one, for the Back button
  let openMenu = null;       // an open menu (the folders under a ">", or a row's "more"): { el, owner }
  let entries = [];          // everything the host listed for this folder
  let sortKey = 'name';      // 'name', 'size' or 'date'
  let sortAscending = true;
  let filterText = '';
  let showHidden = false;    // dotfiles are hidden until asked for: a home folder is full of them
  const selected = new Set(); // names ticked in this folder (only ever names that are on screen)
  let baseMessage = '';      // what the message line goes back to after a short "Copied ..."
  let dragItems = null;      // the rows being dragged inside the page, to be moved into a folder

  // The path bar works like the Explorer's address bar. Every folder of the path
  // is a button that goes there, and the ">" after it lists the folders inside
  // it. Clicking the empty part of the bar turns it into a box you can type in.
  const crumbs = h('div', { class: 'crumbs' });
  const crumbsBox = h('div', { class: 'crumbs-wrap' }, crumbs);
  const backButton = iconButton('Back', ICON_BACK, goBack);
  backButton.disabled = true; // nothing to go back to yet
  const reloadButton = iconButton('Refresh', ICON_REFRESH, () => { if (dir) load(dir); });
  const newFolder = iconButton('New folder', ICON_NEW_FOLDER, () => newFolderDialog());
  newFolder.hidden = true; // shown once we know this session may change files
  const uploadButton = iconButton('Upload', ICON_UPLOAD, () => uploadDialog());
  uploadButton.hidden = true;
  const reconnect = h('button', { class: 'btn', type: 'button', hidden: '' }, 'Reconnect');
  // Who is browsing: the account chosen for this host, '' being the agent's own (D-75). It is
  // chosen at the top right of the page, and is the same for every tab of the host.
  const account = () => chosenAccount(host);
  const bar = h('div', { class: 'path-bar' }, backButton, crumbsBox, reloadButton, newFolder, uploadButton, reconnect);
  // Narrowing and showing: both only change what is drawn, never what the host is
  // asked, so they are instant even in a folder with thousands of entries.
  const filterInput = h('input', {
    class: 'input', type: 'search', placeholder: 'Filter this folder', autocomplete: 'off', spellcheck: 'false',
    'aria-label': 'Filter this folder',
  });
  filterInput.addEventListener('input', () => {
    filterText = filterInput.value;
    draw();
  });
  const hiddenBox = h('input', { type: 'checkbox' });
  hiddenBox.addEventListener('change', () => {
    showHidden = hiddenBox.checked;
    draw();
  });
  const tools = h('div', { class: 'files-tools' }, filterInput, h('label', { class: 'toggle' }, hiddenBox, 'Hidden files'));

  // Shown while something is ticked: what can be done to all of it at once.
  const selectionText = h('span', { class: 'selection-text' });
  const selectionBar = h('div', { class: 'selection-bar', hidden: '' },
    selectionText,
    button('Move to…', 'btn btn-small', () => transferDialog('move', selectedEntries())),
    button('Copy to…', 'btn btn-small', () => transferDialog('copy', selectedEntries())),
    // For people who may upload: it copies what is ticked to the server first.
    me && me.can_upload ? button('Send to hosts…', 'btn btn-small', () => sendToHosts(selectedEntries())) : null,
    button('Delete', 'btn btn-small btn-danger-text', () => deleteDialog(selectedEntries())));

  const message = h('div', { class: 'files-message sub' });
  const summary = h('div', { class: 'files-summary sub' }); // "Showing 3 of 120", "2 hidden items"
  const listing = h('div');
  box.replaceChildren(bar, tools, selectionBar, message, summary, listing);

  // Dropping files from the computer anywhere on the page uploads them into the
  // folder on show. (Rows dragged inside the page are a different thing: they
  // carry no files, so they never trigger this.)
  const hasFiles = (event) => event.dataTransfer && [...event.dataTransfer.types].includes('Files');
  box.addEventListener('dragover', (event) => {
    if (readonly || dir === null || !hasFiles(event)) return;
    event.preventDefault(); // without this the browser would open the file instead
    box.classList.add('drop-active');
  });
  box.addEventListener('dragleave', (event) => {
    if (!box.contains(event.relatedTarget)) box.classList.remove('drop-active');
  });
  box.addEventListener('drop', (event) => {
    if (!hasFiles(event)) return;
    event.preventDefault();
    box.classList.remove('drop-active');
    if (readonly || dir === null) return;
    uploadDropped([...event.dataTransfer.files]);
  });

  crumbs.addEventListener('click', (event) => {
    // Only a click on the empty part counts: the folder buttons do their own thing.
    if (dir !== null && (event.target === crumbs || event.target.classList.contains('crumb-fill'))) editPath();
  });
  // A click anywhere else, or Escape, closes the folder list.
  const onPointerDown = (event) => {
    // The buttons that open a menu toggle it themselves.
    if (openMenu && !openMenu.el.contains(event.target) && !event.target.closest('.crumb-chevron, .row-more')) closeMenu();
  };
  const onKeyDown = (event) => {
    if (event.key === 'Escape') closeMenu();
  };
  document.addEventListener('mousedown', onPointerDown);
  document.addEventListener('keydown', onKeyDown);

  // Draws "/ > home > sanca >": each name goes to that folder, each ">" lists the
  // folders inside the folder before it, so you can jump sideways in two clicks.
  function drawCrumbs() {
    closeMenu();
    const names = dir === '/' ? [] : dir.split('/').filter(Boolean);
    const parts = [];
    let path = '/';
    const add = (label, target) => {
      const crumb = button(label, 'crumb', () => load(target));
      makeDropTarget(crumb, target); // rows can be dropped on a folder of the path, to move them up
      parts.push(crumb);
      const chevron = h('button', { class: 'crumb-chevron', type: 'button', 'aria-label': 'Folders in ' + target }, icon(ICON_CHEVRON));
      chevron.addEventListener('click', () => showChildren(target, chevron));
      parts.push(chevron);
    };
    add('/', '/');
    for (const name of names) {
      path = joinPath(path, name);
      add(name, path);
    }
    crumbs.replaceChildren(...parts, h('div', { class: 'crumb-fill', title: 'Click to type a path' }));
    crumbs.scrollLeft = crumbs.scrollWidth; // a long path shows its end, where you are
  }

  function closeMenu() {
    if (openMenu) {
      openMenu.el.remove();
      openMenu = null;
    }
  }

  // The folder list under a ">". The names come from the host's disk, so they are
  // text like everything else (D-19).
  async function showChildren(target, chevron) {
    if (openMenu && openMenu.owner === chevron) { // a second click on the same ">" closes it
      closeMenu();
      return;
    }
    closeMenu();
    const menu = h('div', { class: 'menu', role: 'menu' }, h('div', { class: 'menu-note sub' }, 'Loading…'));
    // Right under the ">" that opened it.
    menu.style.left = Math.max(0, chevron.getBoundingClientRect().left - crumbsBox.getBoundingClientRect().left) + 'px';
    crumbsBox.append(menu);
    openMenu = { el: menu, owner: chevron };

    const result = await attempt('list', { path: target });
    if (!openMenu || openMenu.el !== menu) return; // it was closed while we waited
    if (!result.ok) {
      menu.replaceChildren(h('div', { class: 'menu-note danger' }, errorText(result)));
      return;
    }
    const folders = (result.data.entries || []).filter((entry) => entry.is_dir)
      .sort((a, b) => a.name.localeCompare(b.name));
    menu.replaceChildren(...(folders.length === 0
      ? [h('div', { class: 'menu-note sub' }, 'No folders')]
      : folders.map((entry) => button(entry.name, 'menu-item', () => {
        closeMenu();
        load(joinPath(target, entry.name));
      }))));
  }

  // The bar as a text box: type or paste a path, Enter goes there, Escape or
  // clicking away puts the folder buttons back.
  function editPath() {
    closeMenu();
    const input = h('input', {
      class: 'path-edit', value: dir, spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Folder path',
    });
    crumbs.replaceChildren(input);
    input.focus();
    input.select();
    let finished = false;
    const finish = (go) => {
      if (finished) return; // Enter, then the blur that removing the box causes
      finished = true;
      if (go) load(input.value);
      drawCrumbs(); // if the folder cannot be listed, the old path stays
    };
    input.addEventListener('keydown', (event) => {
      if (event.key === 'Enter') {
        event.preventDefault();
        finish(true);
      } else if (event.key === 'Escape') {
        finish(false);
      }
    });
    input.addEventListener('blur', () => finish(false));
  }

  // Back goes to the folder you were in before, not to the parent folder, like
  // the Back button of a browser: from /home, after coming from /home/sanca, it
  // returns to /home/sanca.
  function goBack() {
    const previous = backStack.pop();
    backButton.disabled = backStack.length === 0;
    if (previous) load(previous, false);
  }

  // Send one request and wait for its answer.
  function request(op, fields) {
    return new Promise((resolve, reject) => {
      if (!ws || ws.readyState !== WebSocket.OPEN) {
        reject(new Error('Not connected.'));
        return;
      }
      const id = nextId++;
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, op, ...fields }));
    });
  }

  // Like request, but never throws: the result has the same shape api() gives
  // (ok, data), so the dialogs and errorText() work with it unchanged.
  async function attempt(op, fields) {
    try {
      const reply = await request(op, fields);
      if (reply.ok) return { ok: true, data: reply };
      return { ok: false, status: 0, data: { error: reply.error || 'The request failed.' } };
    } catch (err) {
      return { ok: false, status: 0, data: { error: err.message } };
    }
  }

  // Shows a folder. record is false when going Back, which must not add to the
  // history it is walking through.
  async function load(target, record = true) {
    // "/etc/" and "/etc" are the same folder.
    const wanted = target.trim().replace(/\/+$/, '') || '/';
    const result = await attempt('list', { path: wanted });
    if (disposed) return;
    if (!result.ok) {
      message.textContent = errorText(result);
      return;
    }
    if (record && dir !== null && dir !== wanted) backStack.push(dir); // reloading the same folder is not a move
    if (dir !== wanted) {
      filterInput.value = ''; // a filter belongs to the folder it was typed in
      filterText = '';
    }
    dir = wanted;
    backButton.disabled = backStack.length === 0;
    drawCrumbs();
    entries = result.data.entries || [];
    selected.clear(); // the listing may have changed under the ticks
    baseMessage = result.data.truncated
      ? 'This folder has more entries than can be shown. Showing the first ' + entries.length + '.'
      : (readonly ? 'Read-only: you can browse and download files here, but not change them.' : '');
    message.textContent = baseMessage;
    draw();
  }

  // What the listing shows now: the hidden-file switch and the filter applied.
  function visibleEntries() {
    const needle = filterText.trim().toLowerCase();
    return entries.filter((entry) =>
      (showHidden || !entry.name.startsWith('.')) && (!needle || entry.name.toLowerCase().includes(needle)));
  }

  // Folders stay first whatever is sorted, like in a file manager. Folder sizes
  // are not real sizes (a folder entry is 4 KB on disk), so folders are ordered
  // by name when sorting by size.
  function sortedEntries(list) {
    const sign = sortAscending ? 1 : -1;
    const byName = (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true });
    return [...list].sort((a, b) => {
      if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1;
      if (sortKey === 'size' && !a.is_dir) return sign * (a.size - b.size) || byName(a, b);
      if (sortKey === 'date') return sign * (new Date(a.mod_time) - new Date(b.mod_time)) || byName(a, b);
      return sign * byName(a, b);
    });
  }

  function selectedEntries() {
    return entries.filter((entry) => selected.has(entry.name));
  }

  function draw() {
    const visible = visibleEntries();
    // What is ticked is always on screen: an item that a filter hides is not
    // something to delete by accident.
    const shown = new Set(visible.map((entry) => entry.name));
    for (const name of [...selected]) if (!shown.has(name)) selected.delete(name);
    updateSelection();

    const hiddenCount = showHidden ? 0 : entries.filter((entry) => entry.name.startsWith('.')).length;
    const parts = [];
    if (filterText.trim()) parts.push('Showing ' + visible.length + ' of ' + entries.length + ' in this folder');
    if (hiddenCount > 0) parts.push(count(hiddenCount, 'hidden item', 'hidden items') + ' not shown');
    summary.textContent = parts.join(' · ');

    if (visible.length === 0) {
      listing.replaceChildren(h('div', { class: 'empty small' }, entries.length === 0 ? 'This folder is empty.'
        : (filterText.trim() ? 'Nothing here matches the filter.' : 'Only hidden files are here. Turn on "Hidden files" to see them.')));
      return;
    }

    const sorted = sortedEntries(visible);
    const heads = [];
    if (!readonly) {
      const all = h('input', { type: 'checkbox', 'aria-label': 'Select all' });
      all.checked = sorted.every((entry) => selected.has(entry.name));
      all.indeterminate = !all.checked && selected.size > 0;
      all.addEventListener('change', () => {
        if (all.checked) for (const entry of sorted) selected.add(entry.name);
        else selected.clear();
        draw();
      });
      heads.push(h('th', { class: 'col-check' }, all));
    }
    heads.push(
      sortHeader('Name', 'name'),
      sortHeader('Size', 'size'),
      sortHeader('Modified', 'date'),
      h('th', {}, 'Mode'),
      h('th', { class: 'col-act' }, 'Action'));
    listing.replaceChildren(h('table', {},
      h('thead', {}, h('tr', {}, heads)),
      h('tbody', {}, sorted.map(row))));
  }

  // A column title you can click: the first click sorts by it, the next reverses.
  function sortHeader(label, key) {
    const active = sortKey === key;
    const arrow = active ? (sortAscending ? ' ▲' : ' ▼') : '';
    const sortButton = button(label + arrow, 'th-sort', () => {
      if (sortKey === key) sortAscending = !sortAscending;
      else { sortKey = key; sortAscending = true; }
      draw();
    });
    return h('th', { 'aria-sort': active ? (sortAscending ? 'ascending' : 'descending') : null }, sortButton);
  }

  function updateSelection() {
    selectionBar.hidden = readonly || selected.size === 0;
    selectionText.textContent = count(selected.size, 'item', 'items') + ' selected';
    // Keep the "select all" box in the header in step with the ticks in the rows.
    const all = listing.querySelector('thead input[type="checkbox"]');
    if (all) {
      all.checked = selected.size > 0 && selected.size === visibleEntries().length;
      all.indeterminate = selected.size > 0 && !all.checked;
    }
  }

  function row(entry) {
    // Names come from the host's disk, so like everything else they are shown
    // as text (D-19). A folder is a button that opens it.
    const path = joinPath(dir, entry.name);
    const name = entry.is_dir
      ? button(entry.name + '/', 'link-button name', () => load(path))
      : h('span', { class: 'name' }, entry.name);
    const nameCell = h('td', {}, name, entry.is_link ? h('span', { class: 'tag' }, 'link') : null);

    const actions = [];
    // Anyone who can browse can download a file, read-only or not. It is a plain
    // link: the browser's own download manager shows progress and saves the file,
    // and the server streams it from the host (protocol.md §1).
    // The actions are pictures only; the words are in the tooltips.
    // A folder is sent as a zip archive, built as it is sent (protocol.md §4).
    const downloadLabel = entry.is_dir ? 'Download as zip' : 'Download';
    actions.push(h('a', {
      class: 'icon-button',
      href: '/api/hosts/' + host.id + '/download?path=' + encodeURIComponent(path) +
        (account() ? '&run_as=' + encodeURIComponent(account()) : ''), // read as the account on show (D-73)
      download: '',
      title: downloadLabel,
      'aria-label': downloadLabel,
    }, icon(ICON_DOWNLOAD)));
    actions.push(iconOnly('Copy path', ICON_COPY_PATH, () => copyPathToClipboard(path)));
    if (!readonly) {
      actions.push(
        iconOnly('Rename', ICON_RENAME, () => startRename(entry, nameCell)),
        iconOnly('Delete', ICON_DELETE, () => deleteDialog([entry]), 'danger-text'));
    }
    // Everything else lives in a small menu, so a row does not become a wall of
    // pictures. Properties is a read, so a read-only session has it too.
    const more = iconOnly('More', ICON_MORE, () => showRowMenu(more, entry), 'row-more');
    actions.push(h('span', { class: 'menu-anchor' }, more));

    const cells = [];
    if (!readonly) {
      const tick = h('input', { type: 'checkbox', 'aria-label': 'Select ' + entry.name, checked: selected.has(entry.name) ? '' : null });
      tick.addEventListener('change', () => {
        if (tick.checked) selected.add(entry.name);
        else selected.delete(entry.name);
        tick.closest('tr').classList.toggle('selected', tick.checked);
        updateSelection();
      });
      cells.push(h('td', { class: 'col-check' }, tick));
    }
    cells.push(
      nameCell,
      h('td', { class: 'num sub' }, entry.is_dir ? '' : formatBytes(entry.size)),
      h('td', { class: 'sub', title: new Date(entry.mod_time).toLocaleString() }, relativeTime(entry.mod_time)),
      h('td', { class: 'mono sub' }, entry.mode),
      h('td', { class: 'col-act' }, actions));
    const tr = h('tr', {
      class: selected.has(entry.name) ? 'static selected' : 'static',
      draggable: readonly ? null : 'true',
    }, cells);
    if (!readonly) {
      // Dragging a ticked row takes everything that is ticked with it.
      tr.addEventListener('dragstart', (event) => {
        dragItems = selected.has(entry.name) ? selectedEntries() : [entry];
        event.dataTransfer.effectAllowed = 'move';
        event.dataTransfer.setData('text/plain', dragItems.map((item) => item.name).join('\n'));
      });
      tr.addEventListener('dragend', () => { dragItems = null; });
      if (entry.is_dir) makeDropTarget(tr, path);
    }
    return tr;
  }

  // Something rows can be dropped on to move them there: a folder row, or a
  // folder of the path above the list.
  function makeDropTarget(el, dest) {
    const droppable = () => dragItems !== null && !dragItems.some((item) => joinPath(dir, item.name) === dest);
    el.addEventListener('dragover', (event) => {
      if (!droppable()) return;
      event.preventDefault(); // this is what says "you may drop here"
      event.dataTransfer.dropEffect = 'move';
      el.classList.add('drop-target');
    });
    el.addEventListener('dragleave', () => el.classList.remove('drop-target'));
    el.addEventListener('drop', (event) => {
      if (!droppable()) return;
      event.preventDefault();
      el.classList.remove('drop-target');
      const items = dragItems;
      dragItems = null;
      const problem = moveProblem(dest, items);
      if (problem) {
        message.textContent = problem;
        return;
      }
      runBatch(items, 'Moved', (entry) => attempt('rename', { from: joinPath(dir, entry.name), to: joinPath(dest, entry.name) }));
    });
  }

  // Why items cannot be moved into dest, or null when they can.
  function moveProblem(dest, items) {
    if (dest === dir) return 'These items are already in that folder.';
    const inside = items.find((entry) => entry.is_dir &&
      (dest === joinPath(dir, entry.name) || dest.startsWith(joinPath(dir, entry.name) + '/')));
    return inside ? 'Cannot move "' + inside.name + '" into itself.' : null;
  }

  // The "more" menu of one row.
  function showRowMenu(anchor, entry) {
    if (openMenu && openMenu.owner === anchor) { // a second click closes it
      closeMenu();
      return;
    }
    closeMenu();
    const item = (label, run) => button(label, 'menu-item', () => { closeMenu(); run(); });
    const items = [];
    // A text file opens in the editor: to change it, or only to look, in a
    // read-only session. A folder has nothing to open here.
    if (!entry.is_dir) items.push(item(readonly ? 'View' : 'Edit', () => editorDialog(entry)));
    items.push(item('Properties', () => propertiesDialog(entry)));
    if (!readonly) {
      items.push(
        item('Move to…', () => transferDialog('move', [entry])),
        item('Copy to…', () => transferDialog('copy', [entry])),
        item('Permissions…', () => permissionsDialog(entry)));
    }
    // Only for people who may upload (it creates an upload on the server). A
    // folder is sent as a whole.
    if (me && me.can_upload) items.push(item('Send to hosts…', () => sendToHosts([entry])));
    const menu = h('div', { class: 'menu menu-right', role: 'menu' }, items);
    anchor.parentElement.append(menu);
    openMenu = { el: menu, owner: anchor };
  }

  // Puts a path on the clipboard, to paste into Send file or a shell.
  // navigator.clipboard only exists on https and on localhost, and the dashboard
  // may well be opened over plain http on a trusted network, so there is a
  // fallback that goes through a hidden text box.
  async function copyPathToClipboard(path) {
    let copied = false;
    try {
      await navigator.clipboard.writeText(path);
      copied = true;
    } catch (err) {
      const area = h('textarea', { class: 'clipboard-helper', readonly: '', 'aria-hidden': 'true' });
      area.value = path;
      document.body.append(area);
      area.select();
      try { copied = document.execCommand('copy'); } catch (e) { /* stays false */ }
      area.remove();
    }
    flash(copied ? 'Copied ' + path : 'Could not copy. The path is ' + path);
  }

  // A short note on the message line that goes away by itself.
  let flashTimer = null;
  function flash(text) {
    message.textContent = text;
    clearTimeout(flashTimer);
    flashTimer = setTimeout(() => { message.textContent = baseMessage; }, 4000);
  }

  // Upload to this host, in two steps (D-03): the file goes to the server once,
  // then the host is told to fetch it. The host answers when the file is in
  // place, and until then this waits and shows where it is.
  function uploadDialog() {
    const file = h('input', { class: 'input', type: 'file', name: 'file', multiple: '', required: '' });
    const mode = h('input', {
      class: 'input', name: 'mode', value: '0644', required: '', autocomplete: 'off', pattern: '0?[0-7]{3}',
    });
    const status = h('div', { class: 'sub' });
    openDialog({
      title: 'Upload files',
      fields: [
        h('p', { class: 'sub' }, 'Pick one or more files. They go to the server first, then ' + host.name + ' fetches them into ' +
          dir + ', one after another. If a file with the same name is already there, both are kept: the new one is saved as "name (1)".'),
        field('Files', file),
        field('Mode for all of them (0644 for a normal file, 0755 for a program)', mode),
        status,
      ],
      submitLabel: 'Upload',
      onSubmit: async () => {
        const chosen = [...file.files];
        if (chosen.length === 0) return 'Choose at least one file.';
        // Everything that can be done is done, so a failure in the middle is
        // reported in the message line and the dialog closes: asking again would
        // upload the files that worked a second time.
        await uploadMany(chosen, mode.value.trim(), (text) => { status.textContent = text; });
        return null;
      },
    });
  }

  // Uploads files into the folder on show, one after another, then shows the
  // result on the message line: how many worked, and which did not and why.
  async function uploadMany(files, mode, setStatus) {
    const problems = [];
    for (let i = 0; i < files.length; i++) {
      const prefix = files.length > 1 ? '(' + (i + 1) + ' of ' + files.length + ') ' + files[i].name + ': ' : '';
      const problem = await uploadToHost(files[i], mode, (text) => setStatus(prefix + text));
      if (disposed) return;
      if (problem) problems.push(files[i].name + ': ' + problem);
    }
    await load(dir);
    if (disposed) return;
    message.textContent = problems.length === 0
      ? 'Uploaded ' + count(files.length, 'file', 'files') + '.'
      : 'Uploaded ' + (files.length - problems.length) + ' of ' + files.length + '. Failed: ' + problems.join('; ');
  }

  // Puts one file in the current folder of this host. Returns the problem as text,
  // or null when the file is in place. setStatus shows where it is.
  async function uploadToHost(chosen, mode, setStatus) {
    setStatus('Uploading to the server… 0%');
    const stored = await uploadFile(chosen, (fraction) => {
      setStatus('Uploading to the server… ' + Math.round(fraction * 100) + '%');
    });
    if (!stored.ok) return errorText(stored);

    // The agent replaces whatever is at the destination (D-33), so the name is
    // made free here first, by asking the host.
    const saveAs = await freeName(dir, chosen.name, false);
    setStatus(host.name + ' is fetching the file' + (saveAs === chosen.name ? '…' : ' as "' + saveAs + '"…'));
    const created = await api('POST', '/api/transfers', {
      file_id: stored.data.id,
      agent_ids: [host.id],
      dest_path: joinPath(dir, saveAs),
      mode,
      // Saved as the account on show, so the file belongs to it (D-73).
      ...(account() ? { run_as: account() } : {}),
    });
    if (!created.ok) return errorText(created);

    // The host reports when the file is in place, or why it could not be.
    for (let i = 0; i < 900; i++) { // about 15 minutes
      const state = await api('GET', '/api/transfers/' + created.data.id);
      if (!state.ok) return errorText(state);
      const result = state.data.hosts[0];
      if (result.status === 'ok') return null;
      if (result.status === 'error') return 'The host could not save the file: ' + result.error;
      if (disposed) return null;
      if (i === 15) {
        // A host answers within moments unless it is busy with a big file, or
        // its agent is older than file transfers and ignores the request.
        setStatus(host.name + ' has not answered yet. If its agent was started before file ' +
          'transfers existed (the host page shows the agent version, 0.2.0 or newer is needed), ' +
          'it never will: update and restart the agent.');
      }
      await sleep(1000);
    }
    return 'The host is still working on it. Refresh the folder in a while to see the file.';
  }

  // Files dropped from the computer onto the page go into the folder on show,
  // one after another, with the usual mode for a plain file. For another mode,
  // use the Upload button.
  function uploadDropped(files) {
    return uploadMany(files, '0644', (text) => { message.textContent = text; });
  }

  // "Send to hosts": what is picked (files, folders, or both) is copied from this
  // host to the server one item at a time, each becoming an upload (a folder
  // arrives zipped), then the Send dialog opens with them already chosen.
  async function sendToHosts(items) {
    if (items.length === 0) return;
    const staged = [];
    const problems = [];
    for (let i = 0; i < items.length; i++) {
      const prefix = items.length > 1 ? '(' + (i + 1) + ' of ' + items.length + ') ' : '';
      message.textContent = prefix + 'Copying "' + items[i].name + '" from ' + host.name + ' to the server…';
      const result = await api('POST', '/api/hosts/' + host.id + '/pull', {
        path: joinPath(dir, items[i].name),
        ...(account() ? { run_as: account() } : {}), // read as the account on show (D-73)
      });
      if (disposed) return;
      if (result.ok) {
        staged.push({ id: result.data.id, name: result.data.name, size: result.data.size, archive: result.data.archive, from: host.name });
      } else {
        problems.push(items[i].name + ': ' + errorText(result));
      }
    }
    message.textContent = baseMessage;
    if (staged.length === 0) {
      messageDialog('Could not copy to the server', problems.join('; '));
      return;
    }
    if (problems.length > 0) {
      message.textContent = 'Could not copy ' + problems.join('; ') + '. The rest is ready to send.';
    }
    sendFileDialog(staged);
  }

  // The editor: the text of a small file in a big box. Saving writes it back, but
  // only if the file is still the version that was opened (protocol.md §4), so a
  // change made on the host meanwhile is never thrown away by accident.
  function editorDialog(entry) {
    const path = joinPath(dir, entry.name);
    const box = h('textarea', {
      class: 'editor', spellcheck: 'false', autocomplete: 'off', wrap: 'off', disabled: '',
      'aria-label': 'Contents of ' + entry.name,
    });
    box.value = 'Loading…';
    if (readonly) box.setAttribute('readonly', '');
    let version = null;     // null until the file has been read: nothing can be saved before
    let original = box.value; // what the box held when it was opened, to tell if it changed
    let crlf = false;       // the file used Windows line ends: a text box hides them, so put them back on save
    const info = h('div', { class: 'sub' }, path);

    openDialog({
      title: (readonly ? 'View ' : 'Edit ') + entry.name,
      wide: true,
      fields: [info, box],
      submitLabel: readonly ? 'Close' : 'Save',
      cancelLabel: readonly ? null : 'Cancel',
      canClose: () => readonly || box.value === original || confirm('Close without saving your changes?'),
      onSubmit: async () => {
        if (readonly) return null;
        if (version === null) return 'The file has not been loaded.';
        if (box.value === original) return null; // nothing to save
        const text = crlf ? box.value.replace(/\r?\n/g, '\r\n') : box.value;
        const result = await attempt('write', { path, content: text, version });
        if (!result.ok) return errorText(result);
        await load(dir);
        return null;
      },
    });

    attempt('read', { path }).then((result) => {
      if (disposed) return;
      if (!result.ok) {
        box.value = '';
        info.textContent = path + ' — ' + errorText(result);
        info.classList.add('danger');
        return;
      }
      const text = result.data.text || '';
      crlf = text.includes('\r\n');
      version = result.data.version;
      box.value = text; // a text box turns CRLF into LF by itself
      original = box.value;
      box.disabled = false;
      box.focus();
    });
  }

  function newFolderDialog() {
    const name = h('input', { class: 'input', name: 'name', required: '', autocomplete: 'off' });
    openDialog({
      title: 'New folder',
      fields: [field('Name', name)],
      submitLabel: 'Create',
      onSubmit: async () => {
        const newName = name.value.trim();
        if (!newName || newName.includes('/')) return 'A name cannot be empty or contain "/".';
        const result = await attempt('mkdir', { path: joinPath(dir, newName) });
        if (!result.ok) return errorText(result);
        load(dir);
        return null;
      },
    });
  }

  // Rename in the row itself: the name becomes a text box. For a file the name
  // is selected without its extension, so typing a new name keeps ".txt", like
  // in a desktop file manager. Enter renames, Escape or clicking away cancels.
  function startRename(entry, nameCell) {
    const input = h('input', {
      class: 'input input-inline', value: entry.name, spellcheck: 'false', autocomplete: 'off', 'aria-label': 'New name',
    });
    // Cancelling puts the old name back into this one cell. It does not redraw the
    // table: a click on another button that caused the blur must still land on it.
    const original = [...nameCell.childNodes];
    const restore = () => nameCell.replaceChildren(...original);
    nameCell.replaceChildren(input);
    input.focus();
    const dot = entry.is_dir ? -1 : entry.name.lastIndexOf('.');
    input.setSelectionRange(0, dot > 0 ? dot : entry.name.length); // ".bashrc" has no extension: dot is 0

    let finished = false;
    const finish = async (commit) => {
      if (finished) return; // Enter, then the blur that redrawing the row causes
      finished = true;
      const newName = input.value.trim();
      if (!commit || newName === entry.name) {
        restore();
        return;
      }
      if (!newName || newName.includes('/')) {
        restore();
        message.textContent = 'A name cannot be empty or contain "/".';
        return;
      }
      const result = await attempt('rename', { from: joinPath(dir, entry.name), to: joinPath(dir, newName) });
      if (disposed) return;
      if (!result.ok) {
        restore();
        message.textContent = 'Could not rename "' + entry.name + '": ' + errorText(result);
        return;
      }
      await load(dir);
    };
    input.addEventListener('keydown', (event) => {
      if (event.key === 'Enter') {
        event.preventDefault();
        finish(true);
      } else if (event.key === 'Escape') {
        finish(false);
      }
    });
    input.addEventListener('blur', () => finish(false));
  }

  // Runs one request per item, one after another. Every item is its own request,
  // so the host reports (and the server audits) each one separately. Whatever
  // fails is listed in the message line, and the rest still happens.
  async function runBatch(items, verb, perform) {
    const failures = [];
    for (const entry of items) {
      const result = await perform(entry);
      if (!result.ok) failures.push(entry.name + ': ' + errorText(result));
    }
    selected.clear();
    await load(dir);
    if (disposed) return;
    message.textContent = failures.length === 0
      ? verb + ' ' + count(items.length, 'item', 'items') + '.'
      : verb + ' ' + (items.length - failures.length) + ' of ' + items.length + '. Failed: ' + failures.join('; ');
  }

  function deleteDialog(items) {
    if (items.length === 0) return;
    const names = items.slice(0, 5).map((entry) => '"' + entry.name + '"').join(', ') +
      (items.length > 5 ? ' and ' + (items.length - 5) + ' more' : '');
    const hasFolder = items.some((entry) => entry.is_dir);
    confirmDialog({
      title: items.length === 1 ? (items[0].is_dir ? 'Delete folder' : 'Delete file') : 'Delete ' + items.length + ' items',
      message: 'Delete ' + names + (hasFolder ? ', and everything inside any folder,' : '') +
        ' from ' + host.name + '? This cannot be undone.',
      confirmLabel: 'Delete',
      onConfirm: async () => {
        await runBatch(items, 'Deleted', (entry) =>
          attempt('delete', { path: joinPath(dir, entry.name), recursive: entry.is_dir }));
        return { ok: true };
      },
    });
  }

  // The first name that is not taken in a folder: "report.pdf", then
  // "report (1).pdf", "report (2).pdf"... It asks the host with `stat`, so it is
  // right even in a folder too big to list completely. Another name that
  // appears in the meantime is still possible, and the agent refuses a move or
  // a copy onto it (a copy never overwrites).
  async function freeName(folder, name, isDir) {
    const taken = async (candidate) => (await attempt('stat', { path: joinPath(folder, candidate) })).ok;
    if (!(await taken(name))) return name;
    const dot = isDir ? -1 : name.lastIndexOf('.');
    const stem = dot > 0 ? name.slice(0, dot) : name;
    const ext = dot > 0 ? name.slice(dot) : '';
    for (let n = 1; n < 1000; n++) {
      const candidate = stem + ' (' + n + ')' + ext;
      if (!(await taken(candidate))) return candidate;
    }
    return name; // not reachable in practice: the host then refuses, and says so
  }

  // A small folder browser for the Move and Copy dialogs: the folder you are in,
  // the folders inside it to step into, and Up. path() is where it stands now.
  function folderPicker(start) {
    let current = start;
    const where = h('div', { class: 'picker-path mono' });
    const list = h('div', { class: 'picker-list' });
    const up = button('Up', 'btn btn-small', () => go(current.slice(0, current.lastIndexOf('/')) || '/'));
    const el = h('div', { class: 'picker' }, h('div', { class: 'picker-bar' }, up, where), list);

    async function go(target) {
      list.replaceChildren(h('div', { class: 'menu-note sub' }, 'Loading…'));
      const result = await attempt('list', { path: target });
      if (!result.ok) {
        list.replaceChildren(h('div', { class: 'menu-note danger' }, errorText(result)));
        return; // stay where we were
      }
      current = target;
      where.textContent = current;
      up.disabled = current === '/';
      const folders = (result.data.entries || []).filter((entry) => entry.is_dir)
        .sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
      list.replaceChildren(...(folders.length === 0
        ? [h('div', { class: 'menu-note sub' }, 'No folders here')]
        : folders.map((entry) => button(entry.name + '/', 'menu-item', () => go(joinPath(current, entry.name))))));
    }
    go(start);
    return { el, path: () => current };
  }

  // Move or copy items to a folder picked in the dialog. A move is the `rename`
  // operation with a new folder, so the host refuses to replace anything. A copy
  // gets a free name in the destination, so copying into the same folder gives
  // "name (1)" like a desktop file manager.
  function transferDialog(kind, items) {
    if (items.length === 0) return;
    const moving = kind === 'move';
    const picker = folderPicker(dir);
    const what = items.length === 1 ? '"' + items[0].name + '"' : count(items.length, 'item', 'items');
    openDialog({
      title: (moving ? 'Move ' : 'Copy ') + what,
      fields: [h('p', { class: 'sub' }, 'Pick the destination folder on ' + host.name + '.'), picker.el],
      submitLabel: moving ? 'Move here' : 'Copy here',
      onSubmit: async () => {
        const dest = picker.path();
        if (moving) {
          const problem = moveProblem(dest, items);
          if (problem) return problem;
        }
        await runBatch(items, moving ? 'Moved' : 'Copied', async (entry) => {
          const from = joinPath(dir, entry.name);
          if (moving) return attempt('rename', { from, to: joinPath(dest, entry.name) });
          return attempt('copy', { from, to: joinPath(dest, await freeName(dest, entry.name, entry.is_dir)) });
        });
        return null;
      },
    });
  }

  // What the host knows about one item. A folder's size is added up on the host,
  // which can take a moment, so the window opens at once and fills in.
  function propertiesDialog(entry) {
    const path = joinPath(dir, entry.name);
    const facts = h('dl', { class: 'facts' });
    const show = (rows) => facts.replaceChildren(...rows.flatMap(([label, value]) => [h('dt', {}, label), h('dd', {}, value)]));
    show([['Path', h('span', { class: 'mono' }, path)], ['Details', entry.is_dir ? 'Counting what is inside…' : 'Loading…']]);
    openDialog({ title: 'Properties', fields: [facts], submitLabel: 'Close', cancelLabel: null, onSubmit: async () => null });

    attempt('props', { path }).then((result) => {
      if (disposed) return;
      if (!result.ok) {
        show([['Path', h('span', { class: 'mono' }, path)], ['Error', errorText(result)]]);
        return;
      }
      const p = result.data.props;
      let type = p.is_dir ? 'Folder' : 'File';
      if (p.is_link) type = 'Link' + (p.link_target ? ' to ' + p.link_target : '');
      let size = formatBytes(p.size) + ' (' + p.size.toLocaleString() + ' bytes)';
      if (p.is_dir) {
        size += ' · ' + count(p.files || 0, 'file', 'files') + ', ' + count(p.dirs || 0, 'folder', 'folders');
        if (p.truncated) size = 'At least ' + size + '. This folder is too big to count completely.';
      }
      const rows = [
        ['Name', p.name],
        ['Path', h('span', { class: 'mono' }, path)],
        ['Type', type],
        ['Size', size],
        ['Permissions', h('span', { class: 'mono' }, p.mode + ' (' + p.perm + ')')],
      ];
      if (p.owner || p.group) rows.push(['Owner', (p.owner || '?') + ':' + (p.group || '?')]);
      rows.push(['Modified', new Date(p.mod_time).toLocaleString()]);
      show(rows);
    });
  }

  // chmod: nine boxes and the octal number, kept in step. Only the nine rwx bits:
  // setuid, setgid and sticky cannot be set from here (protocol.md §4).
  function permissionsDialog(entry) {
    // "-rwxr-x--x" or "drwxr-xr-x": the last nine characters are the bits.
    let bits = 0;
    entry.mode.slice(-9).split('').forEach((c, i) => { if (c !== '-') bits |= 1 << (8 - i); });

    const octal = h('input', { class: 'input mono', name: 'mode', required: '', autocomplete: 'off', pattern: '0?[0-7]{3}' });
    const boxes = [];
    const rows = ['Owner', 'Group', 'Others'].map((who, r) =>
      h('tr', {}, h('td', {}, who), ['Read', 'Write', 'Execute'].map((what, c) => {
        const bit = 1 << (8 - (r * 3 + c));
        const box = h('input', { type: 'checkbox', 'aria-label': who + ' ' + what.toLowerCase() });
        box.dataset.bit = String(bit);
        box.checked = (bits & bit) !== 0;
        boxes.push(box);
        box.addEventListener('change', () => { octal.value = fromBoxes(); });
        return h('td', {}, h('label', { class: 'toggle' }, box, what));
      })));
    function fromBoxes() {
      const value = boxes.reduce((sum, box) => sum | (box.checked ? Number(box.dataset.bit) : 0), 0);
      return '0' + value.toString(8).padStart(3, '0');
    }
    octal.value = fromBoxes();
    octal.addEventListener('input', () => {
      if (!/^0?[0-7]{3}$/.test(octal.value.trim())) return; // half typed: leave the boxes alone
      const value = parseInt(octal.value.trim(), 8);
      for (const box of boxes) box.checked = (value & Number(box.dataset.bit)) !== 0;
    });

    openDialog({
      title: 'Permissions of "' + entry.name + '"',
      fields: [
        h('table', { class: 'perm-grid' }, h('tbody', {}, rows)),
        field('Mode (octal)', octal),
        h('p', { class: 'sub' }, 'This changes only this ' + (entry.is_dir ? 'folder, not what is inside it' : 'file') + '.'),
      ],
      submitLabel: 'Apply',
      onSubmit: async () => {
        const mode = octal.value.trim();
        if (!/^0?[0-7]{3}$/.test(mode)) return 'The mode is three octal digits, like 0644 or 0755.';
        const result = await attempt('chmod', { path: joinPath(dir, entry.name), mode });
        if (!result.ok) return errorText(result);
        await load(dir);
        return null;
      },
    });
  }

  async function connect() {
    reconnect.hidden = true;
    message.textContent = 'Connecting…';
    const who = account();
    const params = who ? { run_as: who } : {};
    const result = await api('POST', '/api/hosts/' + host.id + '/sessions', { kind: 'files', params });
    if (disposed) return;
    if (!result.ok) {
      message.textContent = errorText(result);
      reconnect.hidden = false;
      return;
    }
    readonly = Boolean(result.data.readonly);
    newFolder.hidden = readonly;
    uploadButton.hidden = readonly;

    ws = openSocket(result.data.id);
    ws.onmessage = (event) => {
      if (typeof event.data !== 'string') return;
      let reply;
      try { reply = JSON.parse(event.data); } catch (err) { return; }
      const waiting = pending.get(reply.id);
      if (!waiting) return;
      pending.delete(reply.id);
      waiting.resolve(reply);
    };
    ws.onopen = async () => {
      message.textContent = '';
      if (dir === null) {
        // First time: start in the agent's home folder.
        const home = await attempt('home');
        await load(home.ok && home.data.path ? home.data.path : '/');
        // An app account's home is often missing (/nonexistent): then start at the root.
        if (dir === null) await load('/');
      } else {
        await load(dir, false); // after a reconnect: same folder, not a step in the history
      }
    };
    ws.onclose = () => {
      if (disposed) return;
      for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
      pending.clear();
      message.textContent = 'Not connected.';
      reconnect.hidden = false;
    };
  }
  reconnect.addEventListener('click', connect);
  // Choosing another account ends this session and starts a new one for it, in that
  // account's home. Nothing of the old listing stays: it is what another account saw.
  accountChanged = () => {
    if (ws) {
      ws.onclose = null;
      ws.close(1000);
      ws = null;
    }
    for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
    pending.clear();
    dir = null;
    backStack.length = 0;
    backButton.disabled = true;
    entries = [];
    selected.clear();
    filterInput.value = '';
    filterText = '';
    crumbs.replaceChildren();
    listing.replaceChildren();
    summary.textContent = '';
    connect();
  };

  pageSession = {
    dispose() {
      disposed = true;
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
      for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
      pending.clear();
      if (ws) ws.close(1000);
    },
  };
  connect();
}

// ------------------------------------------------------------ Docker page

function dockerHref(hostId) {
  return hostLink(hostId) + '/docker';
}

// The Docker tab exists only where it can work (M12, D-70): the host is online, the
// agent's heartbeat says it found a Docker Engine (`ok`) or found one it may not use
// (`no_access`, and then the page says how to fix that), and this person may open a
// shell (the Docker socket is root, so the server asks for the same role). A
// Windows host has none, and an agent older than 0.12.0 sends no `docker` at all.
function hasDocker(host) {
  const state = host.heartbeat && host.heartbeat.docker;
  return Boolean(host.online && host.can_shell && !isWindows(host) && (state === 'ok' || state === 'no_access'));
}

function renderDockerPage(host) {
  document.title = host.name + ' · headnode';
  const state = host.heartbeat && host.heartbeat.docker;
  // The account the host's pages act as (D-75): Docker runs as it too, so `docker compose`
  // reads the stack's files as the account that owns them. Only where Docker is in use.
  const picker = !isWindows(host) && host.online && host.can_shell && state === 'ok' ? accountPicker(host) : null;
  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'docker', picker),
  ];
  if (isWindows(host)) {
    page.push(h('div', { class: 'notice' }, 'Docker is only supported on Linux hosts.'));
  } else if (!host.online) {
    page.push(h('div', { class: 'notice' },
      'Host offline. Make sure the headnode-agent service is running on this host, then reload this page.'));
  } else if (!host.can_shell) {
    page.push(h('div', { class: 'notice' },
      'Using Docker needs the same permission as a terminal (an operator of this host\'s group, or an administrator): ' +
      'the Docker socket is root on the host.'));
  } else if (state === 'no_access') {
    page.push(h('div', { class: 'notice' },
      'Docker is installed here, but the agent may not use it. Add the account the agent runs as (the User= line of its ' +
      'systemd unit) to the docker group, then restart the agent:'),
    h('pre', { class: 'docker-command' }, 'sudo usermod -aG docker <user>\nsudo systemctl restart headnode-agent'),
    h('p', { class: 'sub' }, 'Membership of the docker group is root on that machine: a container can mount the whole disk. ' +
      'On a host where you grant it, the agent is effectively root again. You decide that for each host.'));
  } else if (state !== 'ok') {
    page.push(h('div', { class: 'notice' },
      'The agent found no Docker Engine on this host (or its agent is older than 0.12.0). ' +
      'Install Docker and make sure it is running, then reload this page.'));
  } else {
    const box = h('div', { class: 'docker' });
    page.push(box);
    // Like the terminal and the file manager: built once, and never redrawn by the poll.
    queueMicrotask(() => mountDocker(host, box));
  }
  return page;
}

// "0.0.0.0:8080->80/tcp" becomes a published port. An unpublished "80/tcp" has no "->" and is
// skipped. The address can hold colons (":::8080" is "::" on port 8080), so the host port is
// the digits after the LAST colon before the arrow, which the greedy (.*) gives for free.
// Module level because the Exposure tab and the host graph both read the agent's `ports` strings.
function parsePublished(text) {
  const m = /^(.*):(\d+)->(\d+)\/(\w+)$/.exec(text);
  return m ? { addr: m[1], pub: m[2], priv: m[3], proto: m[4] } : null;
}

// 100.64.0.0/10 is the shared range Tailscale gives its machines: an address there is reached by
// the machines of that network, which is more than "this host" and less than "the network".
function inTailscaleRange(addr) {
  const m = /^100\.(\d{1,3})\.\d{1,3}\.\d{1,3}$/.exec(addr);
  return Boolean(m) && Number(m[1]) >= 64 && Number(m[1]) <= 127;
}

function reachOf(addr) {
  if (addr === '0.0.0.0' || addr === '::') return { kind: 'network', label: 'Network' };
  if (addr === '127.0.0.1' || addr === '::1') return { kind: 'host', label: 'Host only' };
  return { kind: 'only', label: 'Only ' + addr + (inTailscaleRange(addr) ? ' (Tailscale range)' : '') };
}

// The published ports of one container. Docker lists a port once per address family
// ("0.0.0.0:80" and ":::80"): the same port with the same reach is one entry, both addresses kept.
function mergePublished(portStrings) {
  const ports = [];
  for (const text of portStrings || []) {
    const p = parsePublished(text);
    if (!p) continue;
    const reach = reachOf(p.addr);
    const same = ports.find((q) => q.pub === p.pub && q.priv === p.priv && q.proto === p.proto && q.reach === reach.label);
    if (same) same.addrs.push(p.addr);
    else ports.push({ pub: p.pub, priv: p.priv, proto: p.proto, kind: reach.kind, reach: reach.label, addrs: [p.addr] });
  }
  return ports;
}

function splitRepoTag(tag) {
  const colon = tag.lastIndexOf(':');
  const slash = tag.lastIndexOf('/');
  if (colon > slash) return { repo: tag.slice(0, colon), tag: tag.slice(colon + 1) };
  return { repo: tag, tag: 'latest' };
}

// A name match on purpose (the page says so): the image is all the agent knows about what runs inside.
const DB_IMAGE = /postgres|mysql|mariadb|redis|mongo|memcached/i;

// One entry per container, and the findings of the fixed rules. Pure: it only reads what it is given.
// At module level because the Exposure tab and the hover card of a container in the host graph
// (D-103) must say the same thing, and a second copy of the rules would drift.
function buildExposure(containers, networks) {
  const netsOf = new Map(); // container name -> the networks it is a member of
  for (const net of networks) {
    for (const m of net.containers || []) {
      if (!netsOf.has(m.name)) netsOf.set(m.name, []);
      netsOf.get(m.name).push(net);
    }
  }

  const items = containers.map((c) => {
    const ports = mergePublished(c.ports);
    const nets = netsOf.get(c.name) || [];
    // Same network means every port is reachable (D-96). A stopped member is left out; an empty
    // state is an agent older than 0.16.1, which is treated as running (D-97).
    const reaches = new Set();
    for (const net of nets) {
      for (const m of net.containers || []) {
        if (m.name !== c.name && (!m.state || m.state === 'running')) reaches.add(m.name);
      }
    }
    return {
      c, ports, nets,
      running: c.state === 'running',
      hostMode: c.network_mode === 'host', // empty from an agent older than 0.16.2: no such finding then
      reaches: [...reaches].sort(),
    };
  });

  // Fixed rules, each with one sentence of why (the name of the container is shown in front of it).
  const findings = [];
  for (const it of items) {
    const c = it.c;
    const open = it.ports.filter((p) => p.kind === 'network');
    if (open.length > 0 && DB_IMAGE.test(splitRepoTag(c.image).repo)) {
      findings.push({
        rule: 'Database published', container: c.name,
        text: 'runs ' + c.image + ', which looks like a database or cache, and publishes ' +
          open.map((p) => p.pub + '/' + p.proto).join(', ') + ' to the network: anyone who can reach this host can try to connect.',
      });
    }
    if (it.hostMode) {
      findings.push({
        rule: 'Host network', container: c.name,
        text: 'uses host networking, so it has no network of its own: every port it listens on is open on the host itself, and Docker lists no published ports for it.',
      });
    }
    if (it.running && it.nets.some((n) => n.name === 'bridge')) {
      findings.push({
        rule: 'Default bridge', container: c.name,
        text: 'runs on the default bridge network, where it shares one flat network with every other container there and cannot look them up by name: give it a network of its own.',
      });
    }
    for (const net of it.nets) {
      if (net.project && net.project !== c.project) {
        findings.push({
          rule: 'Other project', container: c.name,
          text: 'is on ' + net.name + ', a network of the project ' + net.project + (c.project ? ' while it belongs to ' + c.project : '') +
            ': it can reach every container of that project.',
        });
      }
    }
  }
  return { items, findings };
}

// ----- what a port is for (M18 Part 6, D-103)

// Ports with a usual use, one table (D-103). It is a guess by number and the page says so ("usually"):
// anything can listen on any port. `proto` '' means both. Ranges are [from, to].
const WELL_KNOWN_PORTS = [
  { proto: '', ports: [22, 22], name: 'ssh' },
  { proto: '', ports: [53, 53], name: 'dns' },
  { proto: 'udp', ports: [67, 67], name: 'dhcp' },
  { proto: 'tcp', ports: [80, 80], name: 'http' },
  { proto: 'tcp', ports: [443, 443], name: 'https' },
  { proto: 'tcp', ports: [2379, 2380], name: 'etcd' },
  { proto: 'tcp', ports: [3306, 3306], name: 'mysql' },
  { proto: 'tcp', ports: [5432, 5432], name: 'postgres' },
  { proto: 'tcp', ports: [6379, 6379], name: 'redis' },
  { proto: 'tcp', ports: [6443, 6443], name: 'Kubernetes API' },
  { proto: 'tcp', ports: [10250, 10250], name: 'kubelet' },
  { proto: 'tcp', ports: [27017, 27017], name: 'mongodb' },
  { proto: 'udp', ports: [8472, 8472], name: 'flannel VXLAN' },
  { proto: 'udp', ports: [41641, 41641], name: 'Tailscale' },
  { proto: 'udp', ports: [51820, 51820], name: 'WireGuard' },
];

// "usually ssh", or '' when the table has nothing for it. Always worded as a habit, never as a fact.
function portHint(proto, port) {
  const n = Number(port);
  const found = WELL_KNOWN_PORTS.find((w) => (w.proto === '' || w.proto === proto) && n >= w.ports[0] && n <= w.ports[1]);
  return found ? 'usually ' + found.name : '';
}

// The label an admin gave this port of this host, or ''. Absent for a host the person may not open a
// shell on (the server does not send it, like the listeners).
function portLabelOf(host, proto, port) {
  const found = (host.port_labels || []).find((l) => l.proto === proto && l.port === Number(port));
  return found ? found.label : '';
}

// What a stack button will run, for the dialogs. The agent gives the start of the
// command with the stack (`command`), built from the same labels it will use.
function stackCommand(stack, action, volumes) {
  const down = stack.command + ' down' + (volumes ? ' -v' : '');
  const up = stack.command + ' up -d';
  if (action === 'down') return down;
  if (action === 'up') return up;
  if (action === 'restart') return stack.command + ' restart';
  return down + ' && ' + up; // "recycle": down, then up again
}

// The Docker tab talks to the agent over one session WebSocket, like the file manager:
// a JSON request with an id, and an answer with the same id (protocol.md §4). Every
// answer carries the docker command that was done or tried, and the page shows it.
// Nothing here forces anything: when Docker refuses, its own words are shown.
function mountDocker(host, box) {
  let ws = null;
  let disposed = false;
  let loaded = false;
  let nextId = 1;
  const pending = new Map(); // request id -> { resolve, reject }
  const data = { stacks: [], containers: [], images: [], volumes: [], networks: [] };

  // View state: 4 tabs (Stacks are expandable rows inside Containers, like Docker Desktop).
  let activeTab = 'containers';
  let search = '';
  let runningOnly = false;
  const expandedStacks = new Set();
  let imagesUnused = false;
  let volumeType = 'all';      // all | named | anonymous
  let volumesUnused = false;
  let networksEmpty = false;   // show networks with no members (bridge, host, none, an unused _default)
  let linkHandled = false;     // the ?container= of the address has been used
  const sorts = {
    containers: { key: null, asc: true },
    images: { key: 'size', asc: false },
    volumes: { key: null, asc: true },
  };

  // Inline container detail view state.
  let selectedContainer = null;
  let detailTab = 'logs';      // logs | inspect | mounts
  let detailTail = 200;
  let detailLogFilter = '';
  let detailReqSeq = 0;
  let detailCache = { name: null, logs: null, inspect: null };

  let openMenu = null; // { el, owner }
  function closeMenu() {
    if (openMenu) {
      openMenu.el.remove();
      openMenu = null;
    }
  }
  const onDocClick = (event) => {
    if (openMenu && !openMenu.el.contains(event.target) && !event.target.closest('.docker-more')) closeMenu();
  };
  const onDocKey = (event) => {
    if (event.key === 'Escape') closeMenu();
  };
  document.addEventListener('click', onDocClick);
  document.addEventListener('keydown', onDocKey);

  const summary = h('div', { class: 'docker-summary sub' });
  const message = h('div', { class: 'docker-message' });
  const reconnect = h('button', { class: 'btn', type: 'button', hidden: '' }, 'Reconnect');
  const bar = h('div', { class: 'docker-bar' },
    iconButton('Refresh', ICON_REFRESH, () => {
      detailCache = { name: null, logs: null, inspect: null };
      reload();
    }),
    button('Prune…', 'btn', () => pruneDialog()),
    reconnect,
    summary);
  const tabsBar = h('div', { class: 'docker-tabs', role: 'tablist', hidden: '' });
  const searchInput = h('input', { class: 'input input-small docker-search', type: 'search', placeholder: 'Filter…' });
  const filterStatus = h('div', { class: 'docker-filter-status sub' });
  const filtersBar = h('div', { class: 'docker-filters', hidden: '' });
  const tableWrap = h('div');
  box.replaceChildren(bar, message, tabsBar, filtersBar, tableWrap);

  searchInput.addEventListener('input', () => {
    search = searchInput.value;
    renderContent();
  });

  function request(op, fields) {
    return new Promise((resolve, reject) => {
      if (!ws || ws.readyState !== WebSocket.OPEN) {
        reject(new Error('Not connected.'));
        return;
      }
      const id = nextId++;
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, op, ...fields }));
    });
  }

  // Never throws. The result has the shape api() gives, plus the whole answer in
  // data, so a refusal still has its `command`.
  async function attempt(op, fields) {
    try {
      const reply = await request(op, fields);
      return { ok: Boolean(reply.ok), status: 0, data: reply };
    } catch (err) {
      return { ok: false, status: 0, data: { error: err.message } };
    }
  }

  // Docker's own message, and the command that was tried.
  function failureText(result) {
    const command = result.data && result.data.command;
    return errorText(result) + (command ? '   (tried: ' + command + ')' : '');
  }

  // The line under the buttons: what just happened, with its command.
  function showMessage(text, command, bad, output) {
    message.className = 'docker-message' + (bad ? ' danger-text' : ' sub');
    message.replaceChildren(...[
      text,
      command ? h('code', { class: 'mono' }, ' ' + command) : null,
      output ? h('pre', { class: 'docker-pre' }, output) : null,
    ].filter((node) => node !== null));
  }

  // What every change does when Docker answered: a refusal stays in the dialog that
  // asked, so it can be read; success closes the dialog, says what ran, and reloads.
  function afterChange(result, doneText) {
    if (!result.ok) return failureText(result);
    showMessage(doneText || 'Done.', result.data.command, false, result.data.output);
    detailCache = { name: null, logs: null, inspect: null };
    reload();
    return null;
  }

  async function reload() {
    const ops = ['stacks', 'containers', 'images', 'volumes', 'networks'];
    const results = await Promise.all(ops.map((op) => attempt(op)));
    if (disposed) return;
    const failed = results.find((result) => !result.ok);
    if (failed) showMessage(failureText(failed), null, true);
    ops.forEach((op, i) => {
      if (results[i].ok) data[op] = results[i].data[op] || [];
    });
    if (results.some((result) => result.ok)) {
      loaded = true;
      renderAll();
      // Once, after the first load: a link from the host graph names the container to open.
      const wanted = location.hash.match(/[?&]container=([A-Za-z0-9_.%-]+)$/);
      if (wanted && !linkHandled) {
        linkHandled = true;
        const name = decodeURIComponent(wanted[1]);
        if (data.containers.some((c) => c.name === name)) openContainerDetail(name);
      }
    }
  }

  // ---- helpers

  const row = (className, ...cells) => h('tr', { class: className ? 'static ' + className : 'static' }, cells);
  const actions = (...nodes) => h('td', { class: 'col-act' }, h('div', { class: 'docker-actions' }, nodes));
  const list = (items) => (items && items.length > 0 ? items.join(', ') : '—');
  const shortId = (id) => (id || '').replace(/^sha256:/, '').slice(0, 12);
  const statusDot = (kind, title) => h('span', { class: 'docker-dot ' + kind, title: title || null });

  function imageParts(img) {
    if (!img.tags || img.tags.length === 0) {
      return { repo: '<none>', tag: '<none>', extra: 0, label: '<none> (' + shortId(img.id) + ')' };
    }
    const first = splitRepoTag(img.tags[0]);
    return { repo: first.repo, tag: first.tag, extra: img.tags.length - 1, label: img.tags.join(', ') };
  }

  async function copyText(text) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch (err) {
      const area = h('textarea', { class: 'clipboard-helper', readonly: '', 'aria-hidden': 'true' });
      area.value = text;
      document.body.append(area);
      area.select();
      let copied = false;
      try { copied = document.execCommand('copy'); } catch (e) { /* stays false */ }
      area.remove();
      return copied;
    }
  }

  function copyMini(text, label) {
    const btn = iconOnly(label, ICON_COPY_PATH, async () => {
      const ok = await copyText(text);
      btn.title = ok ? 'Copied!' : 'Copy failed';
      btn.classList.toggle('docker-act-primary', ok);
      setTimeout(() => {
        btn.title = label;
        btn.classList.remove('docker-act-primary');
      }, 1200);
    }, 'docker-copy-mini');
    return btn;
  }

  function hasActiveFilter() {
    if (search.trim()) return true;
    if (activeTab === 'containers') return runningOnly;
    if (activeTab === 'images') return imagesUnused;
    if (activeTab === 'volumes') return volumeType !== 'all' || volumesUnused;
    return false;
  }

  function clearFilters() {
    search = '';
    searchInput.value = '';
    if (activeTab === 'containers') runningOnly = false;
    if (activeTab === 'images') imagesUnused = false;
    if (activeTab === 'volumes') { volumeType = 'all'; volumesUnused = false; }
    renderFilters();
    renderContent();
  }

  function switchTab(tab) {
    if (activeTab === tab && !selectedContainer) return;
    activeTab = tab;
    selectedContainer = null;
    search = '';
    searchInput.value = '';
    renderAll();
  }

  function openContainerDetail(name, tab = 'logs') {
    activeTab = 'containers';
    selectedContainer = name;
    detailTab = tab;
    if (detailCache.name !== name) {
      detailCache = { name, logs: null, inspect: null };
      detailLogFilter = '';
    }
    renderAll();
  }

  function jumpToImage(imageName) {
    const { repo } = splitRepoTag(imageName);
    activeTab = 'images';
    selectedContainer = null;
    imagesUnused = false;
    search = repo;
    searchInput.value = repo;
    renderAll();
  }

  function moreButton(items, disabled) {
    const more = iconOnly('More actions', ICON_MORE_V, () => {
      if (openMenu && openMenu.owner === more) {
        closeMenu();
        return;
      }
      closeMenu();
      const menu = h('div', { class: 'menu menu-right', role: 'menu' },
        items.filter(Boolean).map((entry) => button(
          entry.label,
          entry.danger ? 'menu-item danger-text' : 'menu-item',
          () => { closeMenu(); entry.run(); })));
      more.parentElement.append(menu);
      openMenu = { el: menu, owner: more };
    }, 'docker-more');
    if (disabled) more.disabled = true;
    return h('span', { class: 'menu-anchor' }, more);
  }

  function sortHeader(tab, label, key, defaultAsc = true) {
    const s = sorts[tab];
    const active = s.key === key;
    const arrow = active ? (s.asc ? ' ▲' : ' ▼') : '';
    const sortBtn = button(label + arrow, 'th-sort', () => {
      if (s.key === key) s.asc = !s.asc;
      else { s.key = key; s.asc = defaultAsc; }
      renderContent();
    });
    return h('th', { 'aria-sort': active ? (s.asc ? 'ascending' : 'descending') : null }, sortBtn);
  }

  function table(headers, rows, empty) {
    if (rows.length === 0) return h('div', { class: 'empty small' }, empty);
    return h('table', {},
      h('thead', {}, h('tr', {}, headers.map((hdr) => (hdr instanceof Node
        ? hdr
        : h('th', { class: hdr === '' ? 'col-act' : null }, hdr))))),
      h('tbody', {}, rows));
  }

  function matches(q, ...values) {
    if (!q) return true;
    return values.some((v) => v && String(v).toLowerCase().includes(q));
  }

  function containerLinks(names) {
    if (!names || names.length === 0) return '—';
    const existing = new Set(data.containers.map((c) => c.name));
    const nodes = [];
    names.forEach((name, i) => {
      if (i > 0) nodes.push(', ');
      nodes.push(existing.has(name)
        ? button(name, 'link-button', () => openContainerDetail(name))
        : name);
    });
    return nodes;
  }

  async function startContainer(c) {
    const result = await attempt('start', { container: c.name });
    if (disposed) return;
    if (result.ok) afterChange(result, 'Started.');
    else showMessage(failureText(result), null, true);
  }

  // ---- rendering

  function renderAll() {
    tabsBar.hidden = !loaded;
    if (!loaded) {
      filtersBar.hidden = true;
      return;
    }
    if (selectedContainer && !data.containers.some((c) => c.name === selectedContainer)) {
      selectedContainer = null;
    }
    filtersBar.hidden = Boolean(selectedContainer);
    renderSummary();
    renderTabs();
    if (!selectedContainer) renderFilters();
    renderContent();
  }

  function renderSummary() {
    const running = data.containers.filter((c) => c.state === 'running').length;
    const imgBytes = data.images.reduce((n, img) => n + (img.size || 0), 0);
    const unusedImgBytes = data.images
      .filter((img) => !img.used_by || img.used_by.length === 0)
      .reduce((n, img) => n + (img.size || 0), 0);
    summary.textContent = [
      running + '/' + data.containers.length + ' running',
      count(data.stacks.length, 'stack', 'stacks'),
      formatBytes(imgBytes) + ' images' + (unusedImgBytes > 0 ? ' (' + formatBytes(unusedImgBytes) + ' unused)' : ''),
    ].join(' · ');
  }

  function renderTabs() {
    const running = data.containers.filter((c) => c.state === 'running').length;
    const tabs = [
      { id: 'containers', label: 'Containers', count: data.containers.length ? running + '/' + data.containers.length : '0' },
      { id: 'images', label: 'Images', count: String(data.images.length) },
      { id: 'volumes', label: 'Volumes', count: String(data.volumes.length) },
      { id: 'networks', label: 'Networks', count: String(data.networks.length) },
      // The count is the number of findings, and nothing when there are none: "0" would read as an empty tab.
      { id: 'exposure', label: 'Exposure', count: buildExposure(data.containers, data.networks).findings.length || '' },
    ];
    tabsBar.replaceChildren(...tabs.map((tab) => {
      const btn = h('button', {
        type: 'button',
        role: 'tab',
        'aria-selected': activeTab === tab.id ? 'true' : 'false',
        class: 'docker-tab' + (activeTab === tab.id ? ' active' : ''),
      }, tab.label, h('span', { class: 'num' }, tab.count));
      btn.addEventListener('click', () => switchTab(tab.id));
      return btn;
    }));
  }

  function renderFilters() {
    searchInput.placeholder = 'Filter ' + activeTab + '…';
    searchInput.value = search;
    const extras = [];

    if (activeTab === 'containers') {
      const runBox = h('input', { type: 'checkbox', checked: runningOnly ? '' : null });
      runBox.addEventListener('change', () => { runningOnly = runBox.checked; renderContent(); });
      extras.push(h('label', { class: 'toggle' }, runBox, 'Only show running'));
    } else if (activeTab === 'images') {
      const unusedBox = h('input', { type: 'checkbox', checked: imagesUnused ? '' : null });
      unusedBox.addEventListener('change', () => { imagesUnused = unusedBox.checked; renderContent(); });
      extras.push(h('label', { class: 'toggle' }, unusedBox, 'Unused only'));
    } else if (activeTab === 'volumes') {
      const typeSelect = h('select', { class: 'input input-small', 'aria-label': 'Filter by volume type' },
        h('option', { value: 'all', selected: volumeType === 'all' ? '' : null }, 'All types'),
        h('option', { value: 'named', selected: volumeType === 'named' ? '' : null }, 'Named'),
        h('option', { value: 'anonymous', selected: volumeType === 'anonymous' ? '' : null }, 'Anonymous'));
      typeSelect.addEventListener('change', () => { volumeType = typeSelect.value; renderContent(); });
      const unusedBox = h('input', { type: 'checkbox', checked: volumesUnused ? '' : null });
      unusedBox.addEventListener('change', () => { volumesUnused = unusedBox.checked; renderContent(); });
      extras.push(typeSelect, h('label', { class: 'toggle' }, unusedBox, 'Unused only'));
    } else if (activeTab === 'networks') {
      // Not part of hasActiveFilter: ticking it shows more rows, it does not narrow the list.
      const emptyBox = h('input', { type: 'checkbox', checked: networksEmpty ? '' : null });
      emptyBox.addEventListener('change', () => { networksEmpty = emptyBox.checked; renderContent(); });
      extras.push(h('label', { class: 'toggle' }, emptyBox, 'Show empty'));
    }

    filtersBar.replaceChildren(searchInput, ...extras, filterStatus);
  }

  function updateFilterStatus(shown, total) {
    if (!hasActiveFilter()) {
      filterStatus.replaceChildren();
      return;
    }
    filterStatus.replaceChildren(
      h('span', { class: 'num' }, shown + ' of ' + total),
      button('Clear', 'link-button', clearFilters));
  }

  function renderContent() {
    closeMenu();
    if (selectedContainer) {
      const c = data.containers.find((item) => item.name === selectedContainer);
      if (c) {
        renderContainerDetail(c);
        return;
      }
      selectedContainer = null;
      filtersBar.hidden = false;
      renderFilters();
    }

    const q = search.trim().toLowerCase();
    const emptyMsg = (noun) => (hasActiveFilter() ? 'No matching ' + noun + '.' : 'No ' + noun + '.');
    const nodes = [];

    if (activeTab === 'containers') {
      const { rows, matchedCount } = buildContainerRows(q);
      updateFilterStatus(matchedCount, data.containers.length);
      nodes.push(table(
        [
          h('th', { class: 'col-status' }),
          sortHeader('containers', 'Name', 'name'),
          'Container ID',
          'Image',
          'Port(s)',
          sortHeader('containers', 'Status', 'state'),
          h('th', { class: 'col-act' }, 'Actions'),
        ],
        rows,
        emptyMsg('containers')));
    } else if (activeTab === 'images') {
      if (data.images.length > 0) nodes.push(imageUsageBar());
      let items = data.images.filter((img) => {
        if (imagesUnused && img.used_by && img.used_by.length > 0) return false;
        const p = imageParts(img);
        return matches(q, p.repo, p.tag, p.label, img.id, (img.used_by || []).join(' '));
      });
      const s = sorts.images;
      if (s.key) {
        items = items.slice().sort((a, b) => {
          const d = s.key === 'size'
            ? (a.size || 0) - (b.size || 0)
            : s.key === 'created'
              ? Date.parse(a.created || 0) - Date.parse(b.created || 0)
              : imageParts(a).label.localeCompare(imageParts(b).label);
          return s.asc ? d : -d;
        });
      }
      updateFilterStatus(items.length, data.images.length);
      nodes.push(table(
        [
          h('th', { class: 'col-dot' }),
          sortHeader('images', 'Name', 'name'),
          'Tag',
          'Image ID',
          sortHeader('images', 'Created', 'created', false),
          sortHeader('images', 'Size', 'size', false),
          'Used by',
          h('th', { class: 'col-act' }, 'Actions'),
        ],
        items.map(imageRow),
        emptyMsg('images')));
    } else if (activeTab === 'volumes') {
      let items = data.volumes.filter((vol) => {
        if (volumeType === 'named' && vol.anonymous) return false;
        if (volumeType === 'anonymous' && !vol.anonymous) return false;
        if (volumesUnused && vol.used_by && vol.used_by.length > 0) return false;
        return matches(q, vol.name, vol.project, vol.mountpoint, (vol.used_by || []).join(' '));
      });
      const s = sorts.volumes;
      if (s.key) {
        items = items.slice().sort((a, b) => {
          const d = s.key === 'name'
            ? a.name.localeCompare(b.name)
            : (a.project || '').localeCompare(b.project || '') || a.name.localeCompare(b.name);
          return s.asc ? d : -d;
        });
      }
      updateFilterStatus(items.length, data.volumes.length);
      nodes.push(table(
        [
          h('th', { class: 'col-dot' }),
          sortHeader('volumes', 'Name', 'name'),
          'Used by',
          sortHeader('volumes', 'Stack', 'project'),
          'Where',
          h('th', { class: 'col-act' }, 'Actions'),
        ],
        items.map(volumeRow),
        emptyMsg('volumes')));
    } else if (activeTab === 'networks') {
      nodes.push(h('p', { class: 'sub docker-note' },
        'Containers on the same network reach each other by name. ' +
        '"internal" means the network has no internet access and cannot be reached from outside. ' +
        '"also on" lists the other networks a container is on, which it can reach through as well.'));
      const { rows, shown } = buildNetworkRows(q);
      updateFilterStatus(shown, data.networks.length);
      // With no filter, a list that is empty because every network is empty needs its own words.
      const none = !hasActiveFilter() && data.networks.length > 0 && !networksEmpty
        ? 'Every network is empty. Tick Show empty to list them.'
        : emptyMsg('networks');
      nodes.push(table(
        [h('th', { class: 'col-dot' }), 'Network', 'Driver', 'Subnet', 'Internal', 'Containers'],
        rows,
        none));
    } else if (activeTab === 'exposure') {
      const model = buildExposure(data.containers, data.networks);
      nodes.push(...exposureNotes(), findingsBlock(model.findings));
      const items = model.items.filter((it) => matches(
        q, it.c.name, it.c.image, it.c.project, it.c.service, it.c.state,
        it.ports.map((p) => p.addrs.join(' ') + ' ' + p.pub + ' ' + p.priv + ' ' + p.reach).join(' '),
        it.nets.map((n) => n.name).join(' '), it.reaches.join(' ')));
      updateFilterStatus(items.length, model.items.length);
      nodes.push(table(
        [h('th', { class: 'col-dot' }), 'Container', 'Published ports', 'Networks', 'Can reach'],
        items.map(exposureRow),
        emptyMsg('containers')));
    }

    tableWrap.replaceChildren(...nodes);
  }

  function buildContainerRows(q) {
    const stackMap = new Map(data.stacks.map((s) => [s.project, s]));
    const grouped = new Map();
    const standalone = [];
    for (const c of data.containers) {
      if (c.project) {
        if (!grouped.has(c.project)) grouped.set(c.project, []);
        grouped.get(c.project).push(c);
      } else {
        standalone.push(c);
      }
    }

    const containerMatches = (c) => matches(q, c.name, c.id, c.image, c.project, c.service, c.state, c.status, (c.ports || []).join(' '));
    const entries = [];
    let matchedCount = 0;

    for (const [project, members] of grouped.entries()) {
      const stack = stackMap.get(project) || {
        project,
        working_dir: '',
        missing_files: [],
        services: [],
        running: members.filter((c) => c.state === 'running').length,
        total: members.length,
        command: '',
      };
      const byState = runningOnly ? members.filter((c) => c.state === 'running') : members;
      const stackMatch = q && matches(q, stack.project, stack.working_dir, (stack.services || []).join(' '));
      const visible = stackMatch ? byState : byState.filter(containerMatches);
      if (visible.length === 0) continue;
      matchedCount += visible.length;
      entries.push({ kind: 'stack', name: project, running: stack.running > 0, stack, children: visible });
    }

    for (const c of standalone) {
      if (runningOnly && c.state !== 'running') continue;
      if (!containerMatches(c)) continue;
      matchedCount++;
      entries.push({ kind: 'container', name: c.name, running: c.state === 'running', container: c });
    }

    const s = sorts.containers;
    if (s.key) {
      entries.sort((a, b) => {
        const d = s.key === 'name'
          ? a.name.localeCompare(b.name)
          : (a.running ? 0 : 1) - (b.running ? 0 : 1) || a.name.localeCompare(b.name);
        return s.asc ? d : -d;
      });
    }

    const rows = [];
    for (const entry of entries) {
      if (entry.kind === 'stack') {
        const expanded = Boolean(q) || expandedStacks.has(entry.name);
        rows.push(stackRow(entry.stack, expanded));
        if (expanded) {
          for (const child of entry.children) rows.push(containerRow(child, true));
        }
      } else {
        rows.push(containerRow(entry.container, false));
      }
    }
    return { rows, matchedCount };
  }

  function stackRow(stack, expanded) {
    // The stack's buttons are greyed out when Compose could not act on it from here: no
    // command, a compose file that is gone, or one this account may not open (D-75). The
    // last one is not "a bug in the stack": choosing the account that owns the file, at the
    // top right, makes the buttons work, so the row says which.
    const unreadable = Boolean(stack.unreadable_files && stack.unreadable_files.length > 0);
    const missing = !stack.command || (stack.missing_files && stack.missing_files.length > 0) || unreadable;
    const anyRunning = stack.running > 0;
    const dotKind = stack.running === stack.total && stack.total > 0
      ? 'running'
      : anyRunning ? 'partial' : 'stopped';
    const toggle = () => {
      if (expandedStacks.has(stack.project)) expandedStacks.delete(stack.project);
      else expandedStacks.add(stack.project);
      renderContent();
    };
    const chev = h('button', {
      type: 'button',
      class: 'docker-chevron' + (expanded ? ' open' : ''),
      'aria-expanded': expanded ? 'true' : 'false',
      'aria-label': (expanded ? 'Collapse ' : 'Expand ') + stack.project,
    }, icon(ICON_CHEVRON));
    chev.addEventListener('click', toggle);

    const primaryBtn = anyRunning
      ? iconOnly('Down stack', ICON_STOP, () => stackDialog(stack, 'down'), 'docker-act-primary')
      : iconOnly('Up stack', ICON_PLAY, () => stackDialog(stack, 'up'), 'docker-act-primary');
    if (missing) primaryBtn.disabled = true;
    if (unreadable) primaryBtn.title = 'This account cannot open the compose file: choose the account that owns it at the top right';

    const menu = moreButton([
      anyRunning ? { label: 'Up', run: () => stackDialog(stack, 'up') } : null,
      { label: 'Restart stack', run: () => stackDialog(stack, 'restart') },
      !anyRunning ? { label: 'Down', danger: true, run: () => stackDialog(stack, 'down') } : null,
      { label: 'Down and up again', danger: true, run: () => stackDialog(stack, 'recycle') },
    ], missing);

    return row('docker-stack-row',
      h('td', { class: 'col-status' }, h('div', { class: 'docker-status-cell' }, chev, statusDot(dotKind, stack.running + ' of ' + stack.total + ' running'))),
      h('td', {},
        button(stack.project, 'link-button name', toggle),
        h('span', { class: 'tag' }, stack.running + '/' + stack.total),
        stack.working_dir ? h('div', { class: 'sub mono' }, stack.working_dir) : null,
        stack.missing_files && stack.missing_files.length > 0
          ? h('div', { class: 'danger-text' }, 'Compose file missing: ' + stack.missing_files[0])
          : null,
        // There, but not for this account: the one that owns it is in the drop-down at the top right (D-75).
        stack.unreadable_files && stack.unreadable_files.length > 0
          ? h('div', { class: 'danger-text' }, 'Compose file not readable by this account: ' + stack.unreadable_files[0])
          : null),
      h('td', { class: 'sub' }, '—'),
      h('td', { class: 'sub' }, '—'),
      h('td', { class: 'sub' }, '—'),
      h('td', { class: stack.running < stack.total && anyRunning ? 'warn' : 'sub' }, stack.running + ' of ' + stack.total + ' running'),
      actions(primaryBtn, menu));
  }

  function containerRow(c, isChild) {
    const running = c.state === 'running';
    const cid = shortId(c.id);
    const primaryBtn = running
      ? iconOnly('Stop', ICON_STOP, () => containerDialog(c, 'stop'), 'docker-act-primary')
      : iconOnly('Start', ICON_PLAY, () => startContainer(c), 'docker-act-primary');
    const menu = moreButton([
      { label: 'View logs', run: () => openContainerDetail(c.name, 'logs') },
      { label: 'Inspect', run: () => openContainerDetail(c.name, 'inspect') },
      { label: 'Mounts', run: () => openContainerDetail(c.name, 'mounts') },
      running ? { label: 'Restart', run: () => containerDialog(c, 'restart') } : null,
      { label: 'Copy container ID', run: () => copyText(cid) },
    ]);
    const deleteBtn = iconOnly('Remove', ICON_DELETE, () => containerDialog(c, 'remove'), 'danger-text');

    return row(isChild ? 'docker-child-row' : '',
      h('td', { class: 'col-status' }, h('div', { class: 'docker-status-cell' },
        h('span', { class: 'docker-chevron-spacer' }),
        statusDot(running ? 'running' : 'stopped', c.state))),
      h('td', {},
        button(c.name, 'link-button name', () => openContainerDetail(c.name)),
        isChild && c.service && c.service !== c.name ? h('div', { class: 'sub' }, c.service) : null),
      h('td', {}, h('span', { class: 'docker-id mono' }, cid, copyMini(cid, 'Copy container ID'))),
      h('td', {},
        button(c.image, 'link-button mono', () => jumpToImage(c.image)),
        c.revision ? h('div', { class: 'sub mono', title: c.revision }, 'commit ' + c.revision.slice(0, 7)) : null),
      h('td', { class: 'mono' }, list(c.ports)),
      h('td', { class: running ? null : 'sub' }, c.status || c.state),
      actions(primaryBtn, menu, deleteBtn));
  }

  function imageUsageBar() {
    const total = data.images.reduce((n, img) => n + (img.size || 0), 0);
    const inUse = data.images
      .filter((img) => img.used_by && img.used_by.length > 0)
      .reduce((n, img) => n + (img.size || 0), 0);
    const pct = total > 0 ? Math.min(100, Math.round((inUse / total) * 100)) : 0;
    const fill = h('div', { class: 'docker-usage-fill' });
    fill.style.width = pct + '%';
    return h('div', { class: 'docker-usage' },
      h('div', { class: 'docker-usage-track' }, fill),
      h('span', { class: 'sub num' },
        formatBytes(inUse) + ' / ' + formatBytes(total) + ' in use · ' + count(data.images.length, 'image', 'images')));
  }

  function imageRow(img) {
    const p = imageParts(img);
    const iid = shortId(img.id);
    const inUse = img.used_by && img.used_by.length > 0;
    return row('',
      h('td', { class: 'col-dot' }, statusDot(inUse ? 'running' : 'stopped', inUse ? 'In use' : 'Unused')),
      h('td', { class: 'mono', title: p.label },
        p.repo,
        p.extra > 0 ? h('span', { class: 'tag' }, '+' + p.extra) : null),
      h('td', { class: 'mono' }, img.dangling ? h('span', { class: 'tag' }, '<none>') : p.tag),
      h('td', {}, h('span', { class: 'docker-id mono' }, iid, copyMini(iid, 'Copy image ID'))),
      h('td', { class: 'sub' }, relativeTime(img.created)),
      h('td', { class: 'num' }, formatBytes(img.size)),
      h('td', {}, containerLinks(img.used_by)),
      actions(iconOnly('Remove image', ICON_DELETE, () => imageDialog(img, p.label), 'danger-text')));
  }

  function volumeRow(vol) {
    const inUse = vol.used_by && vol.used_by.length > 0;
    return row('',
      h('td', { class: 'col-dot' }, statusDot(inUse ? 'running' : 'stopped', inUse ? 'In use' : 'Unused')),
      h('td', {},
        h('span', { class: 'mono', title: vol.name }, vol.anonymous ? vol.name.slice(0, 12) + '…' : vol.name),
        h('span', { class: 'tag' }, vol.anonymous ? 'anonymous' : 'named')),
      h('td', {}, containerLinks(vol.used_by)),
      h('td', {}, vol.project || '—'),
      h('td', { class: 'sub mono' }, vol.mountpoint),
      actions(copyMini(vol.mountpoint || vol.name, 'Copy mountpoint')));
  }

  // Networks grouped by Compose project like the Containers tab; the rest go last, under
  // "Other". Rows come back already flat, headers included, because table() takes rows.
  function buildNetworkRows(q) {
    // Which networks each container is on, taken from ALL networks: hiding the empty ones
    // or typing in the filter must not change what "also on" says.
    const joined = new Map();
    for (const net of data.networks) {
      for (const m of net.containers || []) {
        if (!joined.has(m.name)) joined.set(m.name, []);
        joined.get(m.name).push(net.name);
      }
    }

    const groups = new Map(); // project ('' = Other) -> networks
    let shown = 0;
    for (const net of data.networks) {
      const members = net.containers || [];
      // A search shows empty networks too (like a search expands the stacks): looking for
      // "bridge" and being told there is no such network would be wrong.
      if (members.length === 0 && !networksEmpty && !q) continue;
      const memberText = members.map((m) => m.name + ' ' + (m.address || '')).join(' ');
      if (!matches(q, net.name, net.driver, net.project, net.subnet, memberText)) continue;
      const key = net.project || '';
      if (!groups.has(key)) groups.set(key, []);
      groups.get(key).push(net);
      shown++;
    }

    const projects = [...groups.keys()].filter((p) => p !== '').sort((a, b) => a.localeCompare(b));
    if (groups.has('')) projects.push('');
    const rows = [];
    for (const project of projects) {
      const nets = groups.get(project);
      rows.push(row('docker-stack-row net-group',
        h('td', { colspan: 6 },
          h('span', { class: 'name' }, project || 'Other'),
          h('span', { class: 'tag' }, count(nets.length, 'network', 'networks')))));
      for (const net of nets) rows.push(networkRow(net, joined));
    }
    return { rows, shown };
  }

  function networkRow(net, joined) {
    const members = net.containers || [];
    const inUse = members.length > 0;
    return row('',
      h('td', { class: 'col-dot' }, statusDot(inUse ? 'running' : 'stopped', inUse ? 'In use' : 'Empty')),
      h('td', {}, h('span', { class: 'name' }, net.name)),
      h('td', {}, net.driver),
      // Agents older than 0.16.1 send neither field: show a dash, not "no" or a blank.
      h('td', { class: net.subnet ? 'mono' : 'sub' }, net.subnet || '—'),
      h('td', { class: net.internal ? null : 'sub' },
        net.internal ? h('span', { title: 'no internet access, not reachable from outside' }, 'internal') : '—'),
      h('td', {}, members.length > 0
        ? h('div', { class: 'net-chips' }, members.map((m) => memberChip(m, net.name, joined)))
        : '—'));
  }

  function memberChip(m, networkName, joined) {
    // An empty state is an older agent: treat it as running rather than dim everything.
    const dim = Boolean(m.state) && m.state !== 'running';
    const stateText = ['exited', 'created', 'dead'].includes(m.state) ? 'stopped' : m.state;
    // The other networks, not this one: the row already says which network this is.
    const others = (joined.get(m.name) || []).filter((name) => name !== networkName);
    return h('span', { class: dim ? 'net-chip net-chip-stopped' : 'net-chip' },
      h('span', { class: 'mono' }, m.address ? m.name + ' · ' + m.address : m.name),
      dim ? h('span', { class: 'net-chip-note' }, stateText) : null,
      others.length > 0 ? h('span', { class: 'tag' }, 'also on: ' + others.join(', ')) : null);
  }

  // ---- Exposure tab (D-96 step 2, D-98): who can reach each container, worked out in the
  // browser from the containers and networks already loaded. Nothing here asks Docker for more.

  function exposureNotes() {
    return [
      h('p', { class: 'sub docker-note' },
        'Ports that Docker publishes are not blocked by ufw: Docker writes its own firewall rules, and ufw\'s rules do not apply to them. ' +
        'Network means any address that can reach this host; Host only means this host alone; ' +
        'an address in 100.64.0.0/10 is Tailscale\'s range, so the machines of that network reach it.'),
      h('p', { class: 'sub docker-note' },
        'The database rule matches on the image name (postgres, mysql, mariadb, redis, mongo, memcached), so a database under another name is not found. ' +
        'Containers that share a network reach each other on every port; stopped containers are left out.'),
    ];
  }

  function findingsBlock(findings) {
    if (findings.length === 0) return h('p', { class: 'sub docker-note' }, 'No findings from the fixed rules.');
    return h('div', {},
      h('div', { class: 'exp-heading' }, count(findings.length, 'finding', 'findings')),
      h('ul', { class: 'exp-findings' }, findings.map((f) => h('li', {},
        h('span', { class: 'tag tag-warning' }, f.rule),
        h('span', {}, button(f.container, 'link-button name', () => openContainerDetail(f.container)), ' ' + f.text)))));
  }

  function exposureRow(it) {
    const c = it.c;
    const portNodes = it.ports.map((p) => h('div', {},
      h('span', { class: 'mono' }, p.pub + ' → ' + p.priv + '/' + p.proto),
      h('span', { class: p.kind === 'network' ? 'tag tag-warning' : 'tag' }, p.reach),
      h('span', { class: 'sub mono' }, p.addrs.join(', '))));
    if (it.hostMode) portNodes.push(h('div', { class: 'sub' }, 'host network: its ports are the host\'s own'));
    const netNames = it.nets.map((n) => n.name + (n.internal ? ' (internal)' : ''));
    return row(it.running ? '' : 'exp-stopped',
      h('td', { class: 'col-dot' }, statusDot(it.running ? 'running' : 'stopped', c.state)),
      h('td', {},
        button(c.name, 'link-button name', () => openContainerDetail(c.name)),
        c.project ? h('div', { class: 'sub' }, c.project) : null,
        h('div', { class: 'sub mono' }, c.image)),
      h('td', {}, portNodes.length > 0 ? portNodes : '—'),
      h('td', {}, it.hostMode && netNames.length === 0 ? 'host' : list(netNames)),
      h('td', {}, containerLinks(it.reaches)));
  }

  // ---- inline Container Detail view (Logs | Inspect | Mounts)

  function renderContainerDetail(c) {
    const running = c.state === 'running';
    const cid = shortId(c.id);
    const crumb = h('div', { class: 'docker-detail-crumb sub' },
      button('← Containers', 'link-button', () => {
        selectedContainer = null;
        renderAll();
      }),
      '/',
      h('span', {}, c.name));

    const actionNodes = [
      running
        ? iconButton('Stop', ICON_STOP, () => containerDialog(c, 'stop'))
        : iconButton('Start', ICON_PLAY, () => startContainer(c)),
      running ? iconButton('Restart', ICON_REFRESH, () => containerDialog(c, 'restart')) : null,
      iconOnly('Remove', ICON_DELETE, () => containerDialog(c, 'remove'), 'danger-text'),
    ].filter(Boolean);

    const head = h('div', { class: 'docker-detail-head' },
      h('div', {},
        h('h2', { class: 'docker-detail-title' }, statusDot(running ? 'running' : 'stopped', c.state), c.name),
        h('div', { class: 'docker-detail-meta sub' },
          h('span', { class: 'docker-id mono' }, cid, copyMini(cid, 'Copy container ID')),
          button(c.image, 'link-button mono', () => jumpToImage(c.image)),
          c.ports && c.ports.length > 0 ? h('span', { class: 'mono' }, c.ports.join(', ')) : null,
          c.project ? h('span', {}, c.project + ' / ' + c.service) : null,
          h('span', {}, c.status || c.state))),
      h('div', { class: 'docker-detail-actions' }, actionNodes));

    const detailTabs = h('div', { class: 'docker-tabs', role: 'tablist' },
      [
        { id: 'logs', label: 'Logs' },
        { id: 'inspect', label: 'Inspect' },
        { id: 'mounts', label: 'Mounts' },
      ].map((t) => {
        const btn = h('button', {
          type: 'button',
          role: 'tab',
          'aria-selected': detailTab === t.id ? 'true' : 'false',
          class: 'docker-tab' + (detailTab === t.id ? ' active' : ''),
        }, t.label);
        btn.addEventListener('click', () => {
          if (detailTab === t.id) return;
          detailTab = t.id;
          renderContainerDetail(c);
        });
        return btn;
      }));

    const panel = h('div');
    tableWrap.replaceChildren(crumb, head, detailTabs, panel);

    if (detailTab === 'logs') renderDetailLogs(c, panel);
    else if (detailTab === 'inspect') renderDetailInspect(c, panel);
    else renderDetailMounts(c, panel);
  }

  function renderDetailLogs(c, panel) {
    const seq = ++detailReqSeq;
    let rawLogs = '';
    let truncated = false;

    const tail = h('select', { class: 'input input-small', 'aria-label': 'Log lines' },
      [100, 200, 500, 2000].map((n) => h('option', { value: String(n), selected: n === detailTail ? '' : null }, 'Last ' + n + ' lines')));
    const filterInput = h('input', {
      class: 'input input-small docker-log-filter', type: 'search', placeholder: 'Filter lines…', value: detailLogFilter,
    });
    const matchInfo = h('span', { class: 'sub num' });
    const command = h('pre', { class: 'docker-command' }, '$ docker logs --tail ' + detailTail + ' ' + c.name);
    const pre = h('pre', { class: 'docker-pre docker-pre-tall' }, 'Loading…');

    const copyBtn = button('Copy', 'btn', async () => {
      const ok = await copyText(pre.textContent);
      copyBtn.textContent = ok ? 'Copied' : 'Copy failed';
      setTimeout(() => { copyBtn.textContent = 'Copy'; }, 1500);
    });
    const bottomBtn = iconOnly('Scroll to bottom', ICON_DOWN, () => { pre.scrollTop = pre.scrollHeight; });

    function applyFilter() {
      const q = filterInput.value.trim().toLowerCase();
      if (!rawLogs) {
        matchInfo.textContent = '';
        pre.textContent = '(no output)';
        return;
      }
      if (!q) {
        matchInfo.textContent = '';
        pre.textContent = rawLogs + (truncated ? '\n… (the beginning was cut to fit)' : '');
        return;
      }
      const lines = rawLogs.split('\n');
      const matched = lines.filter((line) => line.toLowerCase().includes(q));
      matchInfo.textContent = matched.length + ' / ' + lines.length + ' lines';
      pre.textContent = matched.length > 0 ? matched.join('\n') : '(no matching lines)';
    }

    async function loadLogs(force) {
      const reqSeq = ++detailReqSeq;
      const cached = !force && detailCache.name === c.name && detailCache.logs && detailCache.logs.tail === detailTail
        ? detailCache.logs
        : null;
      const result = cached ? cached.result : await attempt('logs', { container: c.name, tail: detailTail });
      if (disposed || reqSeq !== detailReqSeq) return;
      if (result.ok) {
        detailCache.name = c.name;
        detailCache.logs = { tail: detailTail, result };
        command.textContent = '$ ' + (result.data.command || '');
        rawLogs = result.data.logs || '';
        truncated = Boolean(result.data.truncated);
        applyFilter();
        pre.scrollTop = pre.scrollHeight;
      } else {
        command.textContent = '$ ' + ((result.data && result.data.command) || '');
        pre.textContent = errorText(result);
      }
    }

    tail.addEventListener('change', () => { detailTail = Number(tail.value); loadLogs(true); });
    filterInput.addEventListener('input', () => { detailLogFilter = filterInput.value; applyFilter(); });

    panel.replaceChildren(
      h('div', { class: 'docker-toolbar' }, tail, filterInput, iconButton('Refresh', ICON_REFRESH, () => loadLogs(true)), copyBtn, bottomBtn, matchInfo),
      command,
      pre);
    if (seq === detailReqSeq) loadLogs(false);
  }

  async function fetchInspect(c, force) {
    if (!force && detailCache.name === c.name && detailCache.inspect) return detailCache.inspect;
    const result = await attempt('inspect', { container: c.name });
    if (result.ok) {
      detailCache.name = c.name;
      detailCache.inspect = result;
    }
    return result;
  }

  function renderDetailInspect(c, panel) {
    const command = h('pre', { class: 'docker-command' }, '$ docker inspect ' + c.name);
    const pre = h('pre', { class: 'docker-pre docker-pre-tall' }, 'Loading…');
    const copyBtn = button('Copy', 'btn', async () => {
      const ok = await copyText(pre.textContent);
      copyBtn.textContent = ok ? 'Copied' : 'Copy failed';
      setTimeout(() => { copyBtn.textContent = 'Copy'; }, 1500);
    });

    async function load(force) {
      const reqSeq = ++detailReqSeq;
      const result = await fetchInspect(c, force);
      if (disposed || reqSeq !== detailReqSeq) return;
      command.textContent = '$ ' + ((result.data && result.data.command) || '');
      pre.textContent = result.ok
        ? '// environment values are hidden\n' + JSON.stringify(result.data.inspect, null, 2)
        : errorText(result);
    }

    panel.replaceChildren(
      h('div', { class: 'docker-toolbar' }, iconButton('Refresh', ICON_REFRESH, () => load(true)), copyBtn),
      command,
      pre);
    load(false);
  }

  function renderDetailMounts(c, panel) {
    const body = h('div', { style: 'margin-top: 12px;' }, h('p', { class: 'sub' }, 'Loading…'));

    async function load(force) {
      const reqSeq = ++detailReqSeq;
      const result = await fetchInspect(c, force);
      if (disposed || reqSeq !== detailReqSeq) return;
      if (!result.ok) {
        body.replaceChildren(h('div', { class: 'danger-text' }, errorText(result)));
        return;
      }
      const mounts = (result.data.inspect && result.data.inspect.Mounts) || [];
      body.replaceChildren(table(
        ['Type', 'Source', 'Destination', 'Mode'],
        mounts.map((m) => row('',
          h('td', {}, h('span', { class: 'tag' }, m.Type || 'mount')),
          h('td', { class: 'mono' }, m.Source
            ? h('span', { class: 'docker-id' }, m.Source, copyMini(m.Source, 'Copy source path'))
            : (m.Name || '—')),
          h('td', { class: 'mono' }, m.Destination || '—'),
          h('td', { class: 'sub' }, m.RW === false ? 'ro' : 'rw'))),
        'No mounts.'));
    }

    panel.replaceChildren(
      h('div', { class: 'docker-toolbar' }, iconButton('Refresh', ICON_REFRESH, () => load(true))),
      body);
    load(false);
  }

  // ---- dialogs: each shows the command it will run, and names the object

  const commandLine = (command) => h('pre', { class: 'docker-command' }, '$ ' + command);

  function commandDialog({ title, text, command, confirmLabel, danger, op, fields, doneText }) {
    openDialog({
      title,
      danger,
      submitLabel: confirmLabel,
      fields: [h('p', {}, text), commandLine(command)],
      onSubmit: async () => afterChange(await attempt(op, fields), doneText),
    });
  }

  function containerDialog(c, op) {
    const texts = {
      stop: 'Stop the container "' + c.name + '"? Docker asks it to stop and kills it after 10 seconds.',
      restart: 'Restart the container "' + c.name + '"?',
      remove: 'Remove the container "' + c.name + '"? Its own filesystem is deleted. Its anonymous volumes are not (no -v), ' +
        'and nothing is forced: Docker refuses to remove a running container, so stop it first.',
    };
    const labels = { stop: 'Stop', restart: 'Restart', remove: 'Remove' };
    commandDialog({
      title: labels[op] + ' ' + c.name, text: texts[op], command: 'docker ' + (op === 'remove' ? 'rm' : op) + ' ' + c.name,
      confirmLabel: labels[op], danger: op === 'remove', op, fields: { container: c.name },
      doneText: { stop: 'Stopped.', restart: 'Restarted.', remove: 'Removed.' }[op],
    });
  }

  function imageDialog(img, name) {
    commandDialog({
      title: 'Remove image ' + name,
      text: 'Remove the image "' + name + '" (' + formatBytes(img.size) + ')? Nothing is forced: Docker refuses an image that a container ' +
        'uses, or one with several tags, and says so.',
      command: 'docker rmi ' + img.id, confirmLabel: 'Remove image', danger: true,
      op: 'remove_image', fields: { image: img.id }, doneText: 'Removed.',
    });
  }

  function stackDialog(stack, action) {
    const volumesBox = h('input', { type: 'checkbox' });
    const volumesRow = h('label', { class: 'check' }, volumesBox,
      'Also delete the stack\'s named volumes (-v). Their data is lost.');
    volumesRow.hidden = action !== 'down' && action !== 'recycle';
    const preview = h('pre', { class: 'docker-command' });
    const wantsVolumes = () => !volumesRow.hidden && volumesBox.checked;
    const update = () => { preview.textContent = '$ ' + stackCommand(stack, action, wantsVolumes()); };
    volumesBox.addEventListener('change', update);
    update();

    const texts = {
      down: 'Stop and remove the containers and networks of "' + stack.project + '". Named volumes keep their data unless you tick the box.',
      up: 'Create and start the containers of "' + stack.project + '" from its compose file.',
      restart: 'Restart the containers of "' + stack.project + '".',
      recycle: 'Take "' + stack.project + '" down and bring it up again. Data in a named volume survives, unless you tick the box: ' +
        'that is the test the box is for.',
    };
    const labels = { down: 'Down', up: 'Up', restart: 'Restart', recycle: 'Down and up again' };
    openDialog({
      title: labels[action] + ': ' + stack.project,
      danger: action === 'down' || action === 'recycle',
      submitLabel: labels[action],
      fields: [h('p', {}, texts[action]), volumesRow, preview],
      onSubmit: async () => afterChange(await attempt('stack', { project: stack.project, action, volumes: wantsVolumes() })),
    });
  }

  function pruneDialog() {
    const what = h('select', { class: 'input' },
      h('option', { value: 'containers' }, 'Stopped containers'),
      h('option', { value: 'images' }, 'Unused images'),
      h('option', { value: 'build_cache' }, 'Build cache'));
    const allBox = h('input', { type: 'checkbox' });
    const allRow = h('label', { class: 'check' }, allBox,
      'Every image that no container uses, not only the dangling ones (layers with no tag)');
    const explain = h('p', {});
    const preview = h('pre', { class: 'docker-command' });
    const update = () => {
      allRow.hidden = what.value !== 'images';
      const all = what.value === 'images' && allBox.checked;
      explain.textContent = {
        containers: 'Removes every container that is stopped.',
        images: all ? 'Removes EVERY image that no container uses, tagged or not.' : 'Removes dangling images: layers with no tag, left by rebuilds.',
        build_cache: 'Removes the build cache.',
      }[what.value];
      preview.textContent = '$ ' + {
        containers: 'docker container prune -f',
        images: all ? 'docker image prune -a -f' : 'docker image prune -f',
        build_cache: 'docker builder prune -f',
      }[what.value];
    };
    what.addEventListener('change', update);
    allBox.addEventListener('change', update);
    update();

    openDialog({
      title: 'Prune',
      danger: true,
      submitLabel: 'Prune',
      fields: [field('What to remove', what), allRow, explain, preview],
      onSubmit: async () => {
        const result = await attempt('prune', { what: what.value, all: what.value === 'images' && allBox.checked });
        if (!result.ok) return failureText(result);
        const removed = (result.data.removed || []).length;
        showMessage('Removed ' + count(removed, 'item', 'items') + ', reclaimed ' + formatBytes(result.data.space_reclaimed || 0) + '.', result.data.command, false);
        reload();
        return null;
      },
    });
  }

  // ---- the session

  async function connect() {
    reconnect.hidden = true;
    showMessage('Connecting…', null, false);
    const who = chosenAccount(host); // '' is the agent's own account (D-75)
    const result = await api('POST', '/api/hosts/' + host.id + '/sessions',
      { kind: 'docker', params: who ? { run_as: who } : {} });
    if (disposed) return;
    if (!result.ok) {
      showMessage(errorText(result), null, true);
      reconnect.hidden = false;
      return;
    }
    ws = openSocket(result.data.id);
    ws.onmessage = (event) => {
      if (typeof event.data !== 'string') return;
      let reply;
      try { reply = JSON.parse(event.data); } catch (err) { return; }
      const waiting = pending.get(reply.id);
      if (!waiting) return;
      pending.delete(reply.id);
      waiting.resolve(reply);
    };
    ws.onopen = () => {
      showMessage('', null, false);
      reload();
    };
    ws.onclose = () => {
      if (disposed) return;
      for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
      pending.clear();
      showMessage('Not connected.', null, true);
      reconnect.hidden = false;
    };
  }
  reconnect.addEventListener('click', connect);
  // Another account: the session of the old one ends, and nothing it listed stays on screen.
  accountChanged = () => {
    if (ws) {
      ws.onclose = null;
      ws.close(1000);
      ws = null;
    }
    for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
    pending.clear();
    closeMenu();
    for (const key of Object.keys(data)) data[key] = [];
    selectedContainer = null;
    detailCache = { name: null, logs: null, inspect: null };
    loaded = false;
    renderAll();
    connect();
  };

  pageSession = {
    dispose() {
      disposed = true;
      closeMenu();
      document.removeEventListener('click', onDocClick);
      document.removeEventListener('keydown', onDocKey);
      for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
      pending.clear();
      if (ws) ws.close(1000);
    },
  };
  connect();
}

// ------------------------------------------------------------ Services page (M16, D-82, D-92)

const ICON_PIN = 'M4.5 2.5h7v11L8 10.8l-3.5 2.7z'; // a bookmark: filled when the service is watched
const SERVICE_SELF = 'headnode-agent'; // the agent refuses to stop itself (D-91); the page does not offer it

function servicesHref(hostId) {
  return hostLink(hostId) + '/services';
}

function renderServicesPage(host) {
  document.title = host.name + ' · headnode';
  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'services'),
  ];
  if (isWindows(host)) {
    page.push(h('div', { class: 'notice' }, 'Services are only supported on Linux hosts (systemd).'));
  } else if (!host.online) {
    page.push(h('div', { class: 'notice' },
      'Host offline. Make sure the headnode-agent service is running on this host, then reload this page.'));
  } else if (!host.can_shell) {
    page.push(h('div', { class: 'notice' },
      'Services need the same permission as a terminal (an operator of this host\'s group, or an administrator): ' +
      'the list says what runs on the host, and the logs what it prints.'));
  } else if (!host.can_services) {
    page.push(h('div', { class: 'notice' },
      'This host does not run systemd, or its agent is older than 0.15.0. To update the agent, run on the host:'),
    h('pre', { class: 'docker-command' }, 'sudo headnode update'));
  } else {
    const box = h('div', { class: 'docker' }); // the Docker tab's styles
    page.push(box);
    // Like Docker: built once, never redrawn by the poll.
    queueMicrotask(() => mountServices(host, box));
  }
  return page;
}

// The Services tab talks to the agent over one session WebSocket, like Docker (protocol.md §4
// `services`): a JSON request with an id, an answer with the same id, and `command` in every answer.
// The Watched list is not the agent's: it is the server's, read and changed over HTTP.
function mountServices(host, box) {
  let ws = null;
  let disposed = false;
  let loaded = false;
  let nextId = 1;
  const pending = new Map(); // request id -> { resolve, reject }
  let services = [];
  const watched = new Set();

  let view = 'watched'; // watched | failed | running | all
  let search = '';
  let selected = null;  // the name of the service whose page is open
  let detailTab = 'status';
  let detailTail = 200;
  let detailSeq = 0;

  // Start, Stop and Restart where the agent is root (D-82), or, for an agent that is not, for the
  // services root allowed on the host with `sudo headnode allow-service` (M17, D-93). The agent
  // decides again by itself: this only keeps the page from offering what would be refused.
  const isRoot = Boolean(host.services_root);
  const allowed = new Set(host.services_control || []);
  const mayChange = (name) => isRoot || allowed.has(name);
  const sudoPrefix = isRoot ? '' : 'sudo '; // what a non-root agent really runs

  const message = h('div', { class: 'docker-message' });
  const summary = h('div', { class: 'docker-summary sub' });
  const reconnect = h('button', { class: 'btn', type: 'button', hidden: '' }, 'Reconnect');
  const bar = h('div', { class: 'docker-bar' }, iconButton('Refresh', ICON_REFRESH, () => reload()), reconnect, summary);
  const tabsBar = h('div', { class: 'docker-tabs', role: 'tablist', hidden: '' });
  const searchInput = h('input', { class: 'input input-small docker-search', type: 'search', placeholder: 'Filter services…' });
  const filterStatus = h('div', { class: 'docker-filter-status sub' });
  const filtersBar = h('div', { class: 'docker-filters', hidden: '' }, searchInput, filterStatus);
  const tableWrap = h('div');
  // replaceChildren turns a null into the text "null", so the optional note is added only when there is one.
  box.replaceChildren(bar, message);
  if (!isRoot) {
    box.append(h('p', { class: 'sub' }, allowed.size > 0
      ? 'This agent does not run as root: it can start, stop and restart only the services root allowed on this host (' +
        [...allowed].join(', ') + '). To allow another, run on the host: sudo headnode allow-service NAME'
      : 'This agent does not run as root, so services can be looked at but not started, stopped or restarted. ' +
        'To allow one, run on the host: sudo headnode allow-service NAME'));
  }
  box.append(tabsBar, filtersBar, tableWrap);

  searchInput.addEventListener('input', () => {
    search = searchInput.value;
    renderContent();
  });

  function request(op, fields) {
    return new Promise((resolve, reject) => {
      if (!ws || ws.readyState !== WebSocket.OPEN) {
        reject(new Error('Not connected.'));
        return;
      }
      const id = nextId++;
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, op, ...fields }));
    });
  }

  // Never throws; the result has the shape api() gives, plus the whole answer in data.
  async function attempt(op, fields) {
    try {
      const reply = await request(op, fields);
      return { ok: Boolean(reply.ok), status: 0, data: reply };
    } catch (err) {
      return { ok: false, status: 0, data: { error: err.message } };
    }
  }

  function showMessage(text, command, bad) {
    message.className = 'docker-message' + (bad ? ' danger-text' : ' sub');
    message.replaceChildren(...[text, command ? h('code', { class: 'mono' }, ' ' + command) : null].filter((n) => n !== null));
  }

  function failureText(result) {
    const command = result.data && result.data.command;
    return errorText(result) + (command ? '   (tried: ' + command + ')' : '');
  }

  async function reload() {
    const [list, pins] = await Promise.all([
      attempt('list'),
      api('GET', '/api/hosts/' + host.id + '/watched'),
    ]);
    if (disposed) return;
    if (!list.ok) {
      showMessage(failureText(list), null, true);
      return;
    }
    services = list.data.services || [];
    if (pins.ok) setWatched(pins.data.units);
    else showMessage(errorText(pins), null, true);
    loaded = true;
    renderAll();
  }

  function setWatched(units) {
    watched.clear();
    (units || []).forEach((name) => watched.add(name));
  }

  // ---- what is shown

  const isFailed = (s) => s.active === 'failed';
  const isRunning = (s) => s.active === 'active' && s.sub === 'running';
  const dotKind = (s) => {
    if (isFailed(s)) return 'failed';
    if (s.active === 'active') return 'running';
    if (s.active === 'activating' || s.active === 'deactivating' || s.active === 'reloading') return 'partial';
    return 'stopped';
  };

  // A watched name the agent does not list (a typo, or a service that was removed) still gets a
  // row, so it can be unpinned and the alert for it is explained.
  function watchedButUnlisted() {
    const known = new Set(services.map((s) => s.name));
    return [...watched].filter((name) => !known.has(name))
      .map((name) => ({ name, description: '', load: 'not-found', active: 'inactive', sub: '', enabled: '', missing: true }));
  }

  // Watched is the default view: what the person pinned, and every failed service even if they did not.
  function viewRows(id) {
    if (id === 'watched') return services.filter((s) => watched.has(s.name) || isFailed(s)).concat(watchedButUnlisted());
    if (id === 'failed') return services.filter(isFailed);
    if (id === 'running') return services.filter(isRunning);
    return services;
  }

  function findService(name) {
    return services.find((s) => s.name === name) || watchedButUnlisted().find((s) => s.name === name) || null;
  }

  function stateText(s) {
    if (s.missing) return 'not found';
    return s.active + (s.sub && s.sub !== s.active ? ' (' + s.sub + ')' : '');
  }

  const dot = (s) => h('span', { class: 'docker-dot ' + dotKind(s), title: stateText(s) });

  // ---- actions

  async function togglePin(name) {
    const was = watched.has(name);
    const result = await api(was ? 'DELETE' : 'PUT', '/api/hosts/' + host.id + '/watched/' + encodeURIComponent(name));
    if (disposed) return;
    if (!result.ok) {
      showMessage(errorText(result), null, true);
      return;
    }
    setWatched(result.data.units);
    showMessage(was
      ? name + ' is not watched any more.'
      : name + ' is watched: an alert opens when it is not active for a minute.', null, false);
    renderAll();
  }

  function pinButton(s) {
    const on = watched.has(s.name);
    const b = iconOnly(on ? 'Stop watching' : 'Watch', ICON_PIN, () => togglePin(s.name), on ? 'pinned docker-act-primary' : '');
    return b;
  }

  async function startService(s) {
    const result = await attempt('start', { unit: s.name });
    if (disposed) return;
    showMessage(result.ok ? 'Started.' : failureText(result), result.ok ? result.data.command : null, !result.ok);
    reload();
  }

  // Stop and restart ask first and name the service; a refusal stays in the dialog so it can be read.
  function changeDialog(s, op) {
    const label = ucfirst(op);
    const text = op === 'stop'
      ? 'Stop "' + s.name + '"? Whatever depends on it stops working until it is started again. If it is watched, it will raise an alert after a minute.'
      : 'Restart "' + s.name + '"? It is stopped and started again, so it is briefly unavailable.';
    openDialog({
      title: label + ' ' + s.name,
      danger: true,
      submitLabel: label,
      fields: [h('p', {}, text), h('pre', { class: 'docker-command' }, '$ ' + sudoPrefix + 'systemctl ' + op + ' ' + s.name + '.service')],
      onSubmit: async () => {
        const result = await attempt(op, { unit: s.name });
        if (!result.ok) return failureText(result);
        showMessage(label + (op === 'stop' ? 'ped.' : 'ed.'), result.data.command, false);
        reload();
        return null;
      },
    });
  }

  // The change buttons of one service; none unless the agent is root or root allowed this service,
  // and none for the agent's own unit.
  function changeButtons(s) {
    if (!mayChange(s.name) || s.missing || s.name === SERVICE_SELF) return [];
    if (s.active === 'active' || s.active === 'activating') {
      return [
        iconOnly('Restart', ICON_REFRESH, () => changeDialog(s, 'restart')),
        iconOnly('Stop', ICON_STOP, () => changeDialog(s, 'stop'), 'docker-act-primary'),
      ];
    }
    return [iconOnly('Start', ICON_PLAY, () => startService(s), 'docker-act-primary')];
  }

  // ---- rendering

  function renderAll() {
    tabsBar.hidden = !loaded;
    if (!loaded) {
      filtersBar.hidden = true;
      return;
    }
    if (selected && !findService(selected)) selected = null; // it is gone: back to the list
    filtersBar.hidden = Boolean(selected);
    const failed = services.filter(isFailed).length;
    summary.textContent = count(services.length, 'service', 'services') + ' · ' +
      services.filter(isRunning).length + ' running' + (failed > 0 ? ' · ' + failed + ' failed' : '');
    renderTabs();
    renderContent();
  }

  function renderTabs() {
    const tabs = [
      { id: 'watched', label: 'Watched' },
      { id: 'failed', label: 'Failed' },
      { id: 'running', label: 'Running' },
      { id: 'all', label: 'All' },
    ];
    tabsBar.replaceChildren(...tabs.map((tab) => {
      const btn = h('button', {
        type: 'button',
        role: 'tab',
        'aria-selected': view === tab.id && !selected ? 'true' : 'false',
        class: 'docker-tab' + (view === tab.id && !selected ? ' active' : ''),
      }, tab.label, h('span', { class: 'num' }, String(viewRows(tab.id).length)));
      btn.addEventListener('click', () => {
        view = tab.id;
        selected = null;
        renderAll();
      });
      return btn;
    }));
  }

  function renderContent() {
    if (selected) {
      renderDetail(findService(selected));
      return;
    }
    const q = search.trim().toLowerCase();
    const all = viewRows(view);
    const rows = all
      .filter((s) => !q || s.name.toLowerCase().includes(q) || (s.description || '').toLowerCase().includes(q))
      .sort((a, b) => (isFailed(b) - isFailed(a)) || a.name.localeCompare(b.name));
    filterStatus.replaceChildren(...(q ? [
      h('span', { class: 'num' }, rows.length + ' of ' + all.length),
      button('Clear', 'link-button', () => { search = ''; searchInput.value = ''; renderContent(); }),
    ] : []));

    const empty = view === 'watched' && !q
      ? 'Nothing is watched yet. Open All and press the bookmark on a service: headnode then alerts when it is not active for a minute.'
      : 'No services match.';
    if (rows.length === 0) {
      tableWrap.replaceChildren(h('div', { class: 'empty small' }, empty));
      return;
    }
    tableWrap.replaceChildren(h('table', {},
      h('thead', {}, h('tr', {}, h('th', { class: 'col-status' }, ''), h('th', {}, 'Service'), h('th', {}, 'State'),
        h('th', {}, 'At boot'), h('th', { class: 'col-act' }, ''))),
      h('tbody', {}, rows.map((s) => h('tr', { class: 'static' },
        h('td', { class: 'col-status' }, dot(s)),
        h('td', {},
          button(s.name, 'link-button mono', () => openDetail(s.name)),
          s.description ? h('div', { class: 'sub' }, s.description) : null),
        h('td', { class: isFailed(s) ? 'danger-text' : null }, stateText(s)),
        h('td', { class: 'sub' }, s.enabled || '—'),
        h('td', { class: 'col-act' }, h('div', { class: 'docker-actions' }, ...changeButtons(s), pinButton(s))))))));
  }

  // ---- one service: Status | Logs

  function openDetail(name) {
    selected = name;
    detailTab = 'status';
    renderAll();
  }

  function renderDetail(s) {
    const crumb = h('div', { class: 'docker-detail-crumb sub' },
      button('← Services', 'link-button', () => { selected = null; renderAll(); }), '/', h('span', {}, s.name));
    const head = h('div', { class: 'docker-detail-head' },
      h('div', {},
        h('h2', { class: 'docker-detail-title' }, dot(s), s.name),
        h('div', { class: 'docker-detail-meta sub' },
          h('span', { class: isFailed(s) ? 'danger-text' : null }, stateText(s)),
          s.description ? h('span', {}, s.description) : null)),
      h('div', { class: 'docker-detail-actions' }, ...changeButtons(s), pinButton(s)));
    const detailTabs = h('div', { class: 'docker-tabs', role: 'tablist' },
      [{ id: 'status', label: 'Status' }, { id: 'logs', label: 'Logs' }].map((t) => {
        const btn = h('button', {
          type: 'button',
          role: 'tab',
          'aria-selected': detailTab === t.id ? 'true' : 'false',
          class: 'docker-tab' + (detailTab === t.id ? ' active' : ''),
        }, t.label);
        btn.addEventListener('click', () => {
          if (detailTab === t.id) return;
          detailTab = t.id;
          renderDetail(s);
        });
        return btn;
      }));
    const panel = h('div');
    tableWrap.replaceChildren(crumb, head, detailTabs, panel);
    if (detailTab === 'status') renderStatus(s, panel);
    else renderLogs(s, panel);
  }

  function renderStatus(s, panel) {
    const seq = ++detailSeq;
    const body = h('div', {}, h('p', { class: 'sub' }, 'Loading…'));
    panel.replaceChildren(h('div', { class: 'docker-toolbar' }, iconButton('Refresh', ICON_REFRESH, () => reload())), body);
    attempt('status', { unit: s.name }).then((result) => {
      if (disposed || seq !== detailSeq) return;
      if (!result.ok) {
        body.replaceChildren(h('div', { class: 'danger-text' }, failureText(result)));
        return;
      }
      const st = result.data.status;
      const facts = [
        ['Load', st.load],
        ['Active', st.active + (st.sub ? ' (' + st.sub + ')' : '')],
        ['At boot', st.enabled || '—'],
        ['Since', st.since || '—'],
        ['Main PID', st.main_pid ? String(st.main_pid) : '—'],
        ['Memory', st.memory ? formatBytes(st.memory) : '—'],
        ['Unit file', st.unit_file || '—'],
      ];
      body.replaceChildren(
        h('pre', { class: 'docker-command' }, '$ ' + (result.data.command || '')),
        h('table', { class: 'services-facts' }, h('tbody', {}, facts.map(([k, v]) =>
          h('tr', { class: 'static' }, h('td', {}, k), h('td', { class: 'mono' }, v))))));
    });
  }

  function renderLogs(s, panel) {
    const seq = ++detailSeq;
    let raw = '';
    let truncated = false;
    const tail = h('select', { class: 'input input-small', 'aria-label': 'Log lines' },
      [100, 200, 500, 2000].map((n) => h('option', { value: String(n), selected: n === detailTail ? '' : null }, 'Last ' + n + ' lines')));
    const filterInput = h('input', { class: 'input input-small docker-log-filter', type: 'search', placeholder: 'Filter lines…' });
    const matchInfo = h('span', { class: 'sub num' });
    const command = h('pre', { class: 'docker-command' }, '$ journalctl -u ' + s.name + '.service -n ' + detailTail + ' --no-pager');
    const pre = h('pre', { class: 'docker-pre docker-pre-tall' }, 'Loading…');

    function show() {
      const q = filterInput.value.trim().toLowerCase();
      if (!raw) {
        matchInfo.textContent = '';
        pre.textContent = '(no output)';
      } else if (!q) {
        matchInfo.textContent = '';
        pre.textContent = raw + (truncated ? '\n… (the beginning was cut to fit)' : '');
      } else {
        const lines = raw.split('\n');
        const matched = lines.filter((line) => line.toLowerCase().includes(q));
        matchInfo.textContent = matched.length + ' / ' + lines.length + ' lines';
        pre.textContent = matched.length > 0 ? matched.join('\n') : '(no matching lines)';
      }
    }

    async function load() {
      const result = await attempt('logs', { unit: s.name, tail: detailTail });
      if (disposed || seq !== detailSeq) return;
      command.textContent = '$ ' + ((result.data && result.data.command) || '');
      if (!result.ok) {
        // Includes the journal hint: when the agent may not read the journal, it says how to fix that.
        raw = '';
        matchInfo.textContent = '';
        pre.textContent = errorText(result);
        return;
      }
      raw = result.data.logs || '';
      truncated = Boolean(result.data.truncated);
      show();
      pre.scrollTop = pre.scrollHeight;
    }

    tail.addEventListener('change', () => { detailTail = Number(tail.value); renderDetail(s); });
    filterInput.addEventListener('input', show);
    panel.replaceChildren(
      h('div', { class: 'docker-toolbar' }, tail, filterInput, iconButton('Refresh', ICON_REFRESH, load), matchInfo),
      command,
      pre);
    load();
  }

  // ---- the session

  async function connect() {
    reconnect.hidden = true;
    showMessage('Connecting…', null, false);
    const result = await api('POST', '/api/hosts/' + host.id + '/sessions', { kind: 'services', params: {} });
    if (disposed) return;
    if (!result.ok) {
      showMessage(errorText(result), null, true);
      reconnect.hidden = false;
      return;
    }
    ws = openSocket(result.data.id);
    ws.onmessage = (event) => {
      if (typeof event.data !== 'string') return;
      let reply;
      try { reply = JSON.parse(event.data); } catch (err) { return; }
      const waiting = pending.get(reply.id);
      if (!waiting) return;
      pending.delete(reply.id);
      waiting.resolve(reply);
    };
    ws.onopen = () => {
      showMessage('', null, false);
      reload();
    };
    ws.onclose = () => {
      if (disposed) return;
      for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
      pending.clear();
      showMessage('Not connected.', null, true);
      reconnect.hidden = false;
    };
  }
  reconnect.addEventListener('click', connect);

  pageSession = {
    dispose() {
      disposed = true;
      for (const waiting of pending.values()) waiting.reject(new Error('Not connected.'));
      pending.clear();
      if (ws) ws.close(1000);
    },
  };
  connect();
}

// ------------------------------------------------- Tunnels and Network (M14)

// A tunnel between two hosts (D-77) listens on 127.0.0.1 of its source host and reaches
// 127.0.0.1 of its destination; the server stores it and keeps it up. The pages here only
// show what the server says and send the person's choices: every rule (who may make one,
// which agents can serve it) is the server's, and what the page checks is a courtesy.

const TUNNEL_AGENT_FROM = '0.14.0'; // the first agent that serves `listen` and `rconn`
const TUNNEL_POLL_MS = 5000;
const HNCTL = '@hnctl'; // the "This computer (hnctl)" choice of the source cell: not a host

const networkHref = (hostId) => hostLink(hostId) + '/network';
const tunnelsHref = (hostId) => hostLink(hostId) + '/tunnels';
const validPort = (n) => Number.isInteger(n) && n >= 1 && n <= 65535;
const ucfirst = (text) => text.charAt(0).toUpperCase() + text.slice(1);

// A host that can be an end of a tunnel for this person: the role of a shell, and an agent
// that knows `listen`. An offline host still can: the tunnel waits for it.
function canTunnel(host) {
  return Boolean(host.can_shell && versionAtLeast(host.version, TUNNEL_AGENT_FROM));
}

// The Tunnel button on a host's row: the Add tunnel dialog with this host as the destination
// (the ⇄ in the dialog makes it the source). Only for a host the person can use right now.
function tunnelButton(host) {
  if (!host.online || !canTunnel(host)) return null;
  const b = h('button', { class: 'btn btn-small', type: 'button' }, icon(ICON_TUNNEL), 'Tunnel');
  b.addEventListener('click', (event) => {
    event.stopPropagation(); // not also the row's own link
    addTunnelDialog({ dst: host.id });
  });
  return b;
}

// ------------------------------------------------------------ the pages

// The Table · Graph switch of the Tunnels page: each view has its own hash so Back works.
function tunnelsViewSwitch(view) {
  const choice = (id, label, href) => {
    const b = button(label, 'btn btn-small', () => { location.hash = href; });
    b.setAttribute('aria-pressed', id === view ? 'true' : 'false');
    return b;
  };
  return h('span', { class: 'graph-switch' },
    choice('table', 'Table', '#/tunnels'),
    choice('graph', 'Graph', '#/tunnels?view=graph'));
}

// The sidebar's Tunnels page: Table (every tunnel headnode manages plus `hnctl forward` connections)
// or Graph (hosts joined by those tunnels, moved here from its own Network entry).
function renderTunnelsPage(data) {
  const box = h('div', {});
  const graph = /\?view=graph$/.test(location.hash);
  const lead = tunnelsViewSwitch(graph ? 'graph' : 'table');
  const ctrl = graph
    ? mountNetworkMap(box, { lead, initialTunnels: data })
    : mountTunnelList(box, { initial: data });
  const page = [
    pageHead('Tunnels',
      'A way from a port on one host to a port on another, kept up by the server. It listens on 127.0.0.1 of its source ' +
      'and reaches 127.0.0.1 of its destination. All its traffic goes through this server.',
      button('Add tunnel', 'btn btn-primary', () => addTunnelDialog({ onClose: ctrl.reload }))),
  ];
  if (!graph) page.push(h('div', { class: 'graph-bar' }, lead));
  page.push(box);
  return page;
}

// The Tunnels tab of a host: the tunnels that have this host at either end.
function renderHostTunnelsPage(host) {
  document.title = host.name + ' · headnode';
  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'tunnels'),
  ];
  if (!host.can_shell) {
    page.push(h('div', { class: 'notice' },
      'Tunnels need the same permission as a terminal (an operator of this host\'s group, or an administrator): ' +
      'a tunnel reaches whatever this host can reach on its own loopback.'));
    return page;
  }
  const box = h('div', {});
  const list = mountTunnelList(box, { hostId: host.id });
  const add = canTunnel(host)
    ? button('Add tunnel', 'btn btn-primary', () => addTunnelDialog({ dst: host.id, onClose: list.reload }))
    : h('div', { class: 'notice' }, 'The agent on this host is older than ' + TUNNEL_AGENT_FROM + ': update it to use it as an end of a tunnel.');
  page.push(h('div', { class: 'tunnel-bar' }, add), box);
  return page;
}

// Draws the tunnels into box now (when it has them) or when they arrive, and again every
// 5 seconds, until the page is left. Returns reload for what changes a tunnel from the page.
function mountTunnelList(box, { hostId = '', initial = null } = {}) {
  let disposed = false;
  let lastText = null; // what is drawn: an unchanged answer does not redraw (and lose a hover)
  const url = '/api/tunnels' + (hostId ? '?host=' + encodeURIComponent(hostId) : '');

  const draw = (data) => {
    // The minute is part of it because "3 minutes ago" changes without the data changing.
    const text = JSON.stringify(data) + '@' + Math.floor(Date.now() / 60000);
    if (text === lastText) return;
    lastText = text;
    box.replaceChildren(...tunnelListNodes(data, load));
  };
  async function load() {
    const result = await api('GET', url);
    if (disposed) return;
    if (!result.ok) {
      lastText = null;
      box.replaceChildren(h('div', { class: 'notice' }, errorText(result)));
      return;
    }
    draw(result.data);
  }

  if (initial) draw(initial); else load();
  const timer = setInterval(load, TUNNEL_POLL_MS);
  pageSession = {
    dispose() {
      disposed = true;
      clearInterval(timer);
    },
  };
  return { reload: load };
}

function tunnelListNodes(data, reload) {
  const tunnels = data.tunnels || [];
  const forwards = data.forwards || [];
  const active = tunnels.filter((t) => t.status === 'active').length;
  const nodes = [h('div', { class: 'pill' }, count(tunnels.length, 'tunnel', 'tunnels') + ' · ' + active + ' active')];
  if (tunnels.length === 0) {
    nodes.push(h('div', { class: 'empty small' }, 'No tunnels yet. Use "Add tunnel" to connect a port on one host to a port on another.'));
  } else {
    nodes.push(tunnelsTable(tunnels, reload));
  }
  // Not managed by headnode: the listener is on somebody's computer, so these exist only while
  // they carry a connection. Hidden when there are none.
  if (forwards.length > 0) {
    nodes.push(
      h('h2', {}, 'hnctl forwards'),
      h('p', { class: 'sub' }, 'Connections open right now through `hnctl forward` on a computer that is not a host. Headnode does not ' +
        'manage them: closing one ends its open connections, and the listener stays on that computer until its login is ended on the Profile page.'),
      forwardsTable(forwards, reload));
  }
  return nodes;
}

// What a tunnel is doing: a green dot and the number of connections while it is up, otherwise
// the server's own words (`waiting for db-01`, `error: bind: address already in use`).
function tunnelStatus(t) {
  if (t.status === 'active') {
    return h('span', {}, h('span', { class: 'dot' }), 'Active',
      t.connections > 0 ? h('span', { class: 'sub' }, ' · ' + count(t.connections, 'connection', 'connections')) : null);
  }
  const colour = { error: 'danger', stopped_at_host: 'warn' }[t.status] || 'sub';
  return h('span', { class: colour }, ucfirst(t.status_text));
}

function hostEnd(hostId, name, port) {
  return h('span', {}, h('a', { href: hostLink(hostId) }, name), ':' + port);
}

function tunnelsTable(tunnels, reload) {
  return h('table', { class: 'tunnels-table' },
    h('thead', {}, h('tr', {},
      h('th', {}, 'Tunnel'),
      h('th', {}, 'Note'),
      h('th', {}, 'Created by'),
      h('th', {}, 'Status'),
      h('th', {}, 'Since'),
      h('th', { class: 'col-act' }, ''))),
    h('tbody', {}, tunnels.map((t) => h('tr', { class: 'static' },
      h('td', {},
        h('div', { class: 'name' }, hostEnd(t.src_host, t.src_name, t.src_port), ' → ', hostEnd(t.dst_host, t.dst_name, t.dst_port)),
        h('div', { class: 'sub' }, t.expires_at
          ? (t.status === 'expired' ? 'Expired ' : 'Expires ') + new Date(t.expires_at).toLocaleString()
          : 'Never expires')),
      h('td', {}, t.can_change
        ? button(t.note || 'Add note', t.note ? 'link-button' : 'link-button sub', () => editTunnelNoteDialog(t, reload))
        : (t.note || h('span', { class: 'sub' }, '—'))),
      h('td', { class: 'sub' }, t.created_by_name),
      h('td', {}, tunnelStatus(t)),
      h('td', { class: 'sub' }, t.since ? relativeTime(t.since) : '—'),
      h('td', { class: 'col-act' }, tunnelActions(t, reload))))));
}

// Only for the tunnel's creator and administrators (can_change): the server refuses anyone else.
function tunnelActions(t, reload) {
  if (!t.can_change) return null;
  const actions = [];
  // Opens infra-node's "add a host" form already filled in: the machine's name, this server's loopback and
  // the port the tunnel listens on (deploy.md). Names in infra-node are lowercase, so normalize here too.
  const add = infraLink('/#/hosts/add?name=' + encodeURIComponent(String(t.dst_name || '').trim().toLowerCase()) +
    '&address=127.0.0.1&port=' + encodeURIComponent(t.src_port));
  if (add) {
    actions.push(h('a', { class: 'link-button', href: add, target: '_blank', rel: 'noopener noreferrer' }, 'Add to infra-node ↗'));
  }
  if (t.status === 'expired') {
    actions.push(iconOnly('Refresh tunnel', ICON_REFRESH, () => refreshTunnelDialog(t, reload)));
  } else if (t.state !== 'enabled') {
    actions.push(button('Enable', 'link-button', async () => {
      const result = await api('POST', '/api/tunnels/' + t.id + '/enable');
      if (!result.ok) messageDialog('Could not enable the tunnel', errorText(result));
      reload();
    }));
  }
  actions.push(iconOnly('Delete tunnel', ICON_DELETE, () => deleteTunnelDialog(t, reload), 'danger-text'));
  return h('div', { class: 'tunnel-actions' }, actions);
}

function expirySelect() {
  return h('select', { class: 'input' },
    h('option', { value: '1h' }, '1 hour'),
    h('option', { value: '8h', selected: '' }, '8 hours'),
    h('option', { value: '1d' }, '1 day'),
    h('option', { value: '7d' }, '7 days'),
    h('option', { value: 'never' }, 'Never'));
}

function refreshTunnelDialog(t, onClose) {
  const expires = expirySelect();
  openDialog({
    title: 'Refresh tunnel',
    fields: [
      h('p', {}, 'Choose a new lifetime for ', h('strong', {}, t.src_name + ':' + t.src_port + ' → ' + t.dst_name + ':' + t.dst_port), '.'),
      field('Expires after', expires),
    ],
    submitLabel: 'Refresh tunnel',
    onClose,
    onSubmit: async () => {
      const result = await api('POST', '/api/tunnels/' + t.id + '/refresh', { expires_in: expires.value });
      return result.ok ? null : errorText(result);
    },
  });
  expires.focus();
}

function editTunnelNoteDialog(t, onClose) {
  const note = h('input', { class: 'input', name: 'note', value: t.note, maxlength: '100', placeholder: 'What it is for, like "ssh for infra-node"' });
  openDialog({
    title: 'Note for the tunnel',
    fields: [field('Note', note)],
    submitLabel: 'Save',
    onClose,
    onSubmit: async () => {
      const result = await api('PATCH', '/api/tunnels/' + t.id, { note: note.value });
      return result.ok ? null : errorText(result);
    },
  });
  note.focus();
}

function deleteTunnelDialog(t, onClose) {
  confirmDialog({
    title: 'Delete tunnel',
    message: 'Delete the tunnel ' + t.src_name + ':' + t.src_port + ' → ' + t.dst_name + ':' + t.dst_port + '? ' +
      'Its open connections end at once and the port on ' + t.src_name + ' is free again.',
    confirmLabel: 'Delete tunnel',
    onClose,
    onConfirm: () => api('DELETE', '/api/tunnels/' + t.id),
  });
}

function forwardsTable(forwards, reload) {
  return h('table', {},
    h('thead', {}, h('tr', {},
      h('th', {}, 'User'),
      h('th', {}, 'Host'),
      h('th', {}, 'Target'),
      h('th', {}, 'Connections'),
      h('th', { class: 'col-act' }, ''))),
    h('tbody', {}, forwards.map((f) => h('tr', { class: 'static' },
      h('td', {}, f.user),
      h('td', {}, h('a', { href: hostLink(f.host_id) }, f.host_name)),
      h('td', { class: 'mono' }, f.target),
      h('td', { class: 'num' }, String(f.connections)),
      h('td', { class: 'col-act' }, button('Close', 'link-button danger-text', () => closeForwardDialog(f, reload)))))));
}

function closeForwardDialog(f, onClose) {
  confirmDialog({
    title: 'Close connections',
    message: 'End the ' + count(f.connections, 'open connection', 'open connections') + ' of ' + f.user + '\'s `hnctl forward` to ' +
      f.host_name + ' (' + f.target + ')? The listener stays on their computer, so a new connection can still be made.',
    confirmLabel: 'Close connections',
    onClose,
    onConfirm: () => api('DELETE', '/api/tunnels/forwards?login=' + f.login_id +
      '&host=' + encodeURIComponent(f.host_id) + '&target=' + encodeURIComponent(f.target)),
  });
}

// ------------------------------------------------------ Add tunnel dialog

// A Source cell and a Destination cell, a ⇄ between them that swaps the two, and when to stop.
// The address is always 127.0.0.1 (D-35), so it is shown and not asked. `dst` / `dstPort` fill
// the destination (from a host's row or its Network tab). Choosing "This computer (hnctl)" as
// the source turns the dialog into the command to copy: hnctl itself does not change.
async function addTunnelDialog({ src = '', dst = '', dstPort = '', onClose = null } = {}) {
  const [hosts, existing] = await Promise.all([loadList('/api/hosts'), loadList('/api/tunnels')]);
  if (!hosts || !existing) return;
  const usable = hosts.filter((host) => host.can_shell);
  if (usable.length === 0) {
    messageDialog('No hosts to use', 'A tunnel needs the role of an operator (or administrator) on both of its hosts.');
    return;
  }
  const byId = new Map(usable.map((host) => [host.id, host]));
  const tooOld = (host) => !versionAtLeast(host.version, TUNNEL_AGENT_FROM);

  const hostOptions = (withHnctl) => [
    h('option', { value: '' }, 'Choose a host…'),
    usable.map((host) => h('option', { value: host.id, disabled: tooOld(host) ? '' : null },
      host.name + (tooOld(host) ? ' (update the agent)' : ''))),
    withHnctl ? h('option', { value: HNCTL }, 'This computer (hnctl)') : null,
  ];
  const portBox = (listId) => h('input', {
    class: 'input', type: 'number', min: '1', max: '65535', inputmode: 'numeric', list: listId, placeholder: '1–65535',
  });

  const srcHost = h('select', { class: 'input', 'aria-label': 'Source host' }, hostOptions(true));
  const dstHost = h('select', { class: 'input', 'aria-label': 'Destination host' }, hostOptions(false));
  const srcPort = portBox('tunnel-src-ports');
  const dstPortBox = portBox('tunnel-dst-ports');
  const dstSuggestions = h('datalist', { id: 'tunnel-dst-ports' });
  const srcPortLabel = h('span', {}, 'Port');
  const srcNote = h('p', { class: 'sub' });
  const srcHint = h('p', { class: 'warn' });
  const hnctlBox = h('div', {});
  const expires = expirySelect();
  const note = h('input', { class: 'input', maxlength: '100', placeholder: 'Optional: what it is for, like "ssh for infra-node"' });
  const stopFields = h('div', {}, field('Expires after', expires), field('Note', note));

  srcHost.value = byId.has(src) ? src : '';
  dstHost.value = byId.has(dst) ? dst : '';
  dstPortBox.value = dstPort === '' ? '' : String(dstPort);

  const swap = button('⇄', 'btn tunnel-swap', () => {
    if (srcHost.value === HNCTL) return; // this computer is never a destination
    [srcHost.value, dstHost.value] = [dstHost.value, srcHost.value];
    [srcPort.value, dstPortBox.value] = [dstPortBox.value, srcPort.value];
    sync();
  });
  swap.title = 'Swap source and destination';
  swap.setAttribute('aria-label', 'Swap source and destination');

  // The ports of the destination that a tunnel can reach: TCP, on the host's loopback or on all
  // its addresses (a port bound to one address only is not on 127.0.0.1), and not a tunnel's own.
  function suggestPorts() {
    const host = byId.get(dstHost.value);
    const seen = new Set();
    const ports = host ? (host.listeners || []).filter((l) => l.proto === 'tcp' && l.reach !== 'address' && !l.tunnel) : [];
    dstSuggestions.replaceChildren(...ports.filter((l) => !seen.has(l.port) && seen.add(l.port))
      .map((l) => h('option', { value: String(l.port) }, l.name || '')));
  }

  // A clash is seen here, before Create (the server refuses it anyway).
  function sourceClash() {
    const host = byId.get(srcHost.value);
    const port = Number(srcPort.value);
    if (!host || !validPort(port)) return '';
    if (existing.tunnels.some((t) => t.src_host === host.id && t.src_port === port)) {
      return 'Port ' + port + ' on ' + host.name + ' is already used by another tunnel.';
    }
    const l = (host.listeners || []).find((x) => x.proto === 'tcp' && x.port === port && x.reach !== 'address');
    if (l) return 'Port ' + port + ' on ' + host.name + ' is in use' + (l.name ? ' by ' + l.name : '') + '.';
    return '';
  }

  function hnctlCommand() {
    const host = byId.get(dstHost.value);
    const local = Number(srcPort.value);
    const remote = Number(dstPortBox.value);
    if (!host || !validPort(local) || !validPort(remote)) return '';
    // A name is easier to read; an id when the name has odd characters or two hosts share it.
    const unique = hosts.filter((x) => x.name.toLowerCase() === host.name.toLowerCase()).length === 1;
    const ref = unique && /^[A-Za-z0-9._-]+$/.test(host.name) ? host.name : host.id;
    return 'hnctl forward ' + local + ':' + ref + ':127.0.0.1:' + remote;
  }

  let ui = null; // the dialog, once it is open: sync renames its button
  function sync() {
    const hnctl = srcHost.value === HNCTL;
    suggestPorts();
    swap.disabled = hnctl;
    stopFields.hidden = hnctl;
    hnctlBox.hidden = !hnctl;
    srcPortLabel.textContent = hnctl ? 'Local port' : 'Port';
    srcNote.textContent = hnctl
      ? 'The port hnctl listens on, on 127.0.0.1 of your computer.'
      : 'Listens on 127.0.0.1 of this host: only programs on it can connect.';
    srcHint.textContent = hnctl ? '' : sourceClash();
    if (hnctl) {
      const command = hnctlCommand();
      // replaceChildren does not unpack arrays, so the nodes are spread (see openDialog).
      hnctlBox.replaceChildren(...(command
        ? [h('p', {}, 'Run this on your computer:'), commandBlock(command),
          h('p', { class: 'sub' }, 'It stays on your computer and headnode does not manage it: while it carries a connection it shows ' +
            'under "hnctl forwards" on the Tunnels page.')]
        : [h('p', { class: 'sub' }, 'Choose the destination host and both ports to get the command.')]));
    }
    if (ui) ui.submit.textContent = hnctl ? 'Done' : 'Create tunnel';
  }
  for (const control of [srcHost, dstHost, srcPort, dstPortBox]) {
    control.addEventListener('input', sync);
    control.addEventListener('change', sync);
  }

  const arrowCell = h('div', { class: 'tunnel-middle' }, swap);
  ui = openDialog({
    title: 'Add tunnel',
    fields: [
      h('div', { class: 'tunnel-cells' },
        h('div', {},
          h('h3', { class: 'command-title' }, 'Source'),
          field('Host', srcHost),
          h('label', { class: 'field' }, srcPortLabel, srcPort),
          srcNote, srcHint),
        arrowCell,
        h('div', {},
          h('h3', { class: 'command-title' }, 'Destination'),
          field('Host', dstHost),
          field('Port', dstPortBox),
          h('p', { class: 'sub' }, 'Connects to 127.0.0.1 of this host.'),
          dstSuggestions,
          h('datalist', { id: 'tunnel-src-ports' }))),
      hnctlBox,
      stopFields,
    ],
    submitLabel: 'Create tunnel',
    onClose,
    onSubmit: async () => {
      if (srcHost.value === HNCTL) return null; // the command was all there was
      if (!srcHost.value || !dstHost.value) return 'Choose a source and a destination host.';
      const a = Number(srcPort.value);
      const b = Number(dstPortBox.value);
      if (!validPort(a) || !validPort(b)) return 'Both ports must be numbers from 1 to 65535.';
      const result = await api('POST', '/api/tunnels', {
        src_host: srcHost.value, src_port: a, dst_host: dstHost.value, dst_port: b,
        expires_in: expires.value, note: note.value,
      });
      return result.ok ? null : errorText(result);
    },
  });
  sync();
}

// ------------------------------------------------------------ Network tab

// What a host listens on, and which of it a tunnel can reach. It is drawn once per visit with a
// Refresh button, like Docker: the Overview is redrawn every 2 seconds, which a table with
// buttons cannot be. The ports come from the agent's heartbeat (M14, D-77): what the machine
// itself knows. Whether a router or a cloud firewall lets the internet in is outside the host,
// and headnode does not scan to find out.
function renderNetworkPage(host) {
  document.title = host.name + ' · headnode';
  const page = [
    h('a', { class: 'back', href: '#/hosts' }, '← Hosts'),
    pageHead(host.name, null),
    h('div', { class: 'status' }, statusText(host)),
    hostTabs(host, 'network'),
  ];
  if (!host.can_shell) {
    page.push(h('div', { class: 'notice' },
      'The ports a host listens on say which services run there, so they need the same permission as a terminal ' +
      '(an operator of this host\'s group, or an administrator).'));
    return page;
  }
  const box = h('div', {});
  // List is the tab as it was; Graph is the same page with ?view=graph (M18 Part 5, D-100).
  const graph = /\?view=graph$/.test(location.hash);
  const lead = networkViewSwitch(host, graph ? 'graph' : 'list');
  if (graph) {
    page.push(box);
    mountHostGraph(host, box, lead);
  } else {
    page.push(h('div', { class: 'graph-bar' }, lead), box);
    mountNetwork(host, box);
  }
  return page;
}

function mountNetwork(first, box) {
  let host = first;
  let filter = 'all'; // all | network | host
  let disposed = false;
  const old = !versionAtLeast(host.version, TUNNEL_AGENT_FROM);

  const filterSelect = h('select', { class: 'input input-small', 'aria-label': 'Show' },
    h('option', { value: 'all' }, 'All'),
    h('option', { value: 'network' }, 'Network'),
    h('option', { value: 'host' }, 'Host only'));
  filterSelect.addEventListener('change', () => { filter = filterSelect.value; draw(); });

  function reachCell(l) {
    if (l.reach === 'host') return 'Host only';
    if (l.reach === 'network') return h('span', { class: 'warn' }, 'Network');
    return 'Only ' + l.addr;
  }

  // What this port is for, as far as anyone knows: the admin's label first, and under it what the port
  // number is usually used for (never given as a fact). An admin clicks directly in the Label column
  // to set or change it (D-103). A headnode tunnel has neither.
  function labelCell(l) {
    if (l.tunnel) return h('td', {}, h('span', { class: 'sub' }, '—'));
    const label = portLabelOf(host, l.proto, l.port);
    const hint = portHint(l.proto, l.port);
    const open = () => labelDialog(l.proto, l.port);
    if (isAdmin()) {
      return h('td', {},
        label ? button(label, 'tag', open) : button('Add label', 'link-button sub', open),
        hint ? h('div', { class: 'sub' }, hint) : null);
    }
    if (!label && !hint) return h('td', {}, h('span', { class: 'sub' }, '—'));
    return h('td', {}, label ? h('span', { class: 'tag' }, label) : null, hint ? h('div', { class: 'sub' }, hint) : null);
  }

  // The label dialog (D-103): an admin names a port, or removes the name. The page is static, so it
  // reads the host again when the dialog has closed.
  function labelDialog(proto, port) {
    const current = portLabelOf(host, proto, port);
    const input = h('input', { class: 'input', type: 'text', maxlength: '40', value: current, placeholder: 'for example orchestra-node', autocomplete: 'off' });
    const path = '/api/hosts/' + host.id + '/port-labels/' + proto + '/' + port;
    const fields = [
      h('p', { class: 'sub' }, 'Port ' + port + '/' + proto + ' on ' + host.name + '. The name is shown to everyone who can see this host\'s ports. ' +
        'The agent cannot tell what a port is for when the program belongs to another account, so this is where you say it.'),
      field('Label (up to 40 characters)', input),
    ];
    let dialog = null; // set below; the button only uses it when it is clicked
    if (current) {
      const remove = button('Remove label', 'btn btn-danger btn-small', async () => {
        remove.disabled = true;
        const result = await api('DELETE', path);
        if (result.ok) {
          dialog.submit.closest('dialog').close();
        } else {
          remove.disabled = false;
          messageDialog('Could not remove the label', errorText(result));
        }
      });
      fields.push(h('div', { class: 'profile-actions' }, remove));
    }
    dialog = openDialog({
      title: 'Label port ' + port + '/' + proto,
      fields,
      submitLabel: 'Save',
      onClose: reload,
      onSubmit: async () => {
        const label = input.value.trim();
        if (!label) return 'Type a label' + (current ? ', or use Remove label.' : '.');
        const result = await api('PUT', path, { label });
        return result.ok ? null : errorText(result);
      },
    });
    input.focus();
  }

  function draw() {
    const info = host.info || {};
    const ips = info.lan_ips || [];
    const all = host.listeners || [];
    const shown = all.filter((l) => filter === 'all' || (filter === 'host') === (l.reach === 'host'));
    const nodes = [
      h('h2', {}, 'Addresses'),
      h('dl', { class: 'facts' },
        h('dt', {}, 'LAN'), h('dd', {}, ips.length > 0 ? ips.join(', ') : '—'),
        h('dt', {}, 'WAN'), h('dd', {}, host.wan_addr || '—')),
      h('h2', {}, 'Listening ports'),
      h('div', { class: 'docker-bar' }, filterSelect, iconButton('Refresh', ICON_REFRESH, reload)),
    ];
    if (!host.online) {
      nodes.push(h('div', { class: 'notice' }, 'Host offline: its ports are not known now.'));
    } else if (old) {
      nodes.push(h('div', { class: 'notice' }, 'This agent is older than ' + TUNNEL_AGENT_FROM + ' and does not report its listening ports. Update it.'));
    } else if (shown.length === 0) {
      nodes.push(h('div', { class: 'empty small' }, all.length === 0 ? 'No listening ports reported yet.' : 'No ports match this filter.'));
    } else {
      nodes.push(
        h('table', {},
          h('thead', {}, h('tr', {},
            h('th', {}, 'Port'), h('th', {}, 'Protocol'), h('th', {}, 'Address'), h('th', {}, 'Process'), h('th', {}, 'Label'),
            h('th', {}, 'Reachable from'), h('th', { class: 'col-act' }, ''))),
          h('tbody', {}, shown.map((l) => h('tr', { class: 'static' },
            h('td', { class: 'num name' }, String(l.port)),
            h('td', { class: 'sub' }, l.proto.toUpperCase()),
            h('td', { class: 'mono' }, l.addr),
            h('td', {}, l.tunnel ? h('span', { class: 'tag' }, 'headnode tunnel') : (l.name || h('span', { class: 'sub' }, '—'))),
            labelCell(l),
            h('td', {}, reachCell(l)),
            // A tunnel dials 127.0.0.1, so it reaches a TCP port on the loopback or on every address.
            h('td', { class: 'col-act' }, l.proto === 'tcp' && l.reach !== 'address' && !l.tunnel && canTunnel(host)
              ? button('Tunnel to it', 'btn btn-small', () => addTunnelDialog({ dst: host.id, dstPort: l.port }))
              : null))))),
        h('p', { class: 'sub' }, '"Network" means reachable from the host\'s own networks: a router or a cloud firewall may still ' +
          'block it from outside. The names come from the process list, which the agent can read only for its own account\'s ' +
          'programs, so a port can be listed without one. The label is what an admin says the port is for' +
          (isAdmin() ? ' (click in the Label column to set it)' : '') + '; the grey text under it is only what that number is usually used for.'));
    }

    // A label stays when its port closes, so it is ready when the app comes back. Listed here too, or an admin
    // could never remove a label of a port that is not open now.
    const openKeys = new Set(all.map((l) => l.proto + ':' + l.port));
    const idle = (host.port_labels || []).filter((l) => !openKeys.has(l.proto + ':' + l.port));
    if (idle.length > 0) {
      nodes.push(
        h('h2', {}, 'Labelled, not open now'),
        h('div', { class: 'net-chips' }, idle.map((l) => {
          const text = l.port + '/' + l.proto + ' · ' + l.label;
          return h('span', { class: 'net-chip' }, isAdmin()
            ? button(text, 'link-button mono', () => labelDialog(l.proto, l.port))
            : h('span', { class: 'mono' }, text));
        })));
    }
    box.replaceChildren(...nodes);
  }

  async function reload() {
    const result = await api('GET', '/api/hosts/' + host.id);
    if (disposed) return;
    if (!result.ok) {
      messageDialog('Could not refresh', errorText(result));
      return;
    }
    host = result.data;
    draw();
  }

  draw();
  pageSession = { dispose() { disposed = true; } };
}

// ------------------------------------------------------------- Network graphs (M18 Part 5)

// Two graphs drawn by Cytoscape.js (D-100, D-101): the sidebar's Network page (the hosts you can see,
// joined by tunnels) and the Graph mode of a host's Network tab (that host with its Docker, its ports,
// its Watched services and its tunnels). A line is only ever a thing headnode knows for certain (D-96):
// a tunnel, a Docker network, a published port or a service. Never a guess about who can reach whom.

// The library is a big file that only these two views need, so it is added to the page when the first
// graph is opened, not for every visit (D-101). It is served by headnode itself (start.sh fetches it).
let cytoscapeLoading = null;
function loadCytoscape() {
  if (window.cytoscape) return Promise.resolve(window.cytoscape);
  if (!cytoscapeLoading) {
    cytoscapeLoading = new Promise((resolve, reject) => {
      const script = h('script', { src: '/vendor/cytoscape/cytoscape.min.js' });
      script.onload = () => (window.cytoscape ? resolve(window.cytoscape) : reject(new Error('Cytoscape did not start')));
      script.onerror = () => {
        script.remove();
        reject(new Error('Cytoscape could not be loaded'));
      };
      document.head.append(script);
    }).catch((err) => {
      cytoscapeLoading = null; // a later visit may try again, after start.sh has fetched the file
      throw err;
    });
  }
  return cytoscapeLoading;
}

const GRAPH_MISSING = 'The graph library is missing on this server. Run start.sh again (it downloads Cytoscape.js), ' +
  'then open this page again.';

// The page's own colours, read from its CSS tokens at draw time: Cytoscape styles take colour values,
// not var(--x), and reading them here is what makes the dark and the light theme both work.
function graphColors() {
  const css = getComputedStyle(document.documentElement);
  const token = (name) => css.getPropertyValue(name).trim();
  return {
    bg: token('--bg'), bgActive: token('--bg-active'), border: token('--border-input'), borderHover: token('--border-hover'),
    text: token('--text'), muted: token('--text-muted'), accent: token('--accent'), ok: token('--ok'),
    warn: token('--warn-text'), danger: token('--danger'), font: token('--font'),
  };
}

// Server/machine icon as a data URL for Cytoscape host nodes (CSP img-src allows data:).
// Explicit 128x128 size + contain prevents SVG rasterization from clipping or blurring on canvas,
// and encodeURIComponent keeps hex colors (#…) from being read as a URL fragment.
function hostNodeIcon(stroke, fill, dashed = false) {
  const dash = dashed ? ' stroke-dasharray="3 2"' : '';
  const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 24 24" fill="none">' +
    '<rect x="2.5" y="3.5" width="19" height="7" rx="1.8" fill="' + fill + '" stroke="' + stroke + '" stroke-width="1.8"' + dash + '/>' +
    '<rect x="2.5" y="13.5" width="19" height="7" rx="1.8" fill="' + fill + '" stroke="' + stroke + '" stroke-width="1.8"' + dash + '/>' +
    '<circle cx="6.2" cy="7" r="1.1" fill="' + stroke + '"/>' +
    '<circle cx="6.2" cy="17" r="1.1" fill="' + stroke + '"/>' +
    '<line x1="9.5" y1="7" x2="17.5" y2="7" stroke="' + stroke + '" stroke-width="1.8" stroke-linecap="round"/>' +
    '<line x1="9.5" y1="17" x2="17.5" y2="17" stroke="' + stroke + '" stroke-width="1.8" stroke-linecap="round"/>' +
    '</svg>';
  return 'data:image/svg+xml;utf8,' + encodeURIComponent(svg);
}

function graphStyle(c) {
  return [
    { selector: 'node', style: {
      label: 'data(label)', color: c.text, 'font-family': c.font, 'font-size': 11,
      'text-valign': 'bottom', 'text-margin-y': 5, 'text-wrap': 'ellipsis', 'text-max-width': 120,
      'background-color': c.bg, 'border-width': 2, 'border-color': c.border, width: 24, height: 24,
    } },
    // Draw the machine icon directly without an outer wrapper box.
    { selector: 'node.host', style: {
      shape: 'rectangle', width: 36, height: 36, 'font-size': 12, 'font-weight': 'bold',
      'background-opacity': 0, 'border-width': 0,
      'background-fit': 'contain', 'background-width': '100%', 'background-height': '100%',
      'background-position-x': '50%', 'background-position-y': '50%', 'background-repeat': 'no-repeat',
    } },
    { selector: 'node.remote', style: { width: 30, height: 30 } },
    { selector: 'node.online', style: { 'background-image': hostNodeIcon(c.ok, c.bg, false) } },
    { selector: 'node.offline', style: { color: c.muted, 'background-image': hostNodeIcon(c.muted, c.bgActive, true) } },
    // A Compose project: a compound node that holds its containers.
    { selector: 'node.project', style: {
      shape: 'round-rectangle', 'background-color': c.bgActive, 'background-opacity': 0.5, 'border-style': 'dashed',
      'border-color': c.borderHover, 'border-width': 1, 'text-valign': 'top', 'text-margin-y': -6, color: c.muted, padding: 16,
    } },
    { selector: 'node.container', style: { shape: 'round-rectangle', 'border-color': c.ok } },
    { selector: 'node.container.stopped', style: { 'border-color': c.muted, opacity: 0.45 } },
    { selector: 'node.network', style: { shape: 'ellipse', 'background-color': c.bgActive, 'border-color': c.accent } },
    // Internal: no route out of the host, so it is drawn in the warning colour with a dashed border.
    { selector: 'node.network.internal', style: { 'border-style': 'dashed', 'border-color': c.warn } },
    { selector: 'node.port', style: { shape: 'hexagon', width: 20, height: 20, 'font-size': 10 } },
    { selector: 'node.port.exposed', style: { 'border-color': c.warn } },
    { selector: 'node.port.hostonly', style: { 'border-color': c.ok } },
    // A loopback listener of the host (D-103): drawn, but quieter than what is open to the network.
    { selector: 'node.port.quiet', style: { opacity: 0.55, 'border-style': 'dashed' } },
    { selector: 'node.service', style: { shape: 'tag', 'border-color': c.accent } },
    { selector: 'node.service.down', style: { 'border-color': c.danger, 'background-color': c.danger } },
    { selector: 'edge', style: {
      width: 1.2, 'line-color': c.borderHover, 'curve-style': 'bezier',
      'target-arrow-color': c.borderHover, 'target-arrow-shape': 'none', 'arrow-scale': 0.9,
    } },
    { selector: 'edge.directed', style: { 'target-arrow-shape': 'triangle', width: 1.6 } },
    { selector: 'edge[label]', style: {
      label: 'data(label)', 'font-family': c.font, 'font-size': 10, color: c.muted, 'text-rotation': 'autorotate',
      'text-background-color': c.bg, 'text-background-opacity': 1, 'text-background-padding': 2,
    } },
    { selector: 'edge.inactive', style: { 'line-style': 'dashed', opacity: 0.6 } },
    { selector: '.focus', style: { 'border-width': 3, 'border-color': c.accent } },
    { selector: 'node.host.focus', style: { 'border-width': 0, 'underlay-color': c.accent, 'underlay-opacity': 0.25, 'underlay-padding': 6, 'underlay-shape': 'round-rectangle' } },
    { selector: '.dim', style: { opacity: 0.15 } },
  ];
}

// The card under the mouse: a title and label/value rows, built with h() like the rest of the page.
// The rows are spread into the list, not nested in it: replaceChildren() turns a nested array into
// text ("[object HTMLDivElement]"), and it only takes elements and strings.
// A row's value may be a string or a number; an empty one hides the row, so a card only shows what the
// host reported.
function graphCardNodes(tip) {
  const rows = (tip.rows || []).filter((row) => row && row[1] != null && row[1] !== '');
  return [
    h('div', { class: 'graph-card-title' }, tip.title),
    ...rows.map(([label, value]) => h('div', { class: 'graph-card-row' }, h('span', {}, label), h('span', {}, String(value)))),
  ];
}

// The one function both graphs share. It puts a bar (the caller's `lead` buttons and Fit) and a box into
// `box`, and draws `elements` in it with the library's own force layout, run once. Pan, zoom, pinch and
// drag are the library's. Nothing is remembered: positions are not saved, and a new draw lays out again.
// `box` must be on the page already (Cytoscape measures it). Each element's data.tip is what its card shows.
function createGraph(cytoscape, box, { lead = [], elements, onTap, onDoubleTap }) {
  const canvas = h('div', { class: 'graph-canvas' });
  const card = h('div', { class: 'graph-card', hidden: '' });
  const wrap = h('div', { class: 'graph-wrap' }, canvas, card);
  const fit = button('Fit', 'btn btn-small', () => cy.fit(undefined, 30));
  box.replaceChildren(h('div', { class: 'graph-bar' }, lead, fit), wrap);

  const cy = cytoscape({
    container: canvas,
    elements,
    style: graphStyle(graphColors()),
    layout: { name: 'cose', animate: false, padding: 30, nodeRepulsion: 9000, idealEdgeLength: 90, nodeDimensionsIncludeLabels: true },
    minZoom: 0.2, maxZoom: 3, wheelSensitivity: 1,
    boxSelectionEnabled: false, autounselectify: true,
  });

  // The card follows the mouse, and stays inside the box. Its position is set through the DOM, not a
  // style attribute: the Content-Security-Policy allows that (design.md, D-19).
  const place = (event) => {
    if (card.hidden || !event.originalEvent) return;
    const rect = wrap.getBoundingClientRect();
    const x = event.originalEvent.clientX - rect.left;
    const y = event.originalEvent.clientY - rect.top;
    card.style.left = Math.max(4, Math.min(x + 14, rect.width - card.offsetWidth - 4)) + 'px';
    card.style.top = Math.max(4, Math.min(y + 14, rect.height - card.offsetHeight - 4)) + 'px';
  };
  cy.on('mouseover', 'node, edge', (event) => {
    const tip = event.target.data('tip');
    if (!tip) return;
    card.replaceChildren(...graphCardNodes(tip));
    card.hidden = false;
    place(event);
    canvas.style.cursor = event.target.hasClass('go') ? 'pointer' : '';
  });
  cy.on('mousemove', 'node, edge', place);
  cy.on('mouseout', 'node, edge', () => { card.hidden = true; canvas.style.cursor = ''; });
  cy.on('grab viewport', () => { card.hidden = true; }); // while a node is dragged or the view moves

  // Click on a node, or on the background (target is the core then). A second click on the same node
  // within 350 ms is a double click: the library has no event for it, and it is two lines here.
  let last = { id: null, at: 0 };
  cy.on('tap', (event) => {
    if (event.target === cy) {
      if (onTap) onTap(null);
      return;
    }
    if (!event.target.isNode()) return;
    const node = event.target;
    const now = Date.now();
    const double = last.id === node.id() && now - last.at < 350;
    last = { id: node.id(), at: now };
    if (double && onDoubleTap) onDoubleTap(node);
    else if (onTap) onTap(node);
  });

  // Highlight a node's neighbours (and, for a project, what its containers touch); everything else dims.
  // A neighbour's parent project is kept lit, or the box around a lit container would fade out.
  const focus = (node) => {
    cy.elements().removeClass('dim focus');
    if (!node) return;
    const own = node.isParent() ? node.union(node.descendants()) : node;
    const near = own.closedNeighborhood();
    cy.elements().not(near.union(near.ancestors())).addClass('dim');
    node.addClass('focus');
  };

  // The theme can change while the page is open: read the tokens again.
  const scheme = window.matchMedia('(prefers-color-scheme: dark)');
  const restyle = () => cy.style(graphStyle(graphColors()));
  scheme.addEventListener('change', restyle);

  return {
    focus,
    destroy() {
      scheme.removeEventListener('change', restyle);
      cy.destroy();
    },
  };
}

// What the hover card of a host says (D-103). `alerts` is null when the list could not be read, and
// then the count is a dash rather than a 0 that would look like "all is well".
// There is no "online since" in what the server sends (only the machine's uptime from the heartbeat,
// and when the host was last seen), so the card says "Host uptime" and does not make a time up.
// A field the host did not send gives an empty value, and graphCardNodes() leaves that row out.
function hostTip(host, { tunnels = [], alerts = null } = {}) {
  const hb = host.heartbeat;
  let open = '—';
  if (alerts) open = String(alerts.filter((a) => a.host === host.id && a.severity !== 'info').length);
  let listening;
  if (!host.can_shell) {
    listening = 'not shown to you';
  } else if (!host.online) {
    listening = 'not known: offline';
  } else if (!versionAtLeast(host.version, TUNNEL_AGENT_FROM)) {
    listening = 'not reported: old agent';
  } else {
    // One port is one entry whatever its address families; a port on the loopback and on every address
    // counts as open to the network, as the graph draws it.
    const reachOfPort = new Map();
    for (const l of host.listeners || []) {
      if (l.tunnel) continue;
      const key = l.proto + ':' + l.port;
      const rank = { network: 3, address: 2, host: 1 };
      if (!reachOfPort.has(key) || rank[l.reach] > rank[reachOfPort.get(key)]) reachOfPort.set(key, l.reach);
    }
    const per = { network: 0, host: 0, address: 0 };
    for (const reach of reachOfPort.values()) per[reach] += 1;
    listening = reachOfPort.size === 0
      ? '0'
      : [per.network ? per.network + ' open to the network' : '', per.host ? per.host + ' host only' : '',
        per.address ? per.address + ' on one address' : ''].filter(Boolean).join(' · ');
  }
  const out = tunnels.filter((t) => t.src_host === host.id).length;
  const inn = tunnels.filter((t) => t.dst_host === host.id).length;
  return {
    title: host.name + (host.online ? '' : ' (offline)'),
    rows: [
      ['OS', [host.os, host.arch].filter(Boolean).join(' ')],
      ['Agent', host.version + (host.update_available ? ' (update available)' : '')],
      host.online
        ? ['Host uptime', hb ? formatDuration(hb.uptime_sec) : '']
        : ['Last seen', host.last_seen_at ? relativeTime(host.last_seen_at) : 'never connected'],
      ['CPU', host.online && hb ? Math.round(hb.cpu_percent) + '%' : ''],
      ['Memory', host.online && hb && hb.mem_total > 0 ? percent(hb.mem_used, hb.mem_total) + '% of ' + formatBytes(hb.mem_total) : ''],
      ['Disk', host.online && hb && hb.disk_total > 0 ? percent(hb.disk_used, hb.disk_total) + '% of ' + formatBytes(hb.disk_total) : ''],
      ['Ports', listening],
      ['Open alerts', open],
      ['Tunnels', 'out ' + out + ' · in ' + inn],
    ],
  };
}

// The hover card of a port, from every place a port is drawn (a listener of the host, a port Docker
// publishes). Each caller gives what it knows and the rest stays empty, so the card never says more
// than the host sent. `tunnels` are those of this host; the ones that end at this port, or that
// listen on it, are named (a tunnel is TCP).
//   host, proto, port   which port           addrs     the addresses it is bound to
//   reach               a label of reachOf   process   the name the agent could read, or ''
//   container, inner    the container that publishes it and the port inside it
function portTip({ host, proto, port, addrs, reach, process = '', container = '', inner = '', tunnels = [] }) {
  const using = proto === 'tcp'
    ? tunnels.filter((t) => (t.dst_host === host.id && t.dst_port === Number(port)) || (t.src_host === host.id && t.src_port === Number(port)))
    : [];
  return {
    title: 'Port ' + port + '/' + proto + (container ? ' → ' + container : ' on the host'),
    rows: [
      ['Label', portLabelOf(host, proto, port)],
      ['Hint', portHint(proto, port)],
      ['Reach', reach],
      ['Bound to', (addrs || []).join(', ')],
      ['Process', process],
      ['Published by', container],
      ['Container port', inner],
      ['Tunnels', using.map((t) => t.src_name + ':' + t.src_port + ' → ' + t.dst_name + ':' + t.dst_port).join(', ')],
    ],
  };
}

function tunnelTip(t) {
  return {
    title: t.src_name + ':' + t.src_port + ' → ' + t.dst_name + ':' + t.dst_port,
    rows: [
      ['State', ucfirst(t.status_text || t.status)],
      ['Connections', t.status === 'active' ? String(t.connections) : ''],
      ['Created by', t.created_by_name],
      ['Note', t.note],
    ],
  };
}

// A bar with the caller's buttons and one line of words: what the graph shows when it has no graph.
function graphMessage(box, lead, text) {
  box.replaceChildren(h('div', { class: 'graph-bar' }, lead), h('div', { class: 'notice' }, text));
}

// ----- the Tunnels page's Graph view: hosts, and the tunnels between them

function mountNetworkMap(box, { lead = null, initialTunnels = null } = {}) {
  let disposed = false;
  let graph = null;
  let drawing = 0; // a slow answer for an older draw is dropped
  const bar = [lead, iconButton('Refresh', ICON_REFRESH, () => draw(false))].filter(Boolean);

  async function draw(useGiven) {
    const mine = ++drawing;
    const [hostsRes, tunnelsRes, alertsRes, cytoscape] = await Promise.all([
      api('GET', '/api/hosts'),
      useGiven && initialTunnels ? { ok: true, data: initialTunnels } : api('GET', '/api/tunnels'),
      api('GET', '/api/alerts'),
      loadCytoscape().catch(() => null),
    ]);
    if (disposed || mine !== drawing) return;
    if (graph) {
      graph.destroy();
      graph = null;
    }
    if (!hostsRes.ok) return graphMessage(box, bar, errorText(hostsRes));
    const hosts = hostsRes.data;
    if (hosts.length === 0) return graphMessage(box, bar, 'No hosts yet.');
    if (!cytoscape) return graphMessage(box, bar, GRAPH_MISSING);

    // The server only lists tunnels the person may see, and these hosts are only the ones they may see.
    // A tunnel whose other end is not in that list is not drawn at all (D-100): not even as a lone line.
    const visible = new Set(hosts.map((host) => host.id));
    const tunnels = (tunnelsRes.ok ? tunnelsRes.data.tunnels || [] : []).filter((t) => visible.has(t.src_host) && visible.has(t.dst_host));
    const alerts = alertsRes.ok ? alertsRes.data : null;

    const elements = hosts.map((host) => ({
      group: 'nodes',
      data: { id: 'h:' + host.id, label: host.name, hostId: host.id, canShell: host.can_shell, tip: hostTip(host, { tunnels, alerts }) },
      classes: 'host go ' + (host.online ? 'online' : 'offline'),
    }));
    for (const t of tunnels) {
      elements.push({
        group: 'edges',
        // The source listens and the destination connects out, so the traffic goes toward the destination.
        data: { id: 't:' + t.id, source: 'h:' + t.src_host, target: 'h:' + t.dst_host, label: t.src_port + ' → ' + t.dst_port, tip: tunnelTip(t) },
        classes: 'directed' + (t.status === 'active' ? '' : ' inactive'),
      });
    }

    graph = createGraph(cytoscape, box, {
      lead: bar,
      elements,
      // The Network tab of a host needs the role of a shell; without it the host's own page is the place.
      onTap: (node) => {
        if (!node) return;
        const id = node.data('hostId');
        location.hash = node.data('canShell') ? networkHref(id) + '?view=graph' : hostLink(id);
      },
    });
    box.append(h('p', { class: 'sub graph-notes' },
      'Lines show managed tunnels only (dashed = inactive).' +
      (tunnelsRes.ok ? '' : ' Tunnels could not be read just now.')));
  }

  draw(true);
  pageSession = {
    dispose() {
      disposed = true;
      if (graph) graph.destroy();
    },
  };
  return { reload: () => draw(false) };
}

// ----- a host's Network tab, Graph mode

// One short Docker session for the graph: it asks for the containers and the networks, then closes. It is
// the same kind of session the Docker tab opens (D-70), so the same permission and the same agent checks
// apply, and it uses the account chosen for this host (D-75): the graph allows nothing that tab does not.
// It is opened only when Graph is chosen, and ends when the answers are in or the page is left.
function readDocker(host) {
  let ws = null;
  let settle = () => {};
  const done = new Promise((resolve) => {
    let finished = false;
    const timer = setTimeout(() => settle({ error: 'Docker did not answer in time.' }), 15000);
    settle = (result) => {
      if (finished) return;
      finished = true;
      clearTimeout(timer);
      if (ws) {
        ws.onclose = null;
        ws.close(1000);
      }
      resolve(result);
    };
    (async () => {
      const who = chosenAccount(host);
      const made = await api('POST', '/api/hosts/' + host.id + '/sessions', { kind: 'docker', params: who ? { run_as: who } : {} });
      if (finished) return;
      if (!made.ok) {
        settle({ error: errorText(made) });
        return;
      }
      const ops = ['containers', 'networks'];
      const got = {};
      ws = openSocket(made.data.id);
      ws.onopen = () => ops.forEach((op, i) => ws.send(JSON.stringify({ id: i + 1, op })));
      ws.onmessage = (event) => {
        if (typeof event.data !== 'string') return;
        let reply;
        try { reply = JSON.parse(event.data); } catch (err) { return; }
        const op = ops[reply.id - 1];
        if (!op) return;
        if (!reply.ok) {
          settle({ error: reply.error || 'Docker refused the request.' });
          return;
        }
        got[op] = reply[op] || [];
        if (got.containers && got.networks) settle({ containers: got.containers, networks: got.networks });
      };
      ws.onclose = () => settle({ error: 'The Docker session closed before it answered.' });
    })();
  });
  return { done, cancel: () => settle({ error: 'cancelled' }) };
}

// The List · Graph switch of the Network tab. Each is a page of its own (the address says which), so the
// back button works and a link to the graph can be shared; the Docker session is only opened by Graph.
function networkViewSwitch(host, view) {
  const choice = (id, label, href) => {
    const b = button(label, 'btn btn-small', () => { location.hash = href; });
    b.setAttribute('aria-pressed', id === view ? 'true' : 'false');
    return b;
  };
  return h('span', { class: 'graph-switch' },
    choice('list', 'List', networkHref(host.id)),
    choice('graph', 'Graph', networkHref(host.id) + '?view=graph'));
}

// Everything the host graph draws, as Cytoscape elements, and the words for what it could not draw.
// Pure: it reads what the page fetched and builds nothing on the page.
//   docker   { containers, networks } or null     watched  [unit, …] or null
//   tunnels  the tunnels the server listed        hosts    the hosts this person may see
//   alerts   the open alerts, or null
//   hostOnly draw the ports that listen on the loopback too, dimmed (the Host only toggle, D-103)
function hostGraphElements(host, { docker, watched, tunnels, hosts, alerts, hostOnly = true }) {
  const els = [];
  const node = (id, label, classes, tip, extra = {}) => els.push({ group: 'nodes', data: { id, label, tip, ...extra }, classes });
  const edge = (id, source, target, classes = '') => els.push({ group: 'edges', data: { id, source, target }, classes });
  // The text on a port node: the number, and the admin's label after it when there is one.
  const portText = (proto, port) => ':' + port + (portLabelOf(host, proto, port) ? ' ' + portLabelOf(host, proto, port) : '');
  // What the card of a container says about its exposure: the findings of the fixed rules that name it.
  const exposure = docker ? buildExposure(docker.containers, docker.networks) : null;

  const dockerTip = docker ? count(docker.containers.length, 'container', 'containers') : '';
  const centre = hostTip(host, { tunnels, alerts });
  if (dockerTip) centre.rows.push(['Docker', dockerTip]);
  node('host', host.name, 'host ' + (host.online ? 'online' : 'offline'), centre);

  const publishedKeys = new Set(); // proto:port of what Docker publishes, to not list its proxy twice
  if (docker) {
    const exists = new Set(docker.containers.map((c) => c.name));
    const netsOf = new Map(); // container -> its networks
    for (const net of docker.networks) {
      // `none` is no network at all, and `host` is the host itself (below): neither is a hub to draw.
      if (net.name === 'none' || net.name === 'host') continue;
      for (const m of net.containers || []) {
        if (!exists.has(m.name)) continue;
        if (!netsOf.has(m.name)) netsOf.set(m.name, []);
        netsOf.get(m.name).push(net);
      }
    }
    for (const project of new Set(docker.containers.map((c) => c.project).filter(Boolean))) {
      node('p:' + project, project, 'project', {
        title: 'Compose project ' + project,
        rows: [['Containers', String(docker.containers.filter((c) => c.project === project).length)]],
      });
    }
    for (const c of docker.containers) {
      const ports = mergePublished(c.ports);
      const nets = netsOf.get(c.name) || [];
      const running = c.state === 'running';
      // The address of this container on each network it is on, from the member lists of the networks.
      const onNet = (net) => {
        const m = (net.containers || []).find((x) => x.name === c.name);
        return net.name + (m && m.address ? ' ' + m.address : '');
      };
      const found = exposure.findings.filter((f) => f.container === c.name).map((f) => f.rule);
      node('c:' + c.name, c.name, 'container' + (running ? '' : ' stopped'), {
        title: c.name,
        rows: [
          ['Image', c.image], // the tag is part of it
          ['Revision', c.revision ? c.revision.slice(0, 7) : ''],
          ['State', c.status && c.status !== c.state ? c.state + ': ' + c.status : c.state],
          ['Project', c.project],
          ['Service', c.service],
          ['Networks', c.network_mode === 'host' ? 'host' : nets.map(onNet).join(', ')],
          ['Published', ports.map((p) => p.pub + ' → ' + p.priv + '/' + p.proto + ' ' + p.reach).join(', ')],
          // Only where the rules ran: an empty list says "none", it is not a missing field.
          ['Exposure', found.length > 0 ? found.join(', ') : 'no findings'],
        ],
      }, c.project ? { parent: 'p:' + c.project } : {});
      for (const net of nets) edge('cn:' + c.name + ':' + net.name, 'c:' + c.name, 'n:' + net.name);
      // Host networking: no network of its own, so the container is joined to the host itself.
      if (c.network_mode === 'host') edge('ch:' + c.name, 'c:' + c.name, 'host');
      for (const p of ports) {
        publishedKeys.add(p.proto + ':' + p.pub);
        const id = 'pt:' + c.name + ':' + p.pub + '/' + p.proto;
        node(id, portText(p.proto, p.pub), 'port ' + (p.kind === 'network' ? 'exposed' : p.kind === 'host' ? 'hostonly' : ''), portTip({
          host, proto: p.proto, port: p.pub, addrs: p.addrs, reach: p.reach, container: c.name, inner: p.priv + '/' + p.proto, tunnels,
        }));
        edge('pe:' + id, id, 'c:' + c.name, 'directed');
      }
    }
    for (const net of docker.networks) {
      if (!(net.containers || []).some((m) => netsOf.has(m.name) && netsOf.get(m.name).includes(net))) continue; // nobody on it: no line to draw
      node('n:' + net.name, net.name + (net.internal ? ' (internal)' : ''), 'network' + (net.internal ? ' internal' : ''), {
        title: 'Network ' + net.name,
        rows: [
          ['Driver', net.driver],
          ['Subnet', net.subnet],
          ['Internal', typeof net.internal === 'boolean' ? (net.internal ? 'yes: no internet access, not reachable from outside' : 'no') : ''],
          ['Project', net.project],
          ['Members', String((net.containers || []).length)],
        ],
      });
    }
  }

  // A Watched service: its state from the last heartbeat (the server gives it only to people who may use
  // the Services tab) and, when it is down, since when the alert has been open.
  const downAlert = new Map((alerts || []).filter((a) => a.host === host.id && a.rule === 'service_down').map((a) => [a.subject, a]));
  const states = (host.heartbeat && host.heartbeat.units) || {};
  const watchedSet = new Set(watched || []);
  for (const unit of watchedSet) {
    const alert = downAlert.get(unit);
    node('s:' + unit, unit, 'service' + (alert ? ' down' : ''), {
      title: unit,
      rows: [
        ['Unit', unit + '.service'],
        ['State', states[unit] || (alert ? 'not active' : '')],
        // The host says how a unit is now, not since when it has been so: the only start the page has is
        // the alert that opened when it went down, so "since" is only given for a service that is down.
        ['Not active since', alert ? relativeTime(alert.opened_at) : ''],
        ['Alert', alert ? 'open' : (alerts ? 'none open' : '')],
      ],
    });
    edge('se:' + unit, 's:' + unit, 'host');
  }

  // The ports the host itself reports (from the last heartbeat) that no container publishes: those are the
  // host's own services. One node per port, whatever address families it uses. A port open to the network
  // is drawn as it always was; one bound to the loopback only is drawn dimmed, and only with Host only on
  // (D-103): apps behind a reverse proxy listen there, and leaving them out made the graph look empty.
  // The port of a headnode tunnel is the tunnel's own listener, which has a node of its own (below).
  const mine = new Map(); // proto:port -> its listeners
  for (const l of host.listeners || []) {
    const key = l.proto + ':' + l.port;
    if (l.tunnel || publishedKeys.has(key)) continue;
    if (!mine.has(key)) mine.set(key, []);
    mine.get(key).push(l);
  }
  for (const [key, ls] of mine) {
    const open = ls.filter((l) => l.reach === 'network');
    const loopback = ls.filter((l) => l.reach === 'host');
    if (open.length === 0 && (loopback.length === 0 || !hostOnly)) continue; // "one address" ports stay out, as before
    const shown = open.length > 0 ? open : loopback;
    const { proto, port } = shown[0];
    const proc = (shown.find((l) => l.name) || {}).name || '';
    node('lp:' + key, portText(proto, port), open.length > 0 ? 'port exposed' : 'port hostonly quiet', portTip({
      host, proto, port, addrs: [...new Set(shown.map((l) => l.addr))],
      // Use the server's reach for loopback so addresses like 127.0.0.53 still read "Host only".
      reach: shown[0].reach === 'host' ? 'Host only' : reachOf(shown[0].addr).label,
      process: proc, tunnels,
    }));
    // Only link a port directly to a watched service when the kernel actually gave us that process name.
    edge('le:' + key, 'lp:' + key, proc && watchedSet.has(proc) ? 's:' + proc : 'host', 'directed');
  }

  // Tunnels in and out. The other end is a node of its own and opens that host's graph; a tunnel to a
  // host this person may not see is not drawn at all.
  const visible = new Map(hosts.map((x) => [x.id, x]));
  for (const t of tunnels) {
    if (t.src_host !== host.id && t.dst_host !== host.id) continue;
    const otherId = t.src_host === host.id ? t.dst_host : t.src_host;
    const other = visible.get(otherId);
    if (!other) continue;
    if (!els.some((e) => e.data.id === 'h:' + otherId)) {
      node('h:' + otherId, other.name, 'host remote go ' + (other.online ? 'online' : 'offline'), hostTip(other, { tunnels, alerts }),
        { hostId: otherId, canShell: other.can_shell });
    }
    const outgoing = t.src_host === host.id;
    els.push({
      group: 'edges',
      data: {
        id: 't:' + t.id, source: outgoing ? 'host' : 'h:' + otherId, target: outgoing ? 'h:' + otherId : 'host',
        label: t.src_port + ' → ' + t.dst_port, tip: tunnelTip(t),
      },
      classes: 'directed' + (t.status === 'active' ? '' : ' inactive'),
    });
  }
  return els;
}

function mountHostGraph(first, box, lead) {
  let host = first;
  let disposed = false;
  let graph = null;
  let reading = null; // the Docker read in flight
  let drawing = 0;
  let shown = null; // what the last draw fetched, so that the toggle can draw again without asking again
  let hostOnly = true; // draw the ports that listen on the loopback too (D-103)
  const refresh = iconButton('Refresh', ICON_REFRESH, () => draw(false));
  // Ticking it shows more, it does not narrow the list; it is not kept between visits (nothing in the graph is).
  const hostOnlyBox = h('input', { type: 'checkbox', checked: '' });
  hostOnlyBox.addEventListener('change', () => {
    hostOnly = hostOnlyBox.checked;
    if (shown) render();
  });
  const bar = [lead, refresh, h('label', { class: 'toggle', title: 'Ports that listen on this host only (127.0.0.1), such as an app behind a reverse proxy' }, hostOnlyBox, 'Host only')];

  async function draw(useGiven) {
    const mine = ++drawing;
    if (reading) reading.cancel();
    shown = null;
    if (graph) {
      graph.destroy();
      graph = null;
    }
    box.replaceChildren(h('div', { class: 'graph-bar' }, bar), h('div', { class: 'empty small' }, 'Loading…'));

    // The host again, for the listeners of its latest heartbeat (the page was drawn once, a while ago).
    const hostRes = useGiven ? { ok: true, data: host } : await api('GET', '/api/hosts/' + host.id);
    if (disposed || mine !== drawing) return;
    if (!hostRes.ok) return graphMessage(box, bar, errorText(hostRes));
    host = hostRes.data;

    // Docker only for a host that has it and that this person may use it on; that read is the only
    // thing slow here, so the rest is asked at the same time.
    const dockerState = host.heartbeat && host.heartbeat.docker;
    reading = host.online && hasDocker(host) && dockerState === 'ok' ? readDocker(host) : null;
    const [hostsRes, tunnelsRes, alertsRes, watchedRes, cytoscape, docker] = await Promise.all([
      api('GET', '/api/hosts'),
      // Read all visible tunnels so remote peer nodes' hover cards show their full in/out counts.
      api('GET', '/api/tunnels'),
      api('GET', '/api/alerts'),
      api('GET', '/api/hosts/' + host.id + '/watched'),
      loadCytoscape().catch(() => null),
      reading ? reading.done : null,
    ]);
    if (disposed || mine !== drawing) return;
    reading = null;
    if (!cytoscape) return graphMessage(box, bar, GRAPH_MISSING);

    // What could not be drawn, said in words: a graph that silently left out Docker would read as "no containers".
    const missing = [];
    if (!host.online) {
      missing.push('The host is offline: its listening ports and Docker are not known now, so only what the server remembers is drawn (Watched services and tunnels).');
    } else {
      if (!versionAtLeast(host.version, TUNNEL_AGENT_FROM)) {
        missing.push('This agent is older than ' + TUNNEL_AGENT_FROM + ' and does not report its listening ports.');
      }
      if (dockerState === 'no_access') {
        missing.push('Docker is installed here, but the agent may not use it: no containers or Docker networks are drawn (the Docker tab says how to allow it).');
      } else if (dockerState !== 'ok') {
        missing.push('No Docker Engine was found on this host: no containers or Docker networks are drawn.');
      } else if (docker && docker.error) {
        missing.push('Docker could not be read (' + docker.error + '): no containers or Docker networks are drawn.');
      }
    }
    if (!watchedRes.ok) missing.push('The Watched services could not be read (' + errorText(watchedRes) + ').');
    if (!tunnelsRes.ok) missing.push('The tunnels could not be read (' + errorText(tunnelsRes) + ').');
    if (!alertsRes.ok) missing.push('The open alerts could not be read: a Watched service is not marked when it is down.');

    shown = {
      cytoscape, missing,
      input: {
        docker: docker && !docker.error ? docker : null,
        watched: watchedRes.ok ? watchedRes.data.units || [] : null,
        tunnels: tunnelsRes.ok ? tunnelsRes.data.tunnels || [] : [],
        hosts: hostsRes.ok ? hostsRes.data : [],
        alerts: alertsRes.ok ? alertsRes.data : null,
      },
    };
    render();
  }

  // Draws what draw() fetched. The toggle calls it alone: the layout runs again (positions are not
  // kept, like for every draw), but nothing is asked of the server or of Docker again.
  function render() {
    if (graph) {
      graph.destroy();
      graph = null;
    }
    const { cytoscape, missing, input } = shown;
    const elements = hostGraphElements(host, { ...input, hostOnly });
    graph = createGraph(cytoscape, box, {
      lead: bar,
      elements,
      onTap: (node) => {
        if (node && node.hasClass('remote')) { // the other end of a tunnel: its own graph
          const id = node.data('hostId');
          location.hash = node.data('canShell') ? networkHref(id) + '?view=graph' : hostLink(id);
          return;
        }
        graph.focus(node);
      },
      // The Docker tab opens that container's page (the link carries the name, the tab reads it).
      onDoubleTap: (node) => {
        if (node.hasClass('container')) location.hash = dockerHref(host.id) + '?container=' + encodeURIComponent(node.data('label'));
      },
    });
    if (missing.length > 0) box.append(h('div', { class: 'notice graph-notes' }, missing.map((text) => h('div', {}, text))));
    box.append(h('p', { class: 'sub graph-notes' },
      'Click to highlight; double-click a container to open it. ' +
      'Orange: network port; faded green: host only; dashed: internal or inactive. Hover for details.'));
  }

  draw(true);
  pageSession = {
    dispose() {
      disposed = true;
      if (reading) reading.cancel();
      if (graph) graph.destroy();
    },
  };
}


// ------------------------------------------------------------- Users page

// The one picture every user has (D-69): there is no upload, so the same file is
// shown for everybody, in the sidebar and on the Profile page.
const PICTURE = '/sadaharu.jpg';

// What a person is called on screen: their display name, or else their username.
const displayName = (user) => user.display_name || user.username;

function renderUsers(users) {
  return [
    pageHead('Users', 'People who can log in to headnode.', button('Add user', 'btn btn-primary', addUserDialog)),
    h('div', { class: 'pill' }, count(users.length, 'user', 'users')),
    h('table', {},
      h('thead', {}, h('tr', {},
        h('th', {}, 'Username'),
        h('th', {}, 'Role'),
        h('th', {}, '2FA'),
        h('th', {}, 'Created'),
        h('th', { class: 'col-act' }, 'Action'))),
      h('tbody', {}, users.map((u) => h('tr', { class: u.disabled ? 'static user-disabled' : 'static' },
        h('td', {},
          h('span', { class: 'name' }, u.username),
          u.id === me.id ? h('span', { class: 'tag' }, 'you') : null,
          u.disabled ? h('span', { class: 'tag' }, 'Disabled') : null,
          // A display name is only a label: the username is what the audit log shows.
          u.display_name ? h('div', { class: 'sub' }, u.display_name) : null),
        h('td', {}, u.is_admin ? 'Administrator' : 'User'),
        h('td', { class: 'sub' }, u.totp_enabled ? 'Enabled' : h('span', { class: 'tag' }, 'Setup pending')),
        h('td', { class: 'sub', title: new Date(u.created_at).toLocaleString() }, relativeTime(u.created_at)),
        // A wrapper inside the cell: "display: flex" on a td itself would stop it being a table cell.
        h('td', { class: 'col-act' }, h('div', { class: 'user-actions' }, ...userActions(u))))))),
    h('p', { class: 'sub note' }, 'Administrators see every host and manage users and groups. Everyone else sees only the hosts in their groups. ' +
      'A disabled user cannot log in, and is logged out at once, shells included; nothing is deleted, so the audit log still names them.'),
  ];
}

// The buttons of a user's row. Nobody can disable or demote themselves, or reset their own
// password or authenticator here (those ask for verification on the Profile page): the server
// refuses it too (D-69, D-71), so these are only left out so as not to offer what would be refused.
function userActions(u) {
  if (u.id === me.id) return [h('span', { class: 'sub' }, 'Your Profile page has your own account')];
  const set = (fields) => api('PATCH', '/api/users/' + u.id, fields);
  return [
    button('Reset password', 'btn btn-small', () => resetPasswordDialog(u)),
    button('Reset OTP', 'btn btn-small', () => confirmDialog({
      title: 'Reset authenticator for ' + u.username + '?',
      message: u.username + ' will be signed out everywhere (browsers, hnctl tokens, and open sessions) and must set up a new authenticator app on their next login.',
      confirmLabel: 'Reset OTP',
      onConfirm: () => api('POST', '/api/users/' + u.id + '/totp-reset'),
    })),
    button(u.is_admin ? 'Remove admin' : 'Make admin', 'btn btn-small', () => confirmDialog({
      title: (u.is_admin ? 'Remove administrator rights from ' : 'Make ') + u.username + (u.is_admin ? '?' : ' an administrator?'),
      message: u.is_admin
        ? u.username + ' will see only the hosts in their groups, and can no longer manage users, groups or uploads.'
        : u.username + ' will see every host, and can manage users, groups and uploads.',
      confirmLabel: u.is_admin ? 'Remove admin' : 'Make admin',
      onConfirm: () => set({ is_admin: !u.is_admin }),
    })),
    button(u.disabled ? 'Enable' : 'Disable', u.disabled ? 'btn btn-small' : 'btn btn-small danger-text', () => confirmDialog({
      title: (u.disabled ? 'Enable ' : 'Disable ') + u.username + '?',
      message: u.disabled
        ? u.username + ' will be able to log in again, with the password they had.'
        : u.username + ' cannot log in any more, and is logged out now: their browsers, their hnctl tokens, and every shell, ' +
          'file session and tunnel they have open end at once. Nothing is deleted.',
      confirmLabel: u.disabled ? 'Enable' : 'Disable',
      onConfirm: () => set({ disabled: !u.disabled }),
    })),
  ];
}

function resetPasswordDialog(u) {
  const password = h('input', { class: 'input', name: 'password', type: 'password', autocomplete: 'new-password', required: '', minlength: '8', maxlength: '72' });
  openDialog({
    title: 'Reset the password of ' + u.username,
    fields: [
      h('p', {}, 'Choose a new password and give it to ' + u.username + '. All their sessions end now: their browsers, their hnctl tokens and what they have open.'),
      field('New password (8 to 72 characters)', password),
    ],
    submitLabel: 'Reset password',
    onSubmit: async () => {
      const result = await api('POST', '/api/users/' + u.id + '/password', { password: password.value });
      return result.ok ? null : errorText(result);
    },
  });
}

function addUserDialog() {
  const username = h('input', { class: 'input', name: 'username', autocomplete: 'off', required: '', maxlength: '32' });
  const password = h('input', { class: 'input', name: 'password', type: 'password', autocomplete: 'new-password', required: '', minlength: '8', maxlength: '72' });
  const admin = h('input', { type: 'checkbox', name: 'is_admin' });

  openDialog({
    title: 'Add user',
    fields: [
      field('Username', username),
      field('Password (8 to 72 characters)', password),
      h('label', { class: 'check' }, admin, 'Administrator'),
    ],
    submitLabel: 'Add user',
    onSubmit: async () => {
      const result = await api('POST', '/api/users', {
        username: username.value,
        password: password.value,
        is_admin: admin.checked,
      });
      return result.ok ? null : errorText(result);
    },
  });
}

// ------------------------------------------------------------- Profile page

// A person's own account (M11, D-69): display name, password, and the logins that are
// open. Static, like the terminal: it holds forms, and the 2-second poll must not
// redraw them while someone types. It loads and redraws its own list of sessions.
function renderProfile() {
  document.title = 'Profile · headnode';
  const sessionsBox = h('div', {});
  queueMicrotask(() => loadSessions(sessionsBox));
  const telegramBox = h('div', { class: 'profile-form' });
  queueMicrotask(() => loadMyTelegram(telegramBox));
  return [
    pageHead('Profile', 'Your own account.', null),
    h('div', { class: 'profile-head' },
      h('img', { class: 'profile-picture', src: PICTURE, alt: '' }),
      h('div', {},
        h('div', { class: 'name' }, displayName(me)),
        h('div', { class: 'sub' }, me.username + ' · ' + (me.is_admin ? 'Administrator' : 'User')))),
    h('h2', {}, 'Display name'),
    profileNameForm(),
    h('h2', {}, 'Password'),
    profilePasswordForm(() => loadSessions(sessionsBox)),
    h('h2', {}, 'Two-factor authentication'),
    profileTOTPSection(),
    h('h2', {}, 'Telegram'),
    telegramBox,
    h('h2', {}, 'Where you are logged in'),
    sessionsBox,
  ];
}

function profileTOTPSection() {
  return h('div', { class: 'profile-form' },
    h('p', {}, 'Two-factor authentication: ', h('strong', {}, me.totp_enabled ? 'Enabled (TOTP)' : 'Setup pending')),
    h('p', { class: 'sub' }, 'Required for every account. Resetting signs you out everywhere so you can enroll a new authenticator app on your next login.'),
    button('Reset authenticator…', 'btn danger-text', resetMyTOTPDialog));
}

function resetMyTOTPDialog() {
  const password = h('input', { class: 'input', name: 'password', type: 'password', autocomplete: 'current-password', required: '' });
  const code = h('input', { class: 'input', name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', placeholder: '123456', maxlength: '12', required: '' });
  openDialog({
    title: 'Reset your authenticator?',
    fields: [
      h('p', {}, 'All of your logins (browsers, hnctl tokens, and open sessions) will end at once. You will be redirected to log in and set up a new authenticator app.'),
      field('Current password', password),
      field('Current 6-digit code', code),
    ],
    submitLabel: 'Reset authenticator',
    danger: true,
    onSubmit: async () => {
      const result = await api('POST', '/api/me/totp/reset', {
        password: password.value,
        code: code.value.trim(),
      });
      if (!result.ok) return errorText(result);
      me = null;
      routeId++;
      lastKey = null;
      refresh();
      return null;
    },
  });
}

// A message under a form: plain, or red when it is an error.
function formMessage() {
  const box = h('div', { role: 'status' });
  box.show = (text, isError) => {
    box.textContent = text;
    box.className = isError ? 'form-error' : 'form-ok';
  };
  return box;
}

function profileNameForm() {
  const input = h('input', { class: 'input', name: 'display_name', autocomplete: 'off', maxlength: '64', placeholder: me.username, value: me.display_name || '' });
  const message = formMessage();
  const save = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Save');
  const form = h('form', { class: 'profile-form' },
    field('Shown in the sidebar instead of your username (optional). The username itself never changes: the audit log shows it.', input),
    message, save);
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    save.disabled = true;
    const result = await api('PATCH', '/api/me', { display_name: input.value });
    save.disabled = false;
    if (!result.ok) {
      message.show(errorText(result), true);
      return;
    }
    me.display_name = result.data.display_name;
    renderUserBox(); // the sidebar changes at once
    message.show('Saved.', false);
  });
  return form;
}

function profilePasswordForm(reloadSessions) {
  const current = h('input', { class: 'input', name: 'current', type: 'password', autocomplete: 'current-password', required: '' });
  const next = h('input', { class: 'input', name: 'new', type: 'password', autocomplete: 'new-password', required: '', minlength: '8', maxlength: '72' });
  const again = h('input', { class: 'input', name: 'again', type: 'password', autocomplete: 'new-password', required: '', minlength: '8', maxlength: '72' });
  const message = formMessage();
  const save = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Change password');
  const form = h('form', { class: 'profile-form' },
    field('Current password', current),
    field('New password (8 to 72 characters)', next),
    field('New password again', again),
    message, save);
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (next.value !== again.value) {
      message.show('The two new passwords are not the same.', true);
      return;
    }
    save.disabled = true;
    const result = await api('POST', '/api/me/password', { current: current.value, new: next.value });
    save.disabled = false;
    if (!result.ok) {
      message.show(errorText(result), true);
      return;
    }
    form.reset();
    message.show('Password changed. Every other login of yours was signed out.', false);
    reloadSessions(); // they are gone from the list
  });
  return form;
}

// The logins of this user: browsers, and hnctl tokens. Each can be signed out, except the
// one in use (that is Log out), and all the others at once.
async function loadSessions(box) {
  const result = await api('GET', '/api/me/sessions');
  if (!result.ok) {
    box.replaceChildren(h('div', { class: 'form-error' }, errorText(result)));
    return;
  }
  const list = result.data;
  const reload = () => loadSessions(box);
  const others = list.filter((s) => !s.current).length;

  const signOutOthers = button('Sign out everywhere else', 'btn', () => confirmDialog({
    title: 'Sign out everywhere else?',
    message: 'Every other browser and hnctl login of yours ends now. This one stays.',
    confirmLabel: 'Sign out',
    onConfirm: async () => {
      const done = await api('POST', '/api/me/sessions/revoke-others');
      if (done.ok) reload();
      return done;
    },
  }));
  signOutOthers.disabled = others === 0;

  box.replaceChildren(
    h('table', {},
      h('thead', {}, h('tr', {},
        h('th', {}, 'Where'),
        h('th', {}, 'Address'),
        h('th', {}, 'Logged in'),
        h('th', {}, 'Last used'),
        h('th', { class: 'col-act' }, ''))),
      h('tbody', {}, list.map((s) => h('tr', { class: 'static' },
        h('td', {}, s.client === 'cli' ? 'hnctl (command line)' : 'Browser', s.current ? h('span', { class: 'tag' }, 'this one') : null),
        h('td', { class: 'sub' }, s.ip || '—'),
        h('td', { class: 'sub', title: new Date(s.created_at).toLocaleString() }, relativeTime(s.created_at)),
        h('td', { class: 'sub', title: new Date(s.last_used_at).toLocaleString() }, relativeTime(s.last_used_at)),
        h('td', { class: 'col-act' }, s.current ? null : button('Sign out', 'btn btn-small', async (event) => {
          event.target.disabled = true;
          await api('DELETE', '/api/me/sessions/' + s.id);
          reload();
        })))))),
    h('div', { class: 'profile-actions' }, signOutOthers));
}

// ------------------------------------------------------------ Settings page

// For administrators (M15, D-80, D-90): the thresholds of the alert rules, the Telegram bot, and the
// addresses of the other dashboards that every user's sidebar links to. The server
// checks every value again; the limits here only save a trip.
function renderSettings(alertSettings) {
  document.title = 'Settings · headnode';
  const telegramBox = h('div', {});
  queueMicrotask(() => loadTelegramSettings(telegramBox));
  return [
    pageHead('Settings', 'What headnode watches, and where it tells you.'),
    h('h2', {}, 'Alert thresholds'),
    alertSettingsForm(alertSettings),
    h('h2', {}, 'Telegram'),
    telegramBox,
    h('h2', {}, 'Other dashboards'),
    dashboardLinksForm(),
  ];
}

function alertSettingsForm(current) {
  const number = (name, min, max) => h('input', {
    class: 'input', name, type: 'number', min: String(min), max: String(max), step: '1', required: '', value: String(current[name]),
  });
  const inputs = {
    offline_minutes: number('offline_minutes', 1, 1440),
    disk_percent: number('disk_percent', 1, 100),
    memory_percent: number('memory_percent', 1, 100),
    memory_minutes: number('memory_minutes', 1, 1440),
    tunnel_minutes: number('tunnel_minutes', 1, 1440),
  };
  const message = formMessage();
  const save = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Save');
  const form = h('form', { class: 'settings-form' },
    field('Host offline after (minutes without a connection)', inputs.offline_minutes),
    h('div', { class: 'settings-pair' },
      field('Disk full at (percent)', inputs.disk_percent),
      field('Memory full at (percent)', inputs.memory_percent)),
    field('Memory must stay full for (minutes)', inputs.memory_minutes),
    field('Tunnel down after (minutes not active)', inputs.tunnel_minutes),
    message, save);
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    save.disabled = true;
    const body = {};
    for (const [name, input] of Object.entries(inputs)) body[name] = Number(input.value);
    const result = await api('PUT', '/api/settings/alerts', body);
    save.disabled = false;
    message.show(result.ok ? 'Saved. The next check, within 30 seconds, uses these.' : errorText(result), !result.ok);
  });
  return form;
}

// The bot token is write-only: the server never says it, so this page can only set or remove it.
async function loadTelegramSettings(box) {
  const result = await api('GET', '/api/settings/telegram');
  if (!result.ok) {
    box.replaceChildren(h('div', { class: 'form-error' }, errorText(result)));
    return;
  }
  const t = result.data;
  const reload = () => loadTelegramSettings(box);

  const tokenInput = h('input', {
    class: 'input', name: 'token', type: 'password', autocomplete: 'new-password', spellcheck: 'false',
    placeholder: '123456:ABC-DEF…', required: '',
  });
  const tokenMessage = formMessage();
  const tokenSave = h('button', { class: 'btn btn-primary', type: 'submit' }, t.configured ? 'Replace token' : 'Save token');
  const tokenForm = h('form', { class: 'settings-form' },
    field('Bot token, from BotFather. It is kept in a private file on the server and cannot be read back.', tokenInput),
    tokenMessage, tokenSave);
  tokenForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    tokenSave.disabled = true;
    const saved = await api('PUT', '/api/settings/telegram', { token: tokenInput.value.trim() });
    tokenSave.disabled = false;
    if (!saved.ok) {
      tokenMessage.show(errorText(saved), true);
      return;
    }
    reload(); // draws the new state, with the bot's name
  });

  const urlInput = h('input', {
    class: 'input', name: 'public_url', type: 'url', maxlength: '2048', autocomplete: 'off',
    placeholder: location.origin, value: t.public_url || '',
  });
  const urlMessage = formMessage();
  const urlSave = h('button', { class: 'btn', type: 'submit' }, 'Save address');
  const urlForm = h('form', { class: 'settings-form' },
    field('Address of this dashboard, for the link in each message (empty: no link).', urlInput),
    urlMessage, urlSave);
  urlForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    urlSave.disabled = true;
    const saved = await api('PUT', '/api/settings/telegram', { public_url: urlInput.value.trim() });
    urlSave.disabled = false;
    if (!saved.ok) {
      urlMessage.show(errorText(saved), true);
      return;
    }
    urlInput.value = saved.data.public_url;
    urlMessage.show('Saved.', false);
  });

  const nodes = [
    h('p', {}, t.configured
      ? h('span', {}, h('span', { class: 'dot' }), 'A bot token is set' + (t.bot ? ' (the bot is @' + t.bot + ')' : '') + '.')
      : 'No bot token yet. Make a bot with BotFather in Telegram, then paste its token below.'),
    tokenForm,
  ];
  if (t.configured) {
    const testMessage = formMessage();
    const test = button('Send a test message', 'btn', async (event) => {
      event.target.disabled = true;
      const sent = await api('POST', '/api/settings/telegram/test');
      event.target.disabled = false;
      testMessage.show(sent.ok ? 'Sent. Look in your own Telegram chat.' : errorText(sent), !sent.ok);
    });
    const remove = button('Remove token…', 'btn danger-text', () => confirmDialog({
      title: 'Remove the bot token?',
      message: 'No more messages are sent. People who connected Telegram stay connected, so adding a token again needs nobody to do it twice.',
      confirmLabel: 'Remove token',
      onConfirm: () => api('DELETE', '/api/settings/telegram'),
      onClose: reload,
    }));
    nodes.push(h('div', { class: 'profile-actions' }, test, ' ', remove), testMessage);
  }
  nodes.push(urlForm);
  box.replaceChildren(...nodes);
}

// ---------------------------------------------------- Profile: Telegram, links

// Whether this person gets alerts in Telegram, and the button that connects or disconnects.
async function loadMyTelegram(box) {
  const result = await api('GET', '/api/me/telegram');
  if (!result.ok) {
    box.replaceChildren(h('div', { class: 'form-error' }, errorText(result)));
    return;
  }
  const t = result.data;
  const reload = () => loadMyTelegram(box);
  if (!t.available) {
    box.replaceChildren(h('p', { class: 'sub' }, 'Telegram alerts are not set up on this server. An administrator adds the bot token in Settings.'));
    return;
  }
  if (t.linked) {
    box.replaceChildren(
      h('p', {}, h('span', { class: 'dot' }), 'Connected. Alerts about the hosts you may see arrive in your Telegram chat.'),
      button('Disconnect', 'btn danger-text', async () => {
        const done = await api('DELETE', '/api/me/telegram');
        if (!done.ok) messageDialog('Could not disconnect Telegram', errorText(done));
        reload();
      }));
    return;
  }
  box.replaceChildren(
    h('p', {}, 'Get a message in Telegram when a host goes offline, fills its disk or loses a tunnel.'),
    button('Connect Telegram', 'btn btn-primary', () => connectTelegramDialog(reload)));
}

// The addresses of infra-node, orchestra-node and workflow-node (D-81, D-90, D-95): the same for
// everybody, set here by an administrator. They only become links: nothing is sent to them, and the server keeps only https addresses.
function dashboardLinksForm() {
  const infra = h('input', { class: 'input', name: 'infra_url', type: 'url', maxlength: '2048', autocomplete: 'off', placeholder: 'https://infra.example.com', value: me.infra_url || '' });
  const orchestra = h('input', { class: 'input', name: 'orchestra_url', type: 'url', maxlength: '2048', autocomplete: 'off', placeholder: 'https://orchestra.example.com', value: me.orchestra_url || '' });
  const factory = h('input', { class: 'input', name: 'factory_url', type: 'url', maxlength: '2048', autocomplete: 'off', placeholder: 'https://workflow.example.com', value: me.factory_url || '' });
  const message = formMessage();
  const save = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Save');
  const form = h('form', { class: 'profile-form' },
    field('Infra-node address (https:// only, empty to hide)', infra),
    field('Orchestra-node address (https:// only, empty to hide)', orchestra),
    field('Workflow-node address (https:// only, empty to hide)', factory),
    message, save);
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    save.disabled = true;
    const result = await api('PUT', '/api/settings/links', { infra_url: infra.value.trim(), orchestra_url: orchestra.value.trim(), factory_url: factory.value.trim() });
    save.disabled = false;
    if (!result.ok) {
      message.show(errorText(result), true);
      return;
    }
    me.infra_url = result.data.infra_url;
    me.orchestra_url = result.data.orchestra_url;
    me.factory_url = result.data.factory_url;
    infra.value = me.infra_url;
    orchestra.value = me.orchestra_url;
    factory.value = me.factory_url;
    renderNav(); // this sidebar changes at once; the others' at their next login or reload
    message.show('Saved.', false);
  });
  return form;
}

// ------------------------------------------------------------ Groups pages

function renderGroups(groups) {
  const page = [
    pageHead('Groups', 'A group decides who can see its hosts, and what they can do with them.',
      button('Add group', 'btn btn-primary', addGroupDialog)),
    h('div', { class: 'pill' }, count(groups.length, 'group', 'groups')),
  ];
  if (groups.length === 0) {
    page.push(h('div', { class: 'empty' }, 'No groups yet. Add a group, then add users and hosts to it.'));
    return page;
  }
  page.push(h('table', {},
    h('thead', {}, h('tr', {},
      h('th', {}, 'Group'),
      h('th', {}, 'Members'),
      h('th', {}, 'Hosts'))),
    h('tbody', {}, groups.map((g) => {
      const row = h('tr', {},
        h('td', {}, h('a', { class: 'name', href: '#/groups/' + g.id }, g.name)),
        h('td', { class: 'num' }, String(g.member_count)),
        h('td', { class: 'num' }, String(g.host_count)));
      row.addEventListener('click', () => { location.hash = '#/groups/' + g.id; });
      return row;
    }))));
  return page;
}

function addGroupDialog() {
  const name = h('input', { class: 'input', name: 'name', autocomplete: 'off', required: '', maxlength: '64' });
  openDialog({
    title: 'Add group',
    fields: [field('Name', name)],
    submitLabel: 'Add group',
    onSubmit: async () => {
      const result = await api('POST', '/api/groups', { name: name.value });
      return result.ok ? null : errorText(result);
    },
  });
}

function renameGroupDialog(group) {
  const name = h('input', { class: 'input', name: 'name', value: group.name, autocomplete: 'off', required: '', maxlength: '64' });
  openDialog({
    title: 'Rename group',
    fields: [field('Name', name)],
    submitLabel: 'Rename',
    onSubmit: async () => {
      const result = await api('PATCH', '/api/groups/' + group.id, { name: name.value });
      return result.ok ? null : errorText(result);
    },
  });
}

function deleteGroupDialog(group) {
  confirmDialog({
    title: 'Delete group',
    message: 'Delete "' + group.name + '"? Its members are removed and its hosts become ungrouped, ' +
      'so only administrators can see them. This cannot be undone.',
    confirmLabel: 'Delete group',
    onConfirm: async () => {
      const result = await api('DELETE', '/api/groups/' + group.id);
      if (result.ok) location.hash = '#/groups'; // the page it was on no longer exists
      return result;
    },
  });
}

function renderGroup(group) {
  document.title = group.name + ' · headnode';
  const page = [
    h('a', { class: 'back', href: '#/groups' }, '← Groups'),
    pageHead(group.name,
      count(group.member_count, 'member', 'members') + ', ' + count(group.host_count, 'host', 'hosts') + '.',
      button('Rename', 'btn', () => renameGroupDialog(group)),
      button('Add host', 'btn', () => addHostToGroup(group)),
      button('Add member', 'btn btn-primary', () => addMemberDialog(group)),
      button('Delete', 'btn danger-text', () => deleteGroupDialog(group))),
  ];

  page.push(h('h2', {}, 'Hosts'));
  if (group.hosts.length === 0) {
    page.push(h('div', { class: 'empty small' },
      'No hosts in this group yet. Use "Add host", or move an existing host here from its page.'));
  } else {
    page.push(hostsTable(group.hosts));
  }

  page.push(h('h2', {}, 'Members'));
  if (group.members.length === 0) {
    page.push(h('div', { class: 'empty small' }, 'No members yet. Add a member to let someone see this group\'s hosts.'));
  } else {
    page.push(h('table', {},
      h('thead', {}, h('tr', {},
        h('th', {}, 'User'),
        h('th', {}, 'Role'),
        h('th', { class: 'col-act' }, ''))),
      h('tbody', {}, group.members.map((m) => h('tr', { class: 'static' },
        h('td', {}, h('span', { class: 'name' }, m.username)),
        h('td', {}, roleSelect(group, m)),
        h('td', { class: 'col-act' }, button('Remove', 'link-button danger-text', () => removeMemberDialog(group, m))))))));
  }
  page.push(h('p', { class: 'sub note' },
    'Operators can open terminals and change files on the group\'s hosts. Viewers can see the hosts and read files, nothing more.'));
  return page;
}

function roleSelect(group, member) {
  const select = h('select', { class: 'input input-small', 'aria-label': 'Role of ' + member.username },
    [['operator', 'Operator'], ['viewer', 'Viewer']].map(([value, label]) =>
      h('option', { value, selected: value === member.role ? '' : null }, label)));
  select.addEventListener('change', async () => {
    const result = await api('PUT', '/api/groups/' + group.id + '/members/' + member.user_id, { role: select.value });
    if (!result.ok) messageDialog('Could not change the role', errorText(result));
    lastKey = null;
    refresh(); // shows the saved role, or puts the old one back after an error
  });
  return select;
}

async function addMemberDialog(group) {
  const users = await loadList('/api/users');
  if (!users) return;
  const taken = new Set(group.members.map((m) => m.user_id));
  const candidates = users.filter((u) => !taken.has(u.id));
  if (candidates.length === 0) {
    messageDialog('Add member', 'Every user is already in this group. Add a user first (Admin, then Users).');
    return;
  }

  const user = h('select', { class: 'input', name: 'user' }, candidates.map((u) => h('option', { value: u.id }, u.username)));
  const role = h('select', { class: 'input', name: 'role' },
    h('option', { value: 'viewer' }, 'Viewer'),
    h('option', { value: 'operator' }, 'Operator'));
  openDialog({
    title: 'Add member to ' + group.name,
    fields: [field('User', user), field('Role', role)],
    submitLabel: 'Add member',
    onSubmit: async () => {
      const result = await api('PUT', '/api/groups/' + group.id + '/members/' + user.value, { role: role.value });
      return result.ok ? null : errorText(result);
    },
  });
}

function removeMemberDialog(group, member) {
  confirmDialog({
    title: 'Remove member',
    message: 'Remove "' + member.username + '" from "' + group.name + '"? They will no longer see this group\'s hosts.',
    confirmLabel: 'Remove',
    onConfirm: () => api('DELETE', '/api/groups/' + group.id + '/members/' + member.user_id),
  });
}

// -------------------------------------------------------------- Audit page

// Readable names for the action codes the server writes (server/audit.go).
// An action this table does not know is shown as it is.
const AUDIT_LABELS = {
  login: 'Login',
  login_failed: 'Failed login',
  logout: 'Logout',
  user_create: 'User created',
  group_create: 'Group created',
  group_rename: 'Group renamed',
  group_delete: 'Group deleted',
  member_set: 'Member added or changed',
  member_remove: 'Member removed',
  agent_enroll: 'Host enrolled',
  token_create: 'Enroll token created',
  host_rename: 'Host renamed',
  host_move: 'Host moved',
  host_delete: 'Host deleted',
  session_open: 'Session opened',
  session_close: 'Session closed',
  password_change: 'Password changed',
  password_reset: 'Password reset',
  totp_enabled: 'Authenticator set up',
  totp_reset: 'Authenticator reset',
  user_totp_reset: 'User authenticator reset',
  display_name_set: 'Display name changed',
  session_revoke: 'Login signed out',
  sessions_revoke_others: 'Signed out everywhere else',
  user_disable: 'User disabled',
  user_enable: 'User enabled',
  admin_grant: 'Administrator rights given',
  admin_revoke: 'Administrator rights removed',
  vnc_on: 'VNC server started',
  vnc_off: 'VNC server stopped',
  file_download: 'File downloaded',
  file_upload: 'File uploaded',
  upload_delete: 'Upload deleted',
  file_mkdir: 'Folder created',
  file_rename: 'File renamed',
  file_delete: 'File deleted',
  file_copy: 'File copied',
  file_chmod: 'Permissions changed',
  file_write: 'File edited',
  transfer_start: 'File send started',
  transfer_result: 'File send result',
  docker_start: 'Container started',
  docker_stop: 'Container stopped',
  docker_restart: 'Container restarted',
  docker_remove: 'Container removed',
  docker_remove_image: 'Image removed',
  docker_prune: 'Docker pruned',
  docker_stack: 'Compose stack changed',
  tunnel_create: 'Tunnel created',
  tunnel_delete: 'Tunnel deleted',
  tunnel_enable: 'Tunnel enabled',
  tunnel_stop_host: 'Tunnels stopped at the host',
  tunnel_disable: 'Tunnel disabled',
  tunnel_down: 'Tunnel went down',
  alert_ack: 'Alert acknowledged',
  host_mute: 'Host muted',
  host_unmute: 'Host unmuted',
  alert_settings: 'Alert thresholds changed',
  telegram_link: 'Telegram connected',
  telegram_unlink: 'Telegram disconnected',
  telegram_token_set: 'Telegram bot token set',
  telegram_token_clear: 'Telegram bot token removed',
  telegram_url_set: 'Telegram public address changed',
  dashboard_links: 'Other dashboards changed',
  service_start: 'Service started',
  service_stop: 'Service stopped',
  service_restart: 'Service restarted',
  service_watch: 'Service watched',
  service_unwatch: 'Service not watched any more',
  port_label_set: 'Port label set',
  port_label_delete: 'Port label removed',
  file_publish: 'File published',
  file_unpublish: 'File unpublished',
};

// What a session is called in the log. The server writes the same two actions
// (session_open, session_close) for every kind of session and puts the kind in
// the detail ("kind=files readonly=false"), so the page reads it from there.
const SESSION_KIND_NAMES = { shell: 'Terminal', files: 'Files', tunnel: 'Tunnel', docker: 'Docker', services: 'Services' };

function auditLabel(e) {
  if (e.action === 'session_open' || e.action === 'session_close') {
    const match = /^kind=(\S+)/.exec(e.detail);
    const name = match && SESSION_KIND_NAMES[match[1]];
    if (name) return name + (e.action === 'session_open' ? ' opened' : ' closed');
  }
  return AUDIT_LABELS[e.action] || e.action;
}

const AUDIT_PAGE_SIZE = 200; // the most the server returns in one reply

function renderAudit(entries) {
  const page = [
    pageHead('Audit log', 'Who did what, newest first.'),
    h('div', { class: 'pill' }, entries.length >= AUDIT_PAGE_SIZE
      ? 'Latest ' + AUDIT_PAGE_SIZE + ' entries'
      : count(entries.length, 'entry', 'entries')),
  ];
  if (entries.length === 0) {
    page.push(h('div', { class: 'empty' }, 'Nothing has been recorded yet.'));
    return page;
  }

  page.push(h('table', {},
    h('thead', {}, h('tr', {},
      h('th', { class: 'col-time' }, 'Time'),
      h('th', {}, 'User'),
      h('th', {}, 'Host'),
      h('th', {}, 'Action'),
      h('th', {}, 'Detail'))),
    h('tbody', {}, entries.map((e) => h('tr', { class: 'static' },
      // Absolute time: for a log, "3 hours ago" is not precise enough.
      h('td', { class: 'col-time num sub' }, new Date(e.at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'medium' })),
      h('td', {}, auditUser(e)),
      h('td', {}, auditHost(e)),
      h('td', { class: 'name' }, auditLabel(e)),
      // The detail can contain text from agents (a hostname), so it is a text
      // node like everything else (D-19).
      h('td', { class: 'sub detail' }, e.detail))))));
  return page;
}

// Nobody is logged in for a failed login or an enrolling host.
function auditUser(e) {
  if (e.username) return e.username;
  if (e.user_id) return h('span', { class: 'sub' }, 'user #' + e.user_id);
  return h('span', { class: 'sub' }, '—');
}

// A link while the host exists. After it is deleted only its id is left.
function auditHost(e) {
  if (e.host_name) return h('a', { href: hostLink(e.agent_id) }, e.host_name);
  if (e.agent_id) return h('span', { class: 'sub mono', title: 'This host no longer exists' }, e.agent_id);
  return h('span', { class: 'sub' }, '—');
}

// --------------------------------------------------------------- Transfers

// "2 of 3 done, 1 failed, 1 working", for the list and the detail page.
function transferSummary(hosts) {
  const done = hosts.filter((host) => host.status === 'ok').length;
  const failed = hosts.filter((host) => host.status === 'error').length;
  const working = hosts.length - done - failed;
  const parts = [done + ' of ' + hosts.length + ' done'];
  if (failed > 0) parts.push(failed + ' failed');
  if (working > 0) parts.push(working + ' working');
  return parts.join(', ');
}

function renderTransfers(transfers) {
  const send = me && me.can_upload ? button('Send files', 'btn btn-primary', () => sendFileDialog()) : null;
  const page = [
    pageHead('Transfers', 'Send a file to several hosts at once, and follow how each one is doing.', send),
    h('div', { class: 'pill' }, count(transfers.length, 'transfer', 'transfers')),
  ];
  if (transfers.length === 0) {
    page.push(h('div', { class: 'empty' }, 'No transfers yet. Use "Send files" to put files on one or more hosts.'));
    return page;
  }

  page.push(h('table', {},
    h('thead', {}, h('tr', {},
      h('th', {}, 'Started'),
      h('th', {}, 'File'),
      h('th', {}, 'Destination'),
      h('th', {}, 'Hosts'),
      h('th', {}, 'By'))),
    h('tbody', {}, transfers.map((transfer) => {
      const failed = transfer.hosts.some((host) => host.status === 'error');
      const row = h('tr', {},
        h('td', { class: 'sub', title: new Date(transfer.created_at).toLocaleString() }, relativeTime(transfer.created_at)),
        h('td', {},
          h('a', { class: 'name', href: '#/transfers/' + transfer.id }, transfer.file_name),
          h('div', { class: 'sub' }, formatBytes(transfer.file_size))),
        h('td', { class: 'mono sub' }, transfer.dest_path + (transfer.extract ? ' (unpacked)' : '')),
        h('td', {}, h('span', { class: failed ? 'danger' : '' }, transferSummary(transfer.hosts))),
        h('td', { class: 'sub' }, transfer.started_by));
      row.addEventListener('click', () => { location.hash = '#/transfers/' + transfer.id; });
      return row;
    }))));
  return page;
}

// ----------------------------------------------------------------- Uploads

// Every file that was uploaded to the server (admin only). Uploads stay on the
// server's disk until someone deletes them here: nothing cleans them up by
// itself (D-38).
function renderUploads(files) {
  const page = [
    pageHead('Uploads', 'Files uploaded to the server for sending to hosts. They stay on its disk until you delete them.'),
    h('div', { class: 'pill' }, count(files.length, 'file', 'files') + ' · ' + formatBytes(files.reduce((sum, f) => sum + f.size, 0))),
  ];
  if (files.length === 0) {
    page.push(h('div', { class: 'empty' }, 'No uploads. A file appears here when someone uses "Send files" on the Transfers page.'));
    return page;
  }

  page.push(h('table', {},
    h('thead', {}, h('tr', {},
      h('th', {}, 'Uploaded'),
      h('th', {}, 'File'),
      h('th', {}, 'By'),
      h('th', { class: 'col-act' }, ''))),
    h('tbody', {}, files.map((file) => h('tr', { class: 'static' },
      h('td', { class: 'sub', title: new Date(file.created_at).toLocaleString() }, relativeTime(file.created_at)),
      h('td', {},
        h('span', { class: 'name' }, file.name),
        h('div', { class: 'sub' }, formatBytes(file.size))),
      h('td', { class: 'sub' }, file.uploaded_by || 'Deleted user'),
      h('td', { class: 'col-act' },
        // Publish is a quick way to the Publish dialog with this upload already chosen (D-107).
        button('Publish', 'link-button', () => publishDialog(file)),
        ' ',
        file.in_use
          // The server refuses too: this only saves a click that would fail.
          ? h('span', { class: 'sub', title: 'A transfer of this file is still running, or it has a public link that works.' }, 'In use')
          : button('Delete', 'link-button danger-text', () => deleteUploadDialog(file))))))));
  return page;
}

function deleteUploadDialog(file) {
  confirmDialog({
    title: 'Delete upload',
    message: 'Delete "' + file.name + '" (' + formatBytes(file.size) + ') from the server? This cannot be undone. ' +
      'Copies already sent to hosts are not touched, and past transfers stay in the list.',
    confirmLabel: 'Delete',
    onConfirm: () => api('DELETE', '/api/files/' + file.id),
  });
}

// ----------------------------------------------------------------- Publish

// Public download links for uploads (M19, D-107), for hosts that have no agent
// yet. Whoever may upload sees their own links; an administrator sees all.
const PUBLISH_LIFETIMES = [
  ['24h', '24 hours'], ['1h', '1 hour'], ['15m', '15 minutes'], ['7d', '7 days'], ['never', 'Never'],
];

// "Expires in 3h 20m", or what became of the link.
function publishStatus(p) {
  if (p.status === 'revoked') return h('span', { class: 'sub', title: new Date(p.revoked_at).toLocaleString() }, 'Revoked');
  if (p.status === 'expired') return h('span', { class: 'sub', title: new Date(p.expires_at).toLocaleString() }, 'Expired');
  if (!p.expires_at) return h('span', {}, h('span', { class: 'dot' }), 'Active');
  const left = Math.round((new Date(p.expires_at) - Date.now()) / 1000);
  const text = left < 60 ? 'Expires in under a minute' : 'Expires in ' + formatDuration(left);
  return h('span', { title: new Date(p.expires_at).toLocaleString() }, h('span', { class: 'dot' }), text);
}

function renderPublish(publishes) {
  const add = button('+ Publish file', 'btn btn-primary', () => publishDialog(null));
  const page = [
    pageHead('Publish', 'Give a file a download link that needs no login, for a new host that has no agent yet. Only files you publish are reachable this way.', add),
    h('div', { class: 'pill' }, count(publishes.length, 'link', 'links')),
  ];
  if (publishes.length === 0) {
    page.push(h('div', { class: 'empty' }, 'No links yet. Use "Publish file" to make one.'));
    return page;
  }

  const showBy = isAdmin();
  page.push(h('table', {},
    h('thead', {}, h('tr', {},
      h('th', {}, 'File'),
      h('th', {}, 'Note'),
      showBy ? h('th', {}, 'By') : null,
      h('th', {}, 'Status'),
      h('th', {}, 'Downloads'),
      h('th', { class: 'col-act' }, ''))),
    h('tbody', {}, publishes.map((p) => {
      const active = p.status === 'active';
      return h('tr', { class: 'static' },
        h('td', {},
          h('span', { class: 'name' }, p.name),
          h('div', { class: 'sub' }, formatBytes(p.size) + ' · ', h('span', { class: 'mono', title: p.sha256 }, p.sha256.slice(0, 12)))),
        h('td', { class: 'sub' }, p.note),
        showBy ? h('td', { class: 'sub' }, p.created_by_name || 'Deleted user') : null,
        h('td', {}, publishStatus(p)),
        h('td', { class: 'sub' }, String(p.downloads)),
        h('td', { class: 'col-act' },
          active ? button('Commands', 'link-button', () => publishCommandsDialog(p)) : null,
          ' ',
          active
            ? button('Revoke', 'link-button danger-text', () => revokePublishDialog(p))
            : button('Delete', 'link-button danger-text', () => deletePublishDialog(p))));
    }))));
  return page;
}

function revokePublishDialog(p) {
  confirmDialog({
    title: 'Revoke link',
    message: 'Stop "' + p.name + '" from being downloaded with this link? The link stops working at once. ' +
      'Copies that were already downloaded are not touched.',
    confirmLabel: 'Revoke',
    onConfirm: () => api('POST', '/api/publishes/' + p.id + '/revoke'),
  });
}

function deletePublishDialog(p) {
  confirmDialog({
    title: 'Delete link',
    message: 'Remove the record of this ' + p.status + ' link for "' + p.name + '"? The file itself stays on the server.',
    confirmLabel: 'Delete',
    onConfirm: () => api('DELETE', '/api/publishes/' + p.id),
  });
}

// Quotes for a POSIX shell: inside single quotes only the quote itself needs care.
const shQuote = (s) => "'" + String(s).replace(/'/g, "'\\''") + "'";
// And for PowerShell, where a single quote inside single quotes is doubled.
const psQuote = (s) => "'" + String(s).replace(/'/g, "''") + "'";

// The copy-paste commands for one link. The file name and the URL come from the
// server and the name is chosen by whoever uploaded, so everything is quoted for
// the shell it will be pasted into.
function publishCommands(p) {
  // The file is saved in the current directory, under its own name. The check runs only if
  // the download worked (&&), and prints "<name>: OK" or "FAILED".
  const linux = 'curl -fsSL ' + shQuote(p.url) + ' -o ' + shQuote(p.name) + ' &&\n' +
    'echo ' + shQuote(p.sha256 + '  ' + p.name) + ' | sha256sum -c';
  const windows = [
    'Invoke-WebRequest -Uri ' + psQuote(p.url) + ' -OutFile ' + psQuote(p.name),
    '# or with curl.exe:',
    '# curl.exe -fsSL ' + psQuote(p.url) + ' -o ' + psQuote(p.name),
    "if ((Get-FileHash -Algorithm SHA256 " + psQuote(p.name) + ").Hash -ieq " + psQuote(p.sha256) + ") { 'checksum OK' } else { 'CHECKSUM MISMATCH' }",
  ].join('\n');
  // JSON strings are valid YAML double-quoted strings, whatever the name holds. A relative
  // dest is the remote user's current directory (their home, over SSH).
  const ansible = [
    '- name: Download ' + JSON.stringify(p.name),
    '  ansible.builtin.get_url:',
    '    url: ' + JSON.stringify(p.url),
    '    dest: ' + JSON.stringify('./' + p.name),
    '    checksum: ' + JSON.stringify('sha256:' + p.sha256),
  ].join('\n');
  return { linux, windows, ansible };
}

// The snippets for one link, as nodes: used by the Commands dialog and right
// after a file is published.
function publishCommandNodes(p) {
  const c = publishCommands(p);
  return [
    p.expires_at
      ? h('p', { class: 'sub' }, 'This link works until ' + new Date(p.expires_at).toLocaleString() + ', or until you revoke it.')
      : h('p', { class: 'sub' }, 'This link has no end date: it works until you revoke it.'),
    h('div', { class: 'publish-section' }, 'Linux / macOS'),
    commandBlock(c.linux, true),
    h('div', { class: 'publish-section' }, 'Windows (PowerShell)'),
    commandBlock(c.windows, true),
    h('div', { class: 'publish-section' }, 'Ansible'),
    commandBlock(c.ansible, true),
    h('div', { class: 'publish-section' }, 'URL only'),
    commandBlock(p.url),
  ];
}

function publishCommandsDialog(p) {
  openDialog({
    title: 'Commands for ' + p.name,
    wide: true,
    fields: publishCommandNodes(p),
    submitLabel: 'Close',
    cancelLabel: null,
    onSubmit: async () => null,
  });
}

// Publish a file: upload a new one or pick one already on the server (D-107).
// `preselected` is an upload from the Uploads page, or null.
async function publishDialog(preselected) {
  let uploads = [];
  if (!preselected) {
    // An administrator may publish any upload, everyone else only their own.
    const list = await loadList(isAdmin() ? '/api/files' : '/api/files/mine');
    if (list === null) return;
    uploads = list;
  }

  const source = h('select', { class: 'input', name: 'source', 'aria-label': 'File' },
    h('option', { value: 'new' }, 'Upload a new file'),
    uploads.length > 0 ? h('option', { value: 'existing' }, 'Use a file already on the server') : null);
  const file = h('input', { class: 'input', type: 'file', name: 'file' });
  const fileField = field('File', file);
  const existing = h('select', { class: 'input', name: 'existing', 'aria-label': 'Upload' },
    uploads.map((f) => h('option', { value: f.id }, f.name + ' (' + formatBytes(f.size) + ')')));
  const existingField = field('Upload', existing);
  existingField.hidden = true;
  source.addEventListener('change', () => {
    const isNew = source.value === 'new';
    fileField.hidden = !isNew;
    existingField.hidden = isNew;
  });
  const lifetime = h('select', { class: 'input', name: 'expires_in', 'aria-label': 'Link lifetime' },
    PUBLISH_LIFETIMES.map(([value, label]) => h('option', { value }, label)));
  const note = h('input', { class: 'input', name: 'note', maxlength: '100', autocomplete: 'off', placeholder: 'Optional, for your own reference' });
  const status = h('div', { class: 'sub' });
  const progress = h('progress', { class: 'publish-progress', max: '1', value: '0' });
  progress.hidden = true;

  // If the upload worked but the publish did not, pressing Publish again must not
  // upload the same file twice.
  let uploadedId = null;

  const choice = preselected
    ? h('div', { class: 'field' }, h('span', {}, 'File'), h('span', { class: 'name' }, preselected.name),
      h('div', { class: 'sub' }, formatBytes(preselected.size)))
    : [field('Source', source), fileField, existingField];

  openDialog({
    title: 'Publish a file',
    fields: [
      h('p', { class: 'sub' }, 'Anyone who has the link can download this file without logging in, until the link ends. Other uploads stay private.'),
      choice,
      field('The link works for', lifetime),
      field('Note', note),
      progress,
      status,
    ],
    submitLabel: 'Publish',
    onSubmit: async () => {
      let fileId = preselected ? preselected.id : null;
      if (!fileId && source.value === 'existing') fileId = existing.value;
      if (!fileId) fileId = uploadedId;
      if (!fileId) {
        if (file.files.length === 0) return 'Choose a file to publish.';
        progress.hidden = false;
        status.textContent = 'Uploading to the server… 0%';
        const stored = await uploadFile(file.files[0], (fraction) => {
          progress.value = fraction;
          status.textContent = 'Uploading to the server… ' + Math.round(fraction * 100) + '%';
        });
        progress.hidden = true;
        status.textContent = '';
        if (!stored.ok) return errorText(stored);
        fileId = uploadedId = stored.data.id;
      }
      const made = await api('POST', '/api/publishes', { file_id: fileId, expires_in: lifetime.value, note: note.value.trim() });
      if (!made.ok) return errorText(made) + (uploadedId ? ' The file is on the server: press Publish to try again.' : '');
      location.hash = '#/publish'; // when started from the Uploads page
      return [h('p', {}, 'Published. Copy a command for the host that needs the file:'), ...publishCommandNodes(made.data)];
    },
  });
}

// One transfer, host by host. This page is redrawn by the poll like the others,
// so the statuses move from "Fetching…" to "Done" by themselves.
function renderTransfer(transfer) {
  document.title = transfer.file_name + ' · headnode';
  const working = transfer.hosts.some((host) => host.status === 'pending');

  const hostRows = transfer.hosts.map((host) => {
    let status;
    if (host.status === 'ok') status = h('span', {}, h('span', { class: 'dot' }), 'Done');
    else if (host.status === 'error') status = h('span', { class: 'danger' }, 'Failed');
    else status = h('span', { class: 'sub' }, 'Fetching…');

    const name = host.host_name
      ? h('a', { class: 'name', href: hostLink(host.agent_id) }, host.host_name)
      : h('span', { class: 'sub', title: host.agent_id }, 'Deleted host');
    return h('tr', { class: 'static' },
      h('td', {}, name),
      h('td', {}, status),
      h('td', { class: 'sub' }, host.error || ''));
  });

  const facts = [
    ['Destination', h('span', { class: 'mono' }, transfer.dest_path)],
    // A zipped folder is unpacked into the destination, with the modes it had.
    transfer.extract ? ['Unpacked', 'The file is a folder, unpacked inside the destination'] : ['Mode', h('span', { class: 'mono' }, transfer.mode)],
    ['Size', formatBytes(transfer.file_size)],
    ['Started', new Date(transfer.created_at).toLocaleString()],
    ['Started by', transfer.started_by],
  ];
  return [
    h('a', { class: 'back', href: '#/transfers' }, '← Transfers'),
    pageHead(transfer.file_name, transferSummary(transfer.hosts) + (working ? '. This page updates by itself.' : '.')),
    h('h2', {}, 'Hosts'),
    h('table', {},
      h('thead', {}, h('tr', {}, h('th', {}, 'Host'), h('th', {}, 'Status'), h('th', {}, 'Details'))),
      h('tbody', {}, hostRows)),
    h('h2', {}, 'Details'),
    h('dl', { class: 'facts' }, facts.map(([label, value]) => [h('dt', {}, label), h('dd', {}, value)])),
  ];
}

// "Send file": upload once, then every chosen host fetches it (D-03). Only hosts
// the server says we may write to are listed, and offline ones are shown but
// cannot be picked: a transfer to a host that is not there fails at once.
//
// With staged items ([{id, name, size, from, archive}]) the files are already on
// the server (the file manager's "Send to hosts" copied them there from a host),
// so there is nothing to choose or upload. An item with archive set is a zipped
// folder: it is sent with `extract`, so the hosts get the folder, not the zip.
async function sendFileDialog(staged = []) {
  const hosts = await loadList('/api/hosts');
  if (!hosts) return;
  // Not Windows hosts: file transfers are untested there (paths, modes), see D-47.
  const targets = hosts.filter((host) => host.can_files_write && !isWindows(host));
  if (targets.length === 0) {
    messageDialog('Send files', 'There are no hosts you may send files to. You need the operator role in a group that has hosts.');
    return;
  }
  const hasStaged = staged.length > 0;
  const onlyFolders = hasStaged && staged.every((item) => item.archive);

  const file = h('input', { class: 'input', type: 'file', name: 'file', multiple: '', required: hasStaged ? null : '' });
  const folder = h('input', { class: 'input', name: 'folder', value: '/tmp', required: '', autocomplete: 'off', spellcheck: 'false' });
  const name = h('input', { class: 'input', name: 'name', required: '', autocomplete: 'off', spellcheck: 'false' });
  // One file can be saved under another name. Several files, and a folder, keep
  // their own names, so there is nothing to type for them.
  function syncName() {
    const files = hasStaged ? staged : [...file.files];
    const keepsOwn = files.length > 1 || (files.length === 1 && files[0].archive === true);
    name.disabled = keepsOwn;
    name.required = !keepsOwn;
    name.placeholder = keepsOwn ? (files.length > 1 ? 'Each one keeps its own name' : 'A folder keeps its own name') : '';
    if (keepsOwn) name.value = '';
    else if (files.length === 1) name.value = files[0].name; // start with its own name
  }
  file.addEventListener('change', syncName);
  const stagedBox = h('div', { class: 'staged' });
  function drawStaged() {
    stagedBox.replaceChildren(...staged.map((item) => h('div', {},
      h('span', { class: 'name' }, item.name),
      h('span', { class: 'sub' }, ' ' + (item.archive ? 'folder, unpacked on each host' : formatBytes(item.size)) +
        (item.from ? ' · from ' + item.from : '')))));
  }
  drawStaged();
  const mode = h('input', {
    class: 'input', name: 'mode', value: '0644', required: onlyFolders ? null : '', autocomplete: 'off', pattern: '0?[0-7]{3}',
  });
  const modeField = field('Mode for files (0644 for a normal file, 0755 for a program)', mode);
  modeField.hidden = onlyFolders; // a folder keeps the modes of its files
  syncName();

  const choices = targets.map((host) => ({
    host,
    box: h('input', { type: 'checkbox', value: host.id, disabled: host.online ? null : '' }),
  }));
  const picker = h('div', { class: 'host-picker' }, choices.map(({ host, box }) =>
    h('label', { class: 'check' }, box, host.name,
      h('span', { class: 'sub' }, [host.group_name || 'No group', host.online ? 'online' : 'offline'].join(' · ')))));
  const selectAll = button('Select all online', 'link-button', () => {
    for (const { box } of choices) if (!box.disabled) box.checked = true;
  });
  const status = h('div', { class: 'sub' });
  // Run as: the accounts any of these hosts offers (administrators only: the server
  // sends the list to nobody else). A host that does not offer the one picked is
  // refused on its own and the others go ahead (D-73).
  const accounts = [...new Set(targets.flatMap((host) => (host.info && host.info.run_as) || []))].sort();
  const runAs = accounts.length === 0 ? null : h('select', { class: 'input', name: 'run_as', 'aria-label': 'Run as' },
    h('option', { value: '' }, 'The agent account on each host'),
    accounts.map((account) => h('option', { value: account }, account)));

  openDialog({
    title: 'Send to hosts',
    fields: [
      h('p', { class: 'sub' }, hasStaged
        ? 'These are now on the server. Every host you pick fetches them, checks them, and puts them in place. A file with the same name is replaced; a folder that already exists on a host is refused, and nothing on that host changes.'
        : 'The files go to the server once, then every host you pick fetches them, checks them, and puts them in place. A file with the same name is replaced.'),
      hasStaged
        ? h('div', { class: 'field' }, h('span', {}, 'What is sent'), stagedBox)
        : field('Files (one or more; each is sent to the same folder on the same hosts)', file),
      field(onlyFolders || staged.some((item) => item.archive)
        ? 'Folder on each host (must exist; a folder you send is unpacked inside it)'
        : 'Folder on each host (must exist)', folder),
      field('Save as (when sending one file)', name),
      modeField,
      ...(runAs ? [field('Save as this account (the files then belong to it; a host that does not offer it is refused)', runAs)] : []),
      h('div', { class: 'field' }, h('span', {}, 'Hosts'), picker, selectAll),
      status,
    ],
    submitLabel: 'Send',
    onSubmit: async () => {
      const chosen = hasStaged ? [] : [...file.files];
      if (!hasStaged && chosen.length === 0) return 'Choose at least one file.';
      const dir = folder.value.trim().replace(/\/+$/, '') || '/';
      if (!dir.startsWith('/')) return 'The folder must be an absolute path, starting with /.';

      // What is sent: files from the computer (uploaded now), or items that are
      // already on the server.
      const items = hasStaged ? staged.map((item) => ({ staged: item })) : chosen.map((f) => ({ file: f }));
      const nameOf = (item) => (item.file ? item.file.name : item.staged.name);
      const isFolder = (item) => Boolean(item.staged && item.staged.archive);
      const many = items.length > 1;
      const singleName = name.value.trim();
      if (!many && !isFolder(items[0]) && (!singleName || singleName.includes('/'))) {
        return 'The file name cannot be empty or contain "/".';
      }
      const selected = choices.filter(({ box }) => box.checked).map(({ host }) => host.id);
      if (selected.length === 0) return 'Pick at least one host.';

      // One transfer per item, started one after another: each has its own page
      // and its own audit lines, and the same hosts, folder and mode.
      const started = [];
      for (let i = 0; i < items.length; i++) {
        const item = items[i];
        const label = many ? '(' + (i + 1) + ' of ' + items.length + ') ' + nameOf(item) + ': ' : '';
        const fileName = many || isFolder(item) ? nameOf(item) : singleName;

        let fileId;
        let problem = null;
        if (item.staged) {
          fileId = item.staged.id;
        } else {
          status.textContent = label + 'Uploading to the server… 0%';
          const stored = await uploadFile(item.file, (fraction) => {
            status.textContent = label + 'Uploading to the server… ' + Math.round(fraction * 100) + '%';
          });
          if (stored.ok) fileId = stored.data.id;
          else problem = errorText(stored);
        }
        if (!problem) {
          status.textContent = label + 'Starting…';
          // A zipped folder is unpacked into the folder, and keeps its files' modes.
          const body = isFolder(item)
            ? { file_id: fileId, agent_ids: selected, dest_path: dir, extract: true }
            : { file_id: fileId, agent_ids: selected, dest_path: joinPath(dir, fileName), mode: mode.value.trim() };
          if (runAs && runAs.value) body.run_as = runAs.value;
          const created = await api('POST', '/api/transfers', body);
          if (created.ok) started.push(created.data.id);
          else problem = errorText(created);
        }

        if (problem) {
          if (started.length === 0) return problem;
          // Some are already on their way. Keep only the ones that were not started,
          // so pressing Send again does not send the others twice.
          if (hasStaged) {
            staged.splice(0, i);
            drawStaged();
          } else {
            const rest = new DataTransfer();
            chosen.slice(i).forEach((f) => rest.items.add(f));
            file.files = rest.files;
          }
          syncName(); // so the name box matches what is left
          return count(started.length, 'transfer', 'transfers') + ' started (see the Transfers page). Could not send "' +
            nameOf(item) + '": ' + problem + ' What is still listed was not sent: fix this and press Send again.';
        }
      }

      // One transfer: follow it host by host. Several: the list shows them all.
      location.hash = started.length === 1 ? '#/transfers/' + started[0] : '#/transfers';
      return null;
    },
  });
}

// ------------------------------------------------------------ login & sidebar

let me = null; // the logged-in user from /api/me, or null when logged out

// A copyable value block for setup secrets and URIs (no QR library needed, D-71).
function copyableValue(label, value) {
  const box = h('div', { class: 'code-block' }, value);
  const copy = button('Copy', 'btn btn-small', async () => {
    try {
      await navigator.clipboard.writeText(value);
      copy.textContent = 'Copied';
    } catch (err) {
      const range = document.createRange();
      range.selectNodeContents(box);
      getSelection().removeAllRanges();
      getSelection().addRange(range);
      copy.textContent = 'Press Ctrl+C';
    }
  });
  return h('div', { class: 'totp-field' },
    h('div', { class: 'totp-field-head' }, h('span', {}, label), copy),
    box);
}

function renderLogin() {
  document.title = 'Log in · headnode';

  const error = h('div', { class: 'form-error', role: 'alert' });
  const username = h('input', { class: 'input', name: 'username', autocomplete: 'username', required: '', autofocus: '' });
  const password = h('input', { class: 'input', name: 'password', type: 'password', autocomplete: 'current-password', required: '' });
  const code = h('input', { class: 'input', name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', placeholder: '123456', maxlength: '12', required: '' });
  const submit = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Log in');
  const body = h('div', {});
  const form = h('form', { class: 'login' },
    h('div', { class: 'org' }, h('img', { class: 'org-logo', src: '/headnode-mark.svg', alt: '' }), 'headnode'),
    body,
    error,
    submit);

  // Kept only in closure memory between step 1 (password) and step 2 (TOTP code),
  // and cleared as soon as login finishes or the user goes back.
  let stage = 'password'; // 'password' | 'required' | 'setup'
  let creds = { username: '', password: '' };

  function showPasswordStage() {
    stage = 'password';
    creds = { username: '', password: '' };
    code.value = '';
    error.textContent = '';
    form.classList.remove('login-wide');
    submit.textContent = 'Log in';
    body.replaceChildren(
      field('Username', username),
      field('Password', password));
    password.focus();
  }

  function showCodeStage(nextStage, setup) {
    stage = nextStage;
    code.value = '';
    error.textContent = '';
    form.classList.toggle('login-wide', nextStage === 'setup');
    submit.textContent = nextStage === 'setup' ? 'Verify and log in' : 'Verify';
    const back = button('Back', 'btn', () => {
      password.value = '';
      showPasswordStage();
      username.focus();
    });
    const parts = [];
    if (nextStage === 'setup') {
      parts.push(
        h('p', { class: 'sub' }, 'Two-factor authentication is required for every account. Add this key to your authenticator app (Google Authenticator, 1Password, Authy, etc.), then enter the 6-digit code.'),
        copyableValue('Secret key (Base32)', setup.secret),
        copyableValue('Authenticator URI', setup.otpauth_uri));
    } else {
      parts.push(h('p', { class: 'sub' }, 'Enter the 6-digit code from your authenticator app for ' + creds.username + '.'));
    }
    parts.push(
      field('One-time code', code),
      h('div', { class: 'login-back' }, back));
    body.replaceChildren(...parts);
    code.focus();
  }

  showPasswordStage();

  form.addEventListener('submit', async (event) => {
    event.preventDefault(); // stay on the page: we send the login with fetch
    submit.disabled = true;
    error.textContent = '';
    try {
      const payload = stage === 'password'
        ? { username: username.value, password: password.value }
        : { username: creds.username, password: creds.password, code: code.value.trim() };
      const resp = await fetch('/api/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await resp.json().catch(() => ({}));
      if (resp.ok) {
        if (data.totp_setup) {
          if (stage === 'password') {
            creds = { username: username.value, password: password.value };
            password.value = '';
            showCodeStage('setup', data);
          } else {
            error.textContent = 'Enter the 6-digit code from your authenticator app.';
            code.focus();
          }
          submit.disabled = false;
          return;
        }
        if (data.totp_required) {
          if (stage === 'password') {
            creds = { username: username.value, password: password.value };
            password.value = '';
            showCodeStage('required', null);
          } else {
            error.textContent = 'Enter the 6-digit code from your authenticator app.';
            code.focus();
          }
          submit.disabled = false;
          return;
        }
        password.value = '';
        creds = { username: '', password: '' };
        code.value = '';
        me = null;
        routeId++;
        lastKey = null;
        refresh(); // loads the page the URL points at, and /api/me
        return;
      }
      // The server explains itself: wrong password, invalid code, or "try again in N seconds".
      error.textContent = data.error || 'Login failed (HTTP ' + resp.status + ').';
      if (stage !== 'password') {
        code.select();
        code.focus();
      }
    } catch (err) {
      error.textContent = 'Cannot reach the server.';
    }
    submit.disabled = false;
  });
  return [form];
}

async function loadMe() {
  const resp = await fetch('/api/me');
  me = resp.ok ? await resp.json() : null;
  renderSidebar();
}

// The sidebar: links, and the user block at the bottom. With nobody logged in
// there is nothing to navigate to, so it is hidden.
function renderSidebar() {
  document.body.classList.toggle('logged-out', !me);
  renderNav();
  renderUserBox();
}

function renderNav() {
  const active = currentRoute().nav;
  const link = (href, label, iconPath) =>
    h('a', { href, class: href === active ? 'active' : null }, icon(iconPath), label);

  // Overview is the first page (M15, D-81); the Hosts list is the second.
  // Tunnels is for everyone: a person without a shell anywhere simply sees an empty list (or hosts without tunnels in Graph view).
  const items = [
    link('#/', 'Overview', ICON_OVERVIEW), link('#/hosts', 'Hosts', ICON_HOSTS),
    link('#/tunnels', 'Tunnels', ICON_TUNNEL),
  ];
  // Not an admin page: anyone who may send files has something to do here.
  if (me && me.can_upload) items.push(link('#/transfers', 'Transfers', ICON_TRANSFERS));
  // Publish (M19, D-107): the same people, since it makes links for their own uploads.
  if (me && me.can_upload) items.push(link('#/publish', 'Publish', ICON_PUBLISH));
  // The other dashboards, as an admin set them in Settings (D-90): other apps, so a new tab.
  // The badge is each dashboard's own Special Node (otherDashboard OD-35, D-94), not a generic icon.
  const others = [['Infra-node', me && me.infra_url, '/infra-node-sole.svg'], ['Orchestra-node', me && me.orchestra_url, '/orchestra-node-sole.svg'], ['Workflow-node', me && me.factory_url, '/workflow-node-sole.svg']]
    .filter(([, url]) => safeDashboardURL(url));
  if (others.length > 0) {
    items.push(
      h('div', { class: 'nav-label' }, 'Other dashboards'),
      others.map(([label, url, logo]) =>
        h('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, h('img', { class: 'nav-logo', src: logo, alt: '' }), label + ' ↗')));
  }
  if (isAdmin()) {
    items.push(
      h('div', { class: 'nav-label' }, 'Admin'),
      link('#/users', 'Users', ICON_USERS),
      link('#/groups', 'Groups', ICON_GROUPS),
      link('#/uploads', 'Uploads', ICON_UPLOADS),
      link('#/audit', 'Audit log', ICON_AUDIT),
      link('#/settings', 'Settings', ICON_SETTINGS));
  }
  document.getElementById('nav').replaceChildren(...items.flat());
}

function renderUserBox() {
  const box = document.getElementById('userbox');
  closeUserMenu();
  if (!me) {
    box.replaceChildren();
    renderServerLine(); // clears it
    return;
  }
  // Only the user is shown: the placeholder picture every user has (D-69), their
  // display name or else their username, and their role. The block is a button:
  // clicking it opens a small menu with Profile and Log out, so a stray click cannot
  // log anyone out.
  const trigger = h('button', { class: 'user user-button', type: 'button', 'aria-haspopup': 'menu', 'aria-expanded': 'false' },
    h('img', { class: 'avatar', src: PICTURE, alt: '' }),
    h('div', { class: 'user-text' },
      h('div', { class: 'user-name' }, displayName(me)),
      h('div', { class: 'sub' }, me.is_admin ? 'Administrator' : 'User')));
  trigger.addEventListener('click', () => {
    if (userMenu) closeUserMenu();
    else openUserMenu(box, trigger);
  });
  box.replaceChildren(trigger);
  renderServerLine();
}

let userMenu = null; // the open Log out menu, or null

function openUserMenu(box, trigger) {
  const logout = button('Log out', 'menu-item', async () => {
    closeUserMenu();
    await fetch('/api/logout', { method: 'POST' });
    me = null;
    routeId++;
    lastKey = null;
    refresh(); // the server now answers 401, which shows the login form
  });
  const profile = h('a', { class: 'menu-item', href: '#/profile', role: 'menuitem' }, 'Profile');
  profile.addEventListener('click', () => closeUserMenu());
  userMenu = h('div', { class: 'menu user-menu', role: 'menu' }, profile, logout);
  box.append(userMenu);
  trigger.setAttribute('aria-expanded', 'true');
}

function closeUserMenu() {
  if (!userMenu) return;
  userMenu.remove();
  userMenu = null;
  const trigger = document.querySelector('#userbox .user-button');
  if (trigger) trigger.setAttribute('aria-expanded', 'false');
}

// Like the folder list of the file manager: a click anywhere else, or Escape,
// closes it.
document.addEventListener('mousedown', (event) => {
  if (userMenu && !event.target.closest('#userbox')) closeUserMenu();
});
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape') closeUserMenu();
});

// "0.1.0 · up 3h 12m", under "headnode" at the top of the sidebar. The server
// sends its version and the moment it started (in /api/me), and the uptime is
// counted here, so it keeps moving without asking the server again.
function renderServerLine() {
  const line = document.getElementById('server-line');
  if (!line) return;
  if (!me || !me.server_version) {
    line.textContent = '';
    return;
  }
  const sec = Math.max(0, Math.floor((Date.now() - new Date(me.server_started_at)) / 1000));
  line.textContent = me.server_version + ' · up ' + formatDuration(sec);
}

setInterval(renderServerLine, 30000);

// ------------------------------------------------------------------- loop

const view = document.getElementById('view');
const POLL_MS = 2000; // a new host appears within about 2 s (roadmap M1)

let routeId = 0;     // changes on navigation, so a slow reply for the old page is dropped
let lastKey = null;  // what is on screen now, so an unchanged reply does not redraw

// Which page the URL asks for. Ids in the URL are checked against a strict
// pattern before they go into a request path: a host id is "a_" plus hex, a
// group id is digits. Anything else is simply the Hosts page.
// title is the browser tab title. The detail pages replace it with the name of
// the host or group once they have it.
const routes = [
  // The Overview is the page after login (M15, D-81) and what an unknown address shows. static: it asks for its
  // own data every 5 seconds (see mountOverview), so a dialog or a button is not redrawn under the hand.
  { pattern: /^#\/overview$/, url: () => '/api/alerts', render: renderOverview, nav: '#/', title: 'Overview', static: true },
  { pattern: /^#\/hosts(?:\?.*)?$/, url: () => '/api/hosts', render: renderHosts, nav: '#/hosts', title: 'Hosts' },
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)$/, url: (m) => '/api/hosts/' + m[1], render: renderHost, nav: '#/hosts', title: 'Host' },
  // static: drawn once per visit, never by the 2-second poll (see refresh).
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)\/terminal$/, url: (m) => '/api/hosts/' + m[1], render: renderTerminalPage, nav: '#/hosts', title: 'Terminal', static: true },
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)\/files$/, url: (m) => '/api/hosts/' + m[1], render: renderFilesPage, nav: '#/hosts', title: 'Files', static: true },
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)\/screen$/, url: (m) => '/api/hosts/' + m[1], render: renderScreenPage, nav: '#/hosts', title: 'Screen', static: true },
  // ?container=<name> opens that container's page once the list is loaded (the host graph's double click).
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)\/docker(\?container=[A-Za-z0-9_.%-]+)?$/, url: (m) => '/api/hosts/' + m[1], render: renderDockerPage, nav: '#/hosts', title: 'Docker', static: true },
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)\/services$/, url: (m) => '/api/hosts/' + m[1], render: renderServicesPage, nav: '#/hosts', title: 'Services', static: true },
  // static: they poll for themselves (every 5 s), so a dialog or a button is not redrawn under the hand.
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)\/network(\?view=graph)?$/, url: (m) => '/api/hosts/' + m[1], render: renderNetworkPage, nav: '#/hosts', title: 'Network', static: true },
  { pattern: /^#\/hosts\/([A-Za-z0-9_]+)\/tunnels$/, url: (m) => '/api/hosts/' + m[1], render: renderHostTunnelsPage, nav: '#/hosts', title: 'Tunnels', static: true },
  { pattern: /^#\/tunnels(\?view=graph)?$/, url: () => '/api/tunnels', render: renderTunnelsPage, nav: '#/tunnels', title: 'Tunnels', static: true },
  { pattern: /^#\/users$/, url: () => '/api/users', render: renderUsers, nav: '#/users', title: 'Users' },
  // static: it holds forms, which the 2-second poll must not redraw while someone types.
  { pattern: /^#\/profile$/, url: () => '/api/me', render: renderProfile, nav: '', title: 'Profile', static: true },
  // static: forms again. The route asks for the alert thresholds; the Telegram part asks for itself.
  { pattern: /^#\/settings$/, url: () => '/api/settings/alerts', render: renderSettings, nav: '#/settings', title: 'Settings', static: true },
  { pattern: /^#\/groups\/(\d+)$/, url: (m) => '/api/groups/' + m[1], render: renderGroup, nav: '#/groups', title: 'Group' },
  { pattern: /^#\/groups$/, url: () => '/api/groups', render: renderGroups, nav: '#/groups', title: 'Groups' },
  { pattern: /^#\/uploads$/, url: () => '/api/files', render: renderUploads, nav: '#/uploads', title: 'Uploads' },
  { pattern: /^#\/audit$/, url: () => '/api/audit?limit=' + AUDIT_PAGE_SIZE, render: renderAudit, nav: '#/audit', title: 'Audit log' },
  { pattern: /^#\/transfers\/(t_[0-9a-f]+)$/, url: (m) => '/api/transfers/' + m[1], render: renderTransfer, nav: '#/transfers', title: 'Transfer' },
  { pattern: /^#\/transfers$/, url: () => '/api/transfers', render: renderTransfers, nav: '#/transfers', title: 'Transfers' },
  { pattern: /^#\/publish$/, url: () => '/api/publishes', render: renderPublish, nav: '#/publish', title: 'Publish' },
];

function currentRoute() {
  for (const route of routes) {
    const match = location.hash.match(route.pattern);
    if (match) return { url: route.url(match), render: route.render, nav: route.nav, title: route.title, static: route.static };
  }
  return { url: '/api/alerts', render: renderOverview, nav: '#/', title: 'Overview', static: true };
}

function messagePage(backHref, backLabel, text) {
  return [h('a', { class: 'back', href: backHref }, backLabel), h('div', { class: 'empty' }, text)];
}

async function refresh() {
  if (document.hidden) return; // nobody is looking, do not poll
  const route = currentRoute();
  const myRoute = routeId;

  // A static page (the terminal) is built once per visit. Do not even ask the
  // server again: a failed poll during a server restart would otherwise
  // replace the page, and the terminal with it.
  if (route.static && lastKey === 'static:' + location.hash) return;

  // What to show is decided in two steps. The key says whether it differs from
  // what is on screen. build() makes the nodes, and only runs when the key
  // changed, because for the terminal page building means starting a terminal.
  let key;
  let build;
  try {
    const resp = await fetch(route.url);
    if (resp.status === 401) {
      // Not logged in, or the session ended. Show the form. Its key never
      // changes, so the 2-second poll leaves it alone and does not wipe what
      // is being typed.
      key = 'login';
      build = renderLogin;
      me = null;
    } else {
      // Ask who we are before drawing: the pages differ for administrators.
      if (!me) await loadMe();

      if (resp.status === 403) {
        key = 'forbidden';
        build = () => messagePage('#/hosts', '← Hosts', 'You do not have access to this page.');
      } else if (resp.status === 404) {
        key = 'not-found';
        build = () => messagePage('#/hosts', '← Hosts', 'Not found.');
      } else if (!resp.ok) {
        throw new Error('HTTP ' + resp.status);
      } else {
        const text = await resp.text();
        // The minute is part of the key because "3 minutes ago" changes without
        // the data changing.
        key = route.static ? 'static:' + location.hash : text + '@' + Math.floor(Date.now() / 60000);
        build = () => {
          document.title = route.title + ' · headnode';
          return route.render(JSON.parse(text));
        };
      }
    }
  } catch (err) {
    // The server may be restarting. Forget who we are, so the next good reply
    // asks /api/me again and the sidebar shows the new start time.
    me = null;
    key = 'error:' + err.message;
    build = () => [h('div', { class: 'notice' }, 'Cannot reach the server (' + err.message + '). Retrying…')];
  }

  if (myRoute !== routeId) return;
  if (key === 'login') renderSidebar(); // hides the sidebar
  // Do not replace the DOM while typing in the Hosts filter box; the next poll catches up.
  if (document.activeElement && document.activeElement.id === 'hosts-search') return;

  if (key === lastKey) return;
  lastKey = key;
  // Redrawing only when something changed also keeps text you selected (to copy
  // an agent id, say) from disappearing every 2 seconds.
  disposePage(); // a page that is replaced takes its terminal or file session with it
  view.replaceChildren(...build());
}

window.addEventListener('hashchange', () => {
  // The account chosen for a host lasts while you stay on that host's pages (its tabs): leave
  // them, and coming back starts as the agent's own account again (D-75).
  const onHost = location.hash.match(/^#\/hosts\/([A-Za-z0-9_]+)(\/|$)/);
  if (!onHost || onHost[1] !== hostAccount.hostId) hostAccount = { hostId: null, name: '' };
  routeId++;
  lastKey = null;
  renderNav(); // moves the highlight to the new page
  refresh();
});
document.addEventListener('visibilitychange', refresh);
setInterval(refresh, POLL_MS);
refresh();
