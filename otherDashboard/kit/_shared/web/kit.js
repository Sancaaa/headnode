// The shared regions of the dashboards' app.js (OD-36, plans/06-kit.md).
//
// Each region sits between the same begin and end markers in a tool's
// web/static/app.js. (A comment never spells a marker out: kitcheck would take
// it for one.) kitcheck compares the lines between the markers, and
// -sync copies them in. Change a region here, never in a tool. Where a region
// sits in a tool's file is the tool's choice; the functions are hoisted, and
// the constants are only read once the page runs.
//
// Nothing in a region names a tool. What differs per tool stays the tool's
// own, outside the markers. A tool that takes a region gives it these:
//   links     OTHER_DASHBOARDS, and `me` (the person logged in, or null)
//   login     `view` (the main element), showApp() after a login, and
//             leaveApp(), which stops what runs while somebody is logged in
//   account   route(), ROLE_HELP, ACTION_TEXT, RESULT_CLASS, and detailCell(e)
//             for the Details cell of a History line.
//             It also needs an openDialog({ title, body, submitLabel, danger,
//             onSubmit }): the dialog region's, or one of the tool's own.

// kit:begin dom
// h("div", {class: "x"}, "text", child) builds a DOM element. Strings become
// text nodes, never HTML: user names, host and pod names, and detail text come
// from people and machines, and anybody who can name a thing can name it
// "<img onerror=...>". So it must show up as plain text: never put such text
// into innerHTML.
function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs || {})) {
    if (value != null && value !== false) el.setAttribute(name, value);
  }
  for (const child of children.flat(Infinity)) {
    if (child != null && child !== false) el.append(child);
  }
  return el;
}

// An icon is one SVG path in a 16x16 box, built with createElementNS (SVG needs
// its own namespace) and still without innerHTML.
function icon(pathData) {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  const path = document.createElementNS(ns, 'path');
  path.setAttribute('d', pathData);
  svg.append(path);
  return svg;
}

// A button with a text label.
function button(label, className, onClick) {
  const b = h('button', { class: className, type: 'button' }, label);
  b.addEventListener('click', onClick);
  return b;
}

function pageHead(title, description, ...actions) {
  return h('header', { class: 'page-head' },
    h('div', {}, h('h1', {}, title), description ? h('p', { class: 'desc' }, description) : null),
    h('div', { class: 'page-actions' }, actions));
}

function sectionHead(title, description, ...actions) {
  return h('div', { class: 'section-head' },
    h('div', {}, h('h2', {}, title), description ? h('div', { class: 'sub' }, description) : null),
    h('div', { class: 'page-actions' }, actions));
}

function field(label, control, hint) {
  return h('label', { class: 'field' }, h('span', {}, label), control, hint ? h('span', { class: 'hint' }, hint) : null);
}

function input(attrs) {
  return h('input', { class: 'input', ...attrs });
}

function th(text, className) {
  return h('th', { class: className || null }, text);
}

function emptyText(text) {
  return h('div', { class: 'empty small' }, text);
}

// A status dot: green for good, amber for in progress, red for broken.
function dot(kind) {
  return h('span', { class: 'dot' + (kind && kind !== 'ok' ? ' ' + kind : '') });
}
// kit:end dom

// kit:begin icons
// The icons the kit's own helpers draw (16 by 16, for icon()). A tool's other
// icons are its own.
const ICON_COPY = 'M6 6h7v7.5H6zM3 10V2.5h7';
const ICON_CHECK = 'M3 8.5l3.2 3L13 4.5';
const ICON_MORE = 'M3 8h1.2M7.4 8h1.2M11.8 8h1.2';
// Copied from headnode web/app.js on 2026-12-04 (OD-34).
const ICON_EXTERNAL = 'M9 2.5h4.5V7M13.5 2.5L7.5 8.5M12 9.5v3A1 1 0 0 1 11 13.5H3.5a1 1 0 0 1-1-1V5A1 1 0 0 1 3.5 4h3';
// kit:end icons

// kit:begin links
// An address goes into an href only when it is https: the server checks the
// same when it is saved, and this keeps a bad value from ever becoming a link.
function safeDashboardURL(url) {
  return typeof url === 'string' && /^https:\/\/[^\s]+$/.test(url) ? url : '';
}

// The links under the nav: other apps, so each opens in a new tab. Nothing
// when none is set. OTHER_DASHBOARDS is the tool's own list ([key, label, logo]).
// The badge is each dashboard's own Special Node (OD-35, headnode's D-94), not a generic icon.
function otherDashboardLinks() {
  const links = (me && me.links) || {};
  const items = OTHER_DASHBOARDS
    .filter(([key]) => safeDashboardURL(links[key]))
    .map(([key, label, logo]) => h('a', { href: links[key], target: '_blank', rel: 'noopener noreferrer' },
      logo ? h('img', { class: 'nav-logo', src: logo, alt: '' }) : icon(ICON_EXTERNAL),
      label + ' ↗'));
  return items.length > 0 ? [h('div', { class: 'nav-label' }, 'Other dashboards'), ...items] : [];
}
// kit:end links

// kit:begin copy
// The clipboard API only works on https and localhost, and a dashboard is often
// opened over plain http on a LAN address. So when it refuses, a hidden text box
// is selected and copied the old way. The box goes inside the open dialog if
// there is one: the rest of the page cannot be focused while a dialog is modal.
async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch (err) { /* not allowed here: use the old way */ }
  const box = h('textarea', { class: 'clipboard-helper', readonly: '' });
  box.value = text;
  (document.querySelector('dialog[open]') || document.body).append(box);
  box.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch (err) { /* ok stays false */ }
  box.remove();
  return ok;
}

function copyButton(label, getText) {
  const b = h('button', { class: 'btn btn-small', type: 'button' }, icon(ICON_COPY), label);
  b.addEventListener('click', async () => {
    const ok = await copyText(getText());
    b.replaceChildren(icon(ok ? ICON_CHECK : ICON_COPY), ok ? 'Copied' : 'Could not copy');
    setTimeout(() => b.replaceChildren(icon(ICON_COPY), label), 1500);
  });
  return b;
}

// A line to copy: the text, and a Copy button.
function codeBlock(text) {
  return h('div', { class: 'code-block' }, h('pre', {}, text), copyButton('Copy', () => text));
}
// kit:end copy

// kit:begin menu
// The menu of a "⋯" button. At most one is open at a time.
let openMenu = null;

function closeMenu() {
  if (!openMenu) return;
  openMenu.menu.remove();
  // so the user button does not stay marked as open
  const trigger = openMenu.anchor.querySelector('[aria-expanded="true"]');
  if (trigger) trigger.setAttribute('aria-expanded', 'false');
  openMenu = null;
}

// items: [{label, run, danger}]
function rowMenu(items, label) {
  const anchor = h('div', { class: 'menu-anchor' });
  const trigger = h('button', { class: 'icon-button', type: 'button', title: label || 'More actions', 'aria-label': label || 'More actions' }, icon(ICON_MORE));
  trigger.addEventListener('click', () => {
    const wasOpen = openMenu && openMenu.anchor === anchor;
    closeMenu();
    if (wasOpen) return;
    const menu = h('div', { class: 'menu', role: 'menu' },
      items.filter(Boolean).map((item) => button(item.label, 'menu-item' + (item.danger ? ' danger-text' : ''), () => {
        closeMenu();
        item.run();
      })));
    anchor.append(menu);
    openMenu = { anchor, menu };
  });
  anchor.append(trigger);
  return anchor;
}

document.addEventListener('mousedown', (event) => {
  if (openMenu && !event.target.closest('.menu-anchor')) closeMenu();
});
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape') closeMenu();
});
// kit:end menu

// kit:begin user
// Copied from headnode web/app.js (renderUserBox) on 2026-12-04, OD-31.
const PICTURE = '/sadaharu.jpg'; // the same picture for every user (headnode's D-69)

function roleLabel(role) {
  return role.charAt(0).toUpperCase() + role.slice(1);
}

// The user block at the bottom of the sidebar: picture, name and role as one
// button. It opens a small menu with Profile and Log out, so a stray click
// cannot log anyone out (headnode's docs/design.md).
function userBlock() {
  const anchor = h('div', { class: 'menu-anchor user-anchor' });
  const trigger = h('button', { class: 'user user-button', type: 'button', 'aria-haspopup': 'menu', 'aria-expanded': 'false' },
    h('img', { class: 'avatar', src: PICTURE, alt: '' }),
    h('div', { class: 'user-text' },
      h('div', { class: 'user-name' }, me.username),
      h('div', { class: 'sub' }, roleLabel(me.role))));
  trigger.addEventListener('click', () => {
    const wasOpen = openMenu && openMenu.anchor === anchor;
    closeMenu();
    if (wasOpen) return;
    const profile = h('a', { class: 'menu-item', href: '#/profile', role: 'menuitem' }, 'Profile');
    profile.addEventListener('click', () => closeMenu());
    const logOut = button('Log out', 'menu-item danger-text', async () => {
      closeMenu();
      await api('POST', '/api/logout');
      showLogin();
    });
    const menu = h('div', { class: 'menu user-menu', role: 'menu' }, profile, logOut);
    anchor.append(menu);
    openMenu = { anchor, menu };
    trigger.setAttribute('aria-expanded', 'true');
  });
  anchor.append(trigger);
  return anchor;
}
// kit:end user

// kit:begin api
// One place for talking to the server. It never throws on an HTTP error: the
// caller looks at ok / status / data. data is always an object, and when ok is
// false data.error always holds a sentence to show, so a caller never has to
// guard against a missing body (OD-32). A 401 anywhere but the login itself
// means the session is over (it expired, or somebody ended it), so it goes
// back to the login page at once.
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
  try { data = await resp.json(); } catch (err) { /* no body, or not JSON */ }
  if (!data || typeof data !== 'object') data = {};
  if (!resp.ok && !data.error) data.error = 'Request failed (HTTP ' + resp.status + ').';
  if (resp.status === 401 && path !== '/api/login') sessionEnded();
  return { ok: resp.ok, status: resp.status, data };
}

function sessionEnded() {
  if (me) showLogin('Your session ended. Log in again.');
}

// The usual onSubmit of a dialog: send the request, and give back the error
// sentence when it failed, or nothing when it worked.
async function submitting(method, path, body) {
  const r = await api(method, path, body);
  return r.ok ? null : r.data.error;
}
// kit:end api

// kit:begin server-line
// Copied from headnode web/app.js on 2026-12-04 (OD-33).
// "3d 4h", "3h 12m" or "12m": how long the server has been up.
function formatDuration(sec) {
  const days = Math.floor(sec / 86400);
  const hours = Math.floor((sec % 86400) / 3600);
  const minutes = Math.floor((sec % 3600) / 60);
  if (days > 0) return days + 'd ' + hours + 'h';
  if (hours > 0) return hours + 'h ' + minutes + 'm';
  return minutes + 'm';
}

// The line under the tool's name: the server's version and how long it has
// been up. /api/me and the login answer carry the version and the start time;
// the browser counts the uptime, so no request is needed to keep it current.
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
// kit:end server-line

// kit:begin dialog
// A pop-up form on the browser's own <dialog>. onSubmit returns an error
// sentence to show (the dialog stays open), KEEP_OPEN when the dialog showed a
// result of its own, or nothing when it worked. With no submitLabel the dialog
// only shows something, and its one button is Close.
const KEEP_OPEN = Symbol('keep the dialog open');

function openDialog({ title, body, submitLabel, danger = false, wide = false, busyLabel = 'Working…', onSubmit }) {
  const error = h('div', { class: 'form-error', role: 'alert' });
  const submit = h('button', { class: danger ? 'btn btn-danger' : 'btn btn-primary', type: 'submit' }, submitLabel);
  const cancel = button(submitLabel ? 'Cancel' : 'Close', 'btn', () => dlg.close());
  const form = h('form', {}, h('h2', { class: 'dialog-title' }, title), body, error,
    h('div', { class: 'dialog-actions' }, cancel, submitLabel ? submit : null));
  const dlg = h('dialog', { class: wide ? 'dialog dialog-wide' : 'dialog' }, form);

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    submit.disabled = true;
    submit.textContent = busyLabel; // some actions take a few seconds
    error.textContent = '';
    const message = await onSubmit();
    if (message === KEEP_OPEN) {
      submit.disabled = false;
      submit.textContent = submitLabel;
      return;
    }
    if (message) {
      error.textContent = message;
      submit.disabled = false;
      submit.textContent = submitLabel;
      return;
    }
    dlg.close();
  });
  dlg.addEventListener('close', () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
  return dlg;
}
// kit:end dialog

// kit:begin login
// The tool's name and logo, read from the sidebar, so the login screens show
// each tool's own (OD-35) and this code names none.
function toolName() {
  return document.querySelector('.sidebar .org-text').firstElementChild.textContent.trim();
}

function loginHeading() {
  const logo = document.querySelector('.sidebar .org-logo');
  return h('div', { class: 'org' }, h('img', { class: 'org-logo', src: logo.getAttribute('src'), alt: '' }), toolName());
}

function codeInput() {
  return input({ type: 'text', name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: '12', placeholder: '123456', required: '' });
}

// The second step of a login: the password again with the one-time code. The
// password is held only in this closure, never stored.
function submitCode(form, username, password, code, error, submit) {
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    submit.disabled = true;
    error.textContent = '';
    const r = await api('POST', '/api/login', { username, password, code: code.value.trim() });
    if (!r.ok) {
      error.textContent = r.data.error;
      code.value = '';
      code.focus();
      submit.disabled = false;
      return;
    }
    me = r.data;
    showApp();
  });
}

// The login page: the sidebar is hidden (body.logged-out) and the card sits on
// the app background. Every account has two-factor authentication (OD-22), so
// a right password leads to the code step, or to setting it up the first time.
function showLogin(message) {
  me = null;
  closeMenu();
  leaveApp();
  document.title = 'Log in · ' + toolName();
  document.body.classList.add('logged-out');
  document.querySelectorAll('dialog').forEach((d) => d.close());
  document.getElementById('nav').replaceChildren();
  document.getElementById('sidebar-foot').replaceChildren();
  document.getElementById('server-line').textContent = '';

  const name = input({ type: 'text', name: 'username', autocomplete: 'username', autocapitalize: 'none', spellcheck: 'false', required: '' });
  const password = input({ type: 'password', name: 'password', autocomplete: 'current-password', required: '' });
  const error = h('div', { class: 'form-error', role: 'alert' }, message || '');
  const submit = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Log in');
  const form = h('form', { class: 'login' },
    loginHeading(),
    field('Username', name),
    field('Password', password),
    error, submit);

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    submit.disabled = true;
    error.textContent = '';
    const username = name.value;
    const pass = password.value;
    const r = await api('POST', '/api/login', { username, password: pass });
    if (!r.ok) {
      error.textContent = r.data.error;
      password.value = '';
      submit.disabled = false;
      return;
    }
    if (r.data.totp_setup) {
      showTOTPSetup(username, pass, r.data.secret, r.data.otpauth_uri);
      return;
    }
    if (r.data.totp_required) {
      showTOTPCode(username, pass);
      return;
    }
    me = r.data;
    showApp();
  });

  view.replaceChildren(form);
  name.focus();
}

function showTOTPSetup(username, password, secret, otpauthURI) {
  const code = codeInput();
  const error = h('div', { class: 'form-error', role: 'alert' });
  const submit = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Verify and log in');
  const back = button('Back', 'btn', () => showLogin());
  const form = h('form', { class: 'login login-wide' },
    loginHeading(),
    h('p', { class: 'sub' }, 'Two-factor authentication is required for every account. Add this key to your authenticator app (Google Authenticator, 1Password, Authy, etc.), then enter the 6-digit code.'),
    h('div', { class: 'login-label' }, 'Secret key (Base32)'),
    codeBlock(secret),
    h('div', { class: 'login-label' }, 'Authenticator URI'),
    codeBlock(otpauthURI),
    field('One-time code', code),
    h('div', { class: 'login-back' }, back),
    error, submit);
  submitCode(form, username, password, code, error, submit);

  view.replaceChildren(form);
  code.focus();
}

function showTOTPCode(username, password) {
  const code = codeInput();
  const error = h('div', { class: 'form-error', role: 'alert' });
  const submit = h('button', { class: 'btn btn-primary', type: 'submit' }, 'Verify');
  const back = button('Back', 'btn', () => showLogin());
  const form = h('form', { class: 'login' },
    loginHeading(),
    h('p', { class: 'sub' }, 'Enter the 6-digit code from your authenticator app for ' + username + '.'),
    field('One-time code', code),
    h('div', { class: 'login-back' }, back),
    error, submit);
  submitCode(form, username, password, code, error, submit);

  view.replaceChildren(form);
  code.focus();
}
// kit:end login

// kit:begin account
// The pages for the accounts: History, Users and Profile. Each tool keeps its
// own words for them (ROLE_HELP, ACTION_TEXT, RESULT_CLASS, detailCell).
function notice(text) {
  return h('div', { class: 'notice' }, text);
}

function when(unixSeconds) {
  return unixSeconds ? new Date(unixSeconds * 1000).toLocaleString() : '—';
}

// History: who did what, newest first, 50 at a time.
async function historyPage(container) {
  const body = h('tbody');
  const more = button('Load more', 'btn', () => load());
  more.hidden = true;
  const status = h('div');
  let before = 0;

  container.replaceChildren(
    pageHead('History', 'Who did what, and how it ended. Refused attempts are here too.'),
    status,
    h('table', {},
      h('thead', {}, h('tr', {}, th('When'), th('Who'), th('What'), th('Target'), th('Result'), th('Details'))),
      body),
    h('div', { class: 'toolbar' }, more));

  async function load() {
    more.disabled = true;
    const r = await api('GET', '/api/history?limit=50' + (before ? '&before=' + before : ''));
    more.disabled = false;
    if (!r.ok) {
      status.replaceChildren(notice(r.data.error));
      return;
    }
    status.replaceChildren();
    for (const e of r.data.events) {
      body.append(h('tr', {},
        h('td', { class: 'num' }, when(e.at)),
        h('td', { title: e.ip || null }, e.username || h('span', { class: 'sub' }, 'not logged in')),
        h('td', {}, ACTION_TEXT[e.action] || e.action),
        h('td', {}, e.target),
        h('td', {}, h('span', { class: RESULT_CLASS[e.result] || '' }, e.result)),
        h('td', { class: 'wrap sub' }, detailCell(e))));
      before = e.id;
    }
    more.hidden = !r.data.more;
    if (body.children.length === 0) status.replaceChildren(emptyText('Nothing has happened yet.'));
  }
  await load();
}

const ROLES = ['viewer', 'operator', 'admin'];

function roleSelect(current) {
  return h('select', { class: 'input' },
    ROLES.map((role) => h('option', { value: role, selected: role === current }, role + ' — ' + ROLE_HELP[role])));
}

async function usersPage(container) {
  const r = await api('GET', '/api/users');
  if (!r.ok) {
    container.replaceChildren(pageHead('Users'), notice(r.data.error));
    return;
  }
  const users = r.data.users;

  // Nobody changes their own account here: the server refuses it as well, and
  // the menu is simply not offered for the row of the person looking.
  const rows = users.map((u) => {
    const isMe = u.id === me.id;
    const base = '/api/users/' + u.id;
    return h('tr', {},
      h('td', { class: 'name' }, u.username, isMe ? h('span', { class: 'tag' }, 'you') : null),
      h('td', {}, u.role),
      h('td', {}, dot(u.disabled ? 'off' : 'ok'), u.disabled ? 'Disabled' : 'Active'),
      h('td', { class: 'sub' }, u.totp_enabled ? 'Enabled' : 'Not set up'),
      h('td', { class: 'num sub' }, when(u.created_at)),
      h('td', { class: 'col-act' }, isMe ? null : rowMenu([
        { label: 'Change role…', run: () => changeRoleDialog(u) },
        { label: 'Reset password…', run: () => resetPasswordDialog(u) },
        { label: 'Reset OTP…', run: () => resetOTPDialog(u) },
        u.disabled
          ? { label: 'Enable', run: async () => { await api('POST', base + '/enable'); route(); } }
          : { label: 'Disable…', danger: true, run: () => disableDialog(u) },
      ])));
  });

  container.replaceChildren(
    pageHead('Users', 'The people who can log in, and what each may do.',
      button('Create user', 'btn btn-primary', createUserDialog)),
    h('table', {},
      h('thead', {}, h('tr', {}, th('Name'), th('Role'), th('Status'), th('OTP'), th('Created'), th('', 'col-act'))),
      h('tbody', {}, rows)));
}

function createUserDialog() {
  const name = input({ type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', required: '' });
  const password = input({ type: 'password', autocomplete: 'new-password', required: '' });
  const role = roleSelect('viewer');
  openDialog({
    title: 'Create user',
    submitLabel: 'Create',
    body: [
      field('Username', name, 'Lowercase letters, digits, dot, dash or underscore.'),
      field('Password', password, 'At least 10 characters. Tell them to change it on their Profile page. They set up an authenticator app at their first login.'),
      field('Role', role),
    ],
    onSubmit: async () => {
      const message = await submitting('POST', '/api/users', { username: name.value, password: password.value, role: role.value });
      if (!message) route();
      return message;
    },
  });
}

function changeRoleDialog(u) {
  const role = roleSelect(u.role);
  openDialog({
    title: 'Change role of ' + u.username,
    submitLabel: 'Change role',
    body: [field('Role', role)],
    onSubmit: async () => {
      const message = await submitting('POST', '/api/users/' + u.id + '/role', { role: role.value });
      if (!message) route();
      return message;
    },
  });
}

function resetPasswordDialog(u) {
  const password = input({ type: 'password', autocomplete: 'new-password', required: '' });
  openDialog({
    title: 'Reset the password of ' + u.username,
    submitLabel: 'Reset password',
    body: [
      h('p', {}, 'They are signed out everywhere at once, and log in with the new password.'),
      field('New password', password, 'At least 10 characters.'),
    ],
    onSubmit: async () => {
      const message = await submitting('POST', '/api/users/' + u.id + '/password', { password: password.value });
      if (!message) route();
      return message;
    },
  });
}

function resetOTPDialog(u) {
  openDialog({
    title: 'Reset authenticator for ' + u.username + '?',
    submitLabel: 'Reset OTP',
    danger: true,
    body: [h('p', {}, 'They are signed out everywhere at once and must set up a new authenticator app on their next login.')],
    onSubmit: async () => {
      const message = await submitting('POST', '/api/users/' + u.id + '/totp-reset');
      if (!message) route();
      return message;
    },
  });
}

function disableDialog(u) {
  openDialog({
    title: 'Disable ' + u.username + '?',
    submitLabel: 'Disable',
    danger: true,
    body: [h('p', {}, 'They are signed out at once and cannot log in until you enable them again. Their History stays.')],
    onSubmit: async () => {
      const message = await submitting('POST', '/api/users/' + u.id + '/disable');
      if (!message) route();
      return message;
    },
  });
}

async function profilePage(container) {
  const r = await api('GET', '/api/me/sessions');
  const sessions = r.ok ? r.data.sessions : [];

  const others = sessions.filter((s) => !s.current).length;
  const signOutOthers = button('Sign out everywhere else', 'btn', async () => {
    signOutOthers.disabled = true;
    await api('POST', '/api/me/sessions/revoke-others');
    route();
  });
  signOutOthers.disabled = others === 0;

  container.replaceChildren(
    pageHead('Profile'),
    h('dl', { class: 'facts' },
      h('dt', {}, 'Username'), h('dd', {}, me.username),
      h('dt', {}, 'Role'), h('dd', {}, me.role, h('span', { class: 'sub' }, ' — ' + ROLE_HELP[me.role])),
      h('dt', {}, 'Password'), h('dd', {}, button('Change password…', 'btn btn-small', changePasswordDialog)),
      h('dt', {}, 'Two-factor authentication'), h('dd', {},
        me.totp_enabled ? 'Enabled (TOTP)' : 'Not set up',
        me.totp_enabled ? button('Reset authenticator…', 'btn btn-small', resetMyTOTPDialog) : null)),
    sectionHead('Sessions', 'Where you are logged in. A session ends after seven days.', signOutOthers),
    r.ok
      ? h('table', {},
        h('thead', {}, h('tr', {}, th('Signed in'), th('Last used'), th('From'), th('Browser'))),
        h('tbody', {}, sessions.map((s) => h('tr', {},
          h('td', { class: 'num' }, when(s.created_at), s.current ? h('span', { class: 'tag' }, 'this one') : null),
          h('td', { class: 'num' }, when(s.last_used_at)),
          h('td', {}, s.ip),
          h('td', { class: 'wrap sub', title: s.user_agent }, s.user_agent.slice(0, 60))))))
      : notice(r.data.error));
}

function changePasswordDialog() {
  const current = input({ type: 'password', autocomplete: 'current-password', required: '' });
  const next = input({ type: 'password', autocomplete: 'new-password', required: '' });
  const again = input({ type: 'password', autocomplete: 'new-password', required: '' });
  openDialog({
    title: 'Change your password',
    submitLabel: 'Change password',
    body: [
      field('Current password', current),
      field('New password', next, 'At least 10 characters. Your other sessions are signed out.'),
      field('New password again', again),
    ],
    onSubmit: async () => {
      if (next.value !== again.value) return 'The two new passwords are not the same.';
      const message = await submitting('POST', '/api/me/password', { current: current.value, new: next.value });
      if (!message) route();
      return message;
    },
  });
}

function resetMyTOTPDialog() {
  const password = input({ type: 'password', autocomplete: 'current-password', required: '' });
  const code = codeInput();
  openDialog({
    title: 'Reset your authenticator',
    submitLabel: 'Reset authenticator',
    danger: true,
    body: [
      h('p', {}, 'This signs you out everywhere and clears your current authenticator key. You will set up a new authenticator on your next login.'),
      field('Current password', password),
      field('Current one-time code', code, 'Enter the 6-digit code from your current authenticator app.'),
    ],
    onSubmit: async () => {
      const message = await submitting('POST', '/api/me/totp/reset', { password: password.value, code: code.value });
      if (!message) showLogin('Your authenticator was reset. Log in to set up a new one.');
      return message;
    },
  });
}
// kit:end account
