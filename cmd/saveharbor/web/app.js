/*
 * SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
 * https://github.com/mehmetonurlu/saveharbor
 * SPDX-License-Identifier: GPL-3.0-only
 * Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
 * and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
 */
'use strict';
/* SaveHarbor UI — made by Mehmet Onurlu with Claude */

const T = new URLSearchParams(location.search).get('t') || '';
const $ = (s, r = document) => r.querySelector(s);
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

const S = {
  games: [], settings: {}, google: {}, manifest: {}, version: '', autostart: false, dataDir: '',
  rev: -1, running: {}, runExe: {}, runAt: Date.now(), busy: {}, scanning: false, lastEvent: 0, firstPoll: true,
  query: '', filter: 'all', sort: pref('sort', 'time'), group: pref('group', 'none'), store: pref('store', 'all'), stores: {},
  detailId: null, tab: 'general', detail: null, cloud: null, cloudFor: '', mods: null, loading: {},
  profile: null, cmp: {}, welcomed: false, upd: {},
  tl: pref('tl', 'all'), removed: null, crash: null, sentry: false, found: 0,
  tlVer: 'all', tlWorld: 'all', // 0.9.6: Minecraft zaman çizelgesinde seçili sürüm ve dünya ('' = eski, bütün dünyaları kapsayan yedekler)
};
// 0.9.3: the user builds the library from the games found on this PC (setup wizard / Settings → Game folders).
const manualLib = () => !!(S.settings && S.settings.libraryMode === 'manual');

const I = {
  play: '<svg viewBox="0 0 24 24"><path d="M7 4v16l13-8z"/></svg>',
  cloud: '<svg viewBox="0 0 24 24"><path d="M19 18H7a5 5 0 0 1-.9-9.9A6 6 0 0 1 17.6 9 4.5 4.5 0 0 1 19 18z"/></svg>',
  up: '<svg viewBox="0 0 24 24"><path d="M12 4l6 6h-4v6h-4v-6H6zM5 18h14v2H5z"/></svg>',
  down: '<svg viewBox="0 0 24 24"><path d="M12 20l-6-6h4V8h4v6h4zM5 4h14v2H5z"/></svg>',
  cloudDown: '<svg viewBox="0 0 24 24"><path fill-rule="evenodd" d="M19 19H7a5 5 0 0 1-.9-9.9A6 6 0 0 1 17.6 10 4.5 4.5 0 0 1 19 19zM11 9.5v4.5H8.5l3.5 4 3.5-4H13V9.5z"/></svg>',
  google: '<svg viewBox="0 0 24 24"><path d="M21.6 12.2c0-.7-.1-1.4-.2-2H12v3.8h5.4a4.6 4.6 0 0 1-2 3v2.5h3.2c1.9-1.7 3-4.3 3-7.3zM12 22c2.7 0 5-.9 6.6-2.4l-3.2-2.5c-.9.6-2 1-3.4 1-2.6 0-4.8-1.8-5.6-4.1H3.1v2.6A10 10 0 0 0 12 22zM6.4 14a6 6 0 0 1 0-3.9V7.5H3.1a10 10 0 0 0 0 9zM12 6c1.5 0 2.8.5 3.8 1.5l2.9-2.9A10 10 0 0 0 3.1 7.5L6.4 10C7.2 7.7 9.4 6 12 6z"/></svg>',
  back: '<svg viewBox="0 0 24 24"><path d="M15 5l-7 7 7 7 1.4-1.4L10.8 12l5.6-5.6z"/></svg>',
  star: '<svg viewBox="0 0 24 24"><path d="M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9z"/></svg>',
  folder: '<svg viewBox="0 0 24 24"><path d="M3 5h7l2 2h9v12H3z"/></svg>',
  x: '<svg viewBox="0 0 24 24"><path d="M6.4 5 12 10.6 17.6 5 19 6.4 13.4 12l5.6 5.6-1.4 1.4-5.6-5.6L6.4 19 5 17.6 10.6 12 5 6.4z"/></svg>',
  user: '<svg viewBox="0 0 24 24"><path d="M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9zm0 2c-4.4 0-8 2.2-8 5v2h16v-2c0-2.8-3.6-5-8-5z"/></svg>',
  plus: '<svg viewBox="0 0 24 24"><path d="M11 5h2v6h6v2h-6v6h-2v-6H5v-2h6z"/></svg>',
  trash: '<svg viewBox="0 0 24 24"><path d="M9 3h6l1 2h4v2H4V5h4zM6 9h12l-1 12H7z"/></svg>',
  search: '<svg viewBox="0 0 24 24"><path d="M10 3a7 7 0 1 0 4.2 12.6l5.1 5.1 1.4-1.4-5.1-5.1A7 7 0 0 0 10 3zm0 2a5 5 0 1 1 0 10 5 5 0 0 1 0-10z"/></svg>',
  pin: '<svg viewBox="0 0 24 24"><path d="M14.5 2.5 21.5 9.5l-1.6 1.6-1.4-.6-3.6 3.6.4 4.1-1.6 1.6-3.9-3.9L5 20.7 3.3 19l4.8-4.8-3.9-3.9 1.6-1.6 4.1.4 3.6-3.6-.6-1.4z"/></svg>',
  exp: '<svg viewBox="0 0 24 24"><path d="M11 3h2v9.2l3.3-3.3 1.4 1.4-5.7 5.7-5.7-5.7 1.4-1.4 3.3 3.3zM4 18h16v3H4z"/></svg>',
  check: '<svg viewBox="0 0 24 24"><path d="M9.5 16.2 5.3 12l-1.4 1.4 5.6 5.6L20.1 8.4 18.7 7z"/></svg>',
};

// ---------------------------------------------------------------- yardımcılar
function pref(k, def) { try { return localStorage.getItem('sh.' + k) || def; } catch (_) { return def; } }
function setPref(k, v) { try { localStorage.setItem('sh.' + k, v); } catch (_) { /* yok */ } }
const STORE_ORDER = ['steam', 'epic', 'gog', 'ea', 'ubisoft', 'battlenet', 'xbox', 'riot', ''];
const storeName = (k) => (S.stores && S.stores[k]) || (k ? k : tx("Standalone"));
// 1.2: Minecraft instance'ının launcher'ı (kartta küçük rozet). "other" ve varsayılan .minecraft rozetsiz.
const MC_LAUNCHERS = { prism: 'Prism', multimc: 'MultiMC', curseforge: 'CurseForge', modrinth: 'Modrinth', atlauncher: 'ATLauncher', gdlauncher: 'GDLauncher' };
const mcBadge = (l) => MC_LAUNCHERS[l] ? `<span class="badge st st-mc st-mc-${esc(l)}" lang="en">${esc(MC_LAUNCHERS[l])}</span>` : '';
async function api(path, body) {
  const opt = { method: body === undefined ? 'GET' : 'POST', headers: { 'X-SH-Token': T } };
  if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
  const r = await fetch(path, opt);
  let j = {};
  try { j = await r.json(); } catch (_) { /* boş */ }
  if (!r.ok) { const e = new Error(j.error || r.statusText); e.data = j; throw e; }
  return j;
}
const MON = LANG === 'tr' ? ['Oca', 'Şub', 'Mar', 'Nis', 'May', 'Haz', 'Tem', 'Ağu', 'Eyl', 'Eki', 'Kas', 'Ara'] : ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const pad = (n) => String(n).padStart(2, '0');
const valid = (d) => d && !String(d).startsWith('0001');
function fmtDate(d, time = true) {
  if (!valid(d)) return '—';
  const x = new Date(d);
  return (LANG === 'tr' ? `${x.getDate()} ${MON[x.getMonth()]} ${x.getFullYear()}` : `${MON[x.getMonth()]} ${x.getDate()}, ${x.getFullYear()}`) + (time ? ` · ${pad(x.getHours())}:${pad(x.getMinutes())}` : '');
}
function fmtAgo(d) {
  if (!valid(d)) return '—';
  const s = (Date.now() - new Date(d)) / 1000;
  if (s < 60) return tx("just now");
  if (s < 3600) return tx("{0} min ago", Math.floor(s / 60));
  if (s < 86400) return txn(Math.floor(s / 3600), "{0} hour ago", "{0} hours ago");
  const days = Math.floor(s / 86400);
  if (days === 1) return tx("yesterday");
  if (days < 30) return tx("{0} days ago", days);
  return fmtDate(d, false);
}
function fmtPlay(sec) {
  if (!sec) return tx("Never played");
  const m = Math.floor(sec / 60);
  if (m < 1) return tx("Under 1 min");
  if (m < 60) return tx("{0} min", m);
  return tx("{0} h {1} min", Math.floor(m / 60), m % 60);
}
const fmtClock = (s) => `${pad(Math.floor(s / 3600))}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}`;
const dec = (x) => (LANG === 'tr' ? x.replace('.', ',') : x);
function fmtSize(n) {
  if (!n) return '0 KB';
  if (n >= 1 << 30) return dec((n / (1 << 30)).toFixed(1)) + ' GB';
  if (n >= 1 << 20) return dec((n / (1 << 20)).toFixed(1)) + ' MB';
  return Math.max(1, Math.round(n / 1024)) + ' KB';
}
const lower = (s) => String(s || '').toLocaleLowerCase(LOC);
const byId = (id) => S.games.find((g) => g.id === id);
const img = (g, k) => `/img/${g.id}/${k}?v=${g.imgRev || 0}`;
const has = (g, k) => !!(g.images && g.images[k]);
const runSec = (id) => (S.running[id] ?? 0) + Math.floor((Date.now() - S.runAt) / 1000);
const isRunning = (id) => S.running[id] !== undefined;
const ruleCount = (g) => (g.saveRules || []).filter((r) => !(g.ignoredRules || []).includes(r)).length + (g.userRules || []).length;
const SRC = { gog: 'GOG', registry: tx("Installed program"), folder: tx("Game folder"), manual: tx("Added manually"), minecraft: 'Java' };
// 0.9.6: Minecraft'ın yedekleri sürüm ve dünya bazında tutulur.
const isSlots = (g) => !!g && g.source === 'minecraft' && (g.saveRules || []).includes('<base>/saves') && !(g.ignoredRules || []).includes('<base>/saves');
const verCmp = (a, b) => (a === 'v-unknown') - (b === 'v-unknown') || b.localeCompare(a, 'en', { numeric: true });
const verLabel = (v) => (v === 'v-unknown' ? tx("Unknown version") : v);
const sameKey = (a, b) => String(a || '').toLowerCase() === String(b || '').toLowerCase();
// Dünyanın kimliği: klasör + tohum etiketi (başka bilgisayardaki aynı adlı klasör ayrı bir dünya olabilir).
const wkey = (x) => `${x.world || x.folder || ''}#${x.seed || ''}`;
const wfolder = (k) => { const i = String(k).lastIndexOf('#'); return i < 0 ? String(k) : String(k).slice(0, i); };

// ---------------------------------------------------------------- bildirim & pencere
function toast(text, kind = 'info', route = '') {
  const el = document.createElement('div');
  el.className = `toast ${kind}${route ? ' link' : ''}`;
  el.textContent = text;
  if (route) el.onclick = () => { location.hash = route; el.remove(); };
  $('#toasts').appendChild(el);
  const ttl = kind === 'error' ? 9000 : 5500;
  setTimeout(() => { el.classList.add('out'); setTimeout(() => el.remove(), 260); }, ttl);
  while ($('#toasts').children.length > 5) $('#toasts').firstChild.remove();
}
function modal(title, bodyHTML, buttons, wide = false) {
  return new Promise((resolve) => {
    const m = $('#modal');
    m.innerHTML = `<div class="dialog ${wide ? 'wide' : ''}"><h2>${esc(title)}</h2><div class="body">${bodyHTML}</div>
      <div class="btns">${buttons.map((b, i) => `<button class="btn ${b.cls || ''}" data-i="${i}">${esc(b.label)}</button>`).join('')}</div></div>`;
    m.classList.remove('hidden');
    const close = (v) => {
      SHMotion.ghost(m); // 0.9.6: Liman temasında pencere yumuşakça kaybolur (sadece görüntü)
      m.classList.add('hidden'); m.innerHTML = ''; document.removeEventListener('keydown', onKey); resolve(v);
      if (S.pending) { S.pending = false; setTimeout(() => rerender(true), 60); }
    };
    const onKey = (e) => { if (e.key === 'Escape') close(null); };
    document.addEventListener('keydown', onKey);
    m.onclick = (e) => {
      if (e.target === m) return close(null);
      const b = e.target.closest('.btns button');
      if (b) close(buttons[+b.dataset.i].value);
    };
    m._close = close;
  });
}
const confirmBox = (title, html, okLabel = tx("OK"), cls = '') =>
  modal(title, html, [{ label: tx("Cancel"), cls: 'outline', value: false }, { label: okLabel, cls, value: true }]);

async function act(fn, okMsg) {
  try { const r = await fn(); if (okMsg && !(r && r.cancelled)) toast(okMsg, 'success'); return r; }
  catch (e) { toast(e.message, 'error'); return null; }
}

// ---------------------------------------------------------------- veri
async function loadState() {
  const st = await api('/api/state');
  SHTheme.sync(st.settings); // 0.9.6: tema ve renkler başka yerden değiştiyse uy
  Object.assign(S, { games: st.games || [], settings: st.settings, google: st.google, profile: st.profile || null, manifest: st.manifest, version: st.version, autostart: st.autostart, dataDir: st.dataDir, rev: st.rev, stores: st.stores || {}, launch: st.launch || 'installed', setupUrl: st.setupUrl || '', crash: st.crash || null, sentry: !!st.sentry, found: st.found || 0 });
  renderAccount();
  renderUpdBar();
}
async function loadDetail() {
  const id = S.detailId;
  try { const d = await api(`/api/games/${id}`); if (S.detailId === id) S.detail = d; }
  catch (e) { toast(e.message, 'error'); location.hash = '#/library'; }
}
async function loadCloud(force) {
  const id = S.detailId;
  if (!id || (S.loading.cloud && !force)) return;
  S.loading.cloud = true;
  try { const c = await api(`/api/games/${id}/cloud`); if (S.detailId === id) { S.cloud = c; S.cloudFor = id; } }
  catch (e) { if (S.detailId === id) S.cloud = { error: e.message }; }
  S.loading.cloud = false;
  if (S.detailId === id) renderDetail();
}
// Drive'daki son save ile bilgisayardakinin karşılaştırması ("Save" düğmesindeki YENİ işareti için).
async function loadCompare(id, force) {
  if (!S.google.signedIn) return null;
  const c = S.cmp[id];
  if (!force && c && (c.loading || Date.now() - c.at < 60000)) return c.data;
  S.cmp[id] = { loading: true, at: Date.now(), data: c && c.data };
  try {
    const data = await api(`/api/games/${id}/cloud-compare`);
    S.cmp[id] = { at: Date.now(), data };
  } catch (e) { S.cmp[id] = { at: Date.now(), data: null, error: e.message }; }
  if (S.detailId === id && $('#modal').classList.contains('hidden')) renderDetail();
  return S.cmp[id].data;
}
async function loadMods() {
  const id = S.detailId;
  try { const m = await api(`/api/games/${id}/mods`); if (S.detailId === id) S.mods = m; }
  catch (e) { S.mods = { folders: [], suggestions: [], error: e.message }; }
  if (S.detailId === id) renderDetail();
}

// ---------------------------------------------------------------- yönlendirme
function route() {
  const h = location.hash || '#/library';
  const parts = h.slice(2).split('/');
  const nav = parts[0] === 'settings' ? 'settings' : parts[0] === 'friends' ? 'friends' : parts[0] === 'profile' ? '' : 'library';
  document.querySelectorAll('.rail-btn').forEach((b) => b.classList.toggle('on', b.dataset.nav === nav));
  $('#railAccount').classList.toggle('cur', parts[0] === 'profile');
  if (parts[0] === 'game' && parts[1]) {
    if (S.detailId !== parts[1]) {
      S.detailId = parts[1]; S.detail = null; S.cloud = null; S.mods = null; S.tab = parts[2] || 'general';
      S.tlVer = 'all'; S.tlWorld = 'all';
      $('#view').scrollTop = 0;
      loadDetail().then(renderDetail);
      loadCompare(parts[1]);
    } else if (parts[2]) S.tab = parts[2];
    renderDetail();
  } else {
    S.detailId = null;
    if (parts[0] !== 'friends') { S.chat = null; $('#view').dataset.fr = ''; }
    if (parts[0] === 'friends') renderFriends(parts[1], parts[2]);
    else if (parts[0] === 'settings') { renderSettings(); if (parts[1] === 'update') focusUpdPanel(); }
    else if (parts[0] === 'profile') renderProfile();
    else renderLibrary();
  }
  SHMotion.after();
}
// 0.9.6: Liman temasında sayfalar kayarak gelir (başka bölüm) ya da yumuşakça değişir (aynı bölümde sekme/sohbet).
let lastHash = location.hash;
window.addEventListener('hashchange', () => { const prev = lastHash; lastHash = location.hash; route(); SHMotion.nav(prev, lastHash); });

function rerender(dataChanged) {
  // Arkadaşlar sayfası yerinde güncellenir; yazılmakta olan mesaj kaybolmaz.
  if ((location.hash || '').startsWith('#/friends') && $('#frSide')) { updateFriends(); return; }
  const a = document.activeElement;
  if (a && $('#view').contains(a) && (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA')) { S.pending = true; return; }
  if (!$('#modal').classList.contains('hidden')) { S.pending = true; return; }
  const y = $('#view').scrollTop;
  if (S.detailId && dataChanged) loadDetail().then(() => { renderDetail(); $('#view').scrollTop = y; });
  route();
  $('#view').scrollTop = y;
}
document.addEventListener('focusout', () => setTimeout(() => { if (S.pending) { S.pending = false; rerender(true); } }, 200));

// ---------------------------------------------------------------- kütüphane
function visibleGames() {
  const q = lower(S.query).trim();
  let list = S.games.filter((g) => (S.filter === 'hidden' ? g.hidden : !g.hidden));
  if (S.filter === 'fav') list = list.filter((g) => g.favorite);
  if (S.filter === 'saves') list = list.filter((g) => ruleCount(g) > 0);
  if (S.filter === 'cloud') list = list.filter((g) => g.cloudCount > 0 || valid(g.lastUploadAt));
  if (S.store !== 'all') list = list.filter((g) => (g.store || '') === S.store);
  if (q) list = list.filter((g) => lower(g.name).includes(q));
  const t = (d) => (valid(d) ? new Date(d).getTime() : 0);
  const sorters = {
    recent: (a, b) => t(b.lastPlayed) - t(a.lastPlayed) || t(b.addedAt) - t(a.addedAt),
    name: (a, b) => a.name.localeCompare(b.name, LOC),
    time: (a, b) => b.playSeconds - a.playSeconds || t(b.lastPlayed) - t(a.lastPlayed) || a.name.localeCompare(b.name, LOC),
    added: (a, b) => t(b.addedAt) - t(a.addedAt),
  };
  return list.sort(sorters[S.sort] || sorters.recent);
}

function phHTML(g) {
  return `<div class="ph">${has(g, 'icon') ? `<img class="ico" src="${img(g, 'icon')}" alt="">` : ''}
    <div class="tag">${esc((SRC[g.source] || '').toLocaleUpperCase(LOC))}</div><div class="nm" lang="en">${esc(g.name)}</div></div>`;
}

function badgesHTML(g) {
  const b = [];
  if (g.store) b.push(`<span class="badge st st-${esc(g.store)}" lang="en">${esc(storeName(g.store))}</span>`);
  if (g.mcLauncher) b.push(mcBadge(g.mcLauncher));
  if (isRunning(g.id)) b.push(`<span class="badge run">● ${tx("Playing")}</span>`);
  if (S.busy[g.id]) b.push(`<span class="badge pending">${esc(S.busy[g.id])}</span>`);
  else if (g.pendingUpload && S.google.signedIn) b.push(`<span class="badge pending">${I.up} ${tx("To upload")}</span>`);
  else if (g.cloudCount > 0 || valid(g.lastUploadAt)) b.push(`<span class="badge cloud">${I.cloud} ${tx("In the cloud")}</span>`);
  if (isShowcased(g.id)) b.push(`<span class="badge shown" title="${tx("Showcased on your profile")}">${I.check} ${tx("On your profile")}</span>`);
  if (g.conflict) b.push(`<span class="badge gone" title="${tx("Two different saves")}">⚠ ${tx("Save conflict")}</span>`);
  if (g.missing) b.push(`<span class="badge gone">${tx("Uninstalled")}</span>`);
  return `<div class="badges">${b.join('')}</div>`;
}

// 1.1.0: vitrin (profilde sergilenen oyunlar)
const canShowcase = () => !!(S.soc && S.soc.signedIn && S.soc.configured && S.soc.uid);
const isShowcased = (id) => !!(S.soc && (S.soc.showcaseGames || []).includes(id));
function showBtnHTML(g) {
  if (!canShowcase() || g.hidden) return '';
  const on = isShowcased(g.id);
  return `<button class="show-hover ${on ? 'on' : ''}" data-act="showcase" data-id="${g.id}" title="${on ? tx("Click to remove it from your profile") : tx("Show this game and its play time on your profile")}">${on ? I.check + tx("On your profile") : I.star + tx("Showcase")}</button>`;
}

function cardHTML(g) {
  const cover = phHTML(g) + (has(g, 'cover') ? `<img class="cv" src="${img(g, 'cover')}" loading="lazy" alt="" onerror="this.remove()">` : '');
  const sub = isRunning(g.id) ? `<span style="color:var(--red2)">● <span data-clock="${g.id}">${fmtClock(runSec(g.id))}</span></span>` : esc(fmtPlay(g.playSeconds));
  const sb = showBtnHTML(g);
  return `<div class="card ${g.missing ? 'missing' : ''} ${sb ? 'canshow' : ''}" data-act="open" data-id="${g.id}" data-ctx-game="${g.id}">
    <div class="frame"><div class="cover">${cover}${badgesHTML(g)}
      ${g.favorite ? `<span class="fav">${I.star}</span>` : ''}${sb}
      ${!g.missing && !isRunning(g.id) ? `<button class="play-hover" data-act="play" data-id="${g.id}">${I.play}${tx("Play")}</button>` : ''}
    </div></div>
    <div class="meta"><div class="t" title="${esc(g.name)}">${esc(g.name)}</div><div class="s">${sub}</div></div></div>`;
}

function bgOf(g) {
  if (has(g, 'hero')) return img(g, 'hero');
  if (has(g, 'header')) return img(g, 'header');
  if (has(g, 'cover')) return img(g, 'cover');
  return '';
}

function featureHTML(g) {
  const bg = bgOf(g);
  const title = has(g, 'logo') ? `<img class="logo" src="${img(g, 'logo')}" alt="${esc(g.name)}">` : `<h2 lang="en">${esc(g.name)}</h2>`;
  const btn = isRunning(g.id)
    ? `<button class="play running">● ${tx("Playing")} <span data-clock="${g.id}">${fmtClock(runSec(g.id))}</span></button>`
    : g.missing ? `<button class="play missing">${tx("Uninstalled")}</button>`
    : `<button class="play" data-act="play" data-id="${g.id}">${I.play}${tx("Continue")}</button>`;
  return `<div class="feature" data-act="open" data-id="${g.id}">
    <div class="bg" style="${bg ? `background-image:url('${bg}')` : 'background:linear-gradient(135deg,var(--accDeep),var(--bgMid))'}"></div><div class="shade"></div>
    <div class="inner"><div class="kicker">${tx("Last played")}</div>${title}
      <div class="sub">${esc(fmtAgo(g.lastPlayed))} · ${tx("Total {0}", esc(fmtPlay(g.playSeconds)))}</div>${btn}</div></div>`;
}

function recentHTML(g) {
  if (!g) return `<div class="recent-item recent-empty"></div>`;
  const bg = has(g, 'header') ? img(g, 'header') : bgOf(g);
  return `<div class="recent-item" data-act="open" data-id="${g.id}" data-ctx-game="${g.id}">
    <div class="bg" style="${bg ? `background-image:url('${bg}')` : ''}"></div><div class="shade"></div>
    <div class="inner"><div class="t" lang="en">${esc(g.name)}</div><div class="s">${isRunning(g.id) ? '● ' + tx("Playing") : esc(fmtAgo(g.lastPlayed)) + ' · ' + esc(fmtPlay(g.playSeconds))}</div></div></div>`;
}

function renderLibrary() {
  $('#crumb').textContent = '// ' + tx("LIBRARY");
  const v = $('#view');
  if (!S.games.length && manualLib() && !S.scanning) {
    v.innerHTML = `<div class="page"><div class="empty">
      <h3>${S.found ? tx("Build your library") : tx("Your library is empty")}</h3>
      <p>${S.found ? txn(S.found, "SaveHarbor found {0} game on your PC. Choose the ones you want in your library; the rest stay out.", "SaveHarbor found {0} games on your PC. Choose the ones you want in your library; the rest stay out.") :
        tx("No games were found on your PC yet. If they're in another folder, point to it or add the exe by hand.")}</p>
      <div class="row">${S.found ? `<button class="btn" data-act="foundPick">${I.plus}${tx("Choose games")}</button>` : `<button class="btn" data-act="libAdd">${I.folder}${tx("Add a game folder")}</button>`}<button class="btn ghost" data-act="addExe">${I.plus}${tx("Add an exe")}</button></div>
    </div></div>`;
    return;
  }
  if (!S.games.length) {
    v.innerHTML = `<div class="page"><div class="empty">
      <h3>${S.scanning ? tx("Looking for your games") : tx("No games found yet")}</h3>
      <p>${S.scanning ? tx("Scanning your Steam, Epic, EA, Ubisoft, GOG, Battle.net and Xbox libraries and standalone games.") :
        tx("SaveHarbor scans Steam, Epic, EA, Ubisoft, GOG, Battle.net and Xbox games, installed programs and game folders automatically. If your games are in another folder, point to it or add the exe by hand.")}</p>
      <div class="row"><button class="btn" data-act="libAdd">${I.folder}${tx("Add a game folder")}</button><button class="btn ghost" data-act="addExe">${I.plus}${tx("Add an exe")}</button></div>
    </div></div>`;
    return;
  }
  const visible = !S.query && S.filter === 'all' && S.store === 'all';
  const t = (d) => (valid(d) ? new Date(d).getTime() : 0);
  const recent = S.games.filter((g) => !g.hidden && (valid(g.lastPlayed) || isRunning(g.id)))
    .sort((a, b) => (isRunning(b.id) - isRunning(a.id)) || t(b.lastPlayed) - t(a.lastPlayed)).slice(0, 4);
  const list = visibleGames();
  const filters = [['all', tx("All")], ['fav', tx("Favorites")], ['saves', tx("Saves known")], ['cloud', tx("In the cloud")], ['hidden', tx("Hidden")]];
  const counts = {};
  S.games.filter((g) => !g.hidden).forEach((g) => { counts[g.store || ''] = (counts[g.store || ''] || 0) + 1; });
  const storeOpts = STORE_ORDER.filter((k) => counts[k]).map((k) => `<option value="${k}">${esc(storeName(k))} (${counts[k]})</option>`).join('');
  let body;
  if (!list.length) body = `<div class="empty"><h3>${tx("No results")}</h3><p>${tx("No games match this filter.")}</p></div>`;
  else if (S.group === 'store') {
    body = STORE_ORDER.map((k) => {
      const gs = list.filter((g) => (g.store || '') === k);
      if (!gs.length) return '';
      const total = gs.reduce((n, g) => n + (g.playSeconds || 0), 0);
      return `<div class="group"><div class="group-title"><span class="st-dot st-${k || 'none'}"></span><span ${k ? 'lang="en"' : ''}>${esc(storeName(k))}</span><span class="dim">${txn(gs.length, "{0} game", "{0} games")} · ${esc(fmtPlay(total))}</span></div><div class="grid">${gs.map(cardHTML).join('')}</div></div>`;
    }).join('');
  } else body = `<div class="grid">${list.map(cardHTML).join('')}</div>`;
  v.innerHTML = `<div class="page">
    ${visible && recent.length ? `<div class="showcase">${featureHTML(recent[0])}<div class="recent">${[1, 2, 3].map((i) => recentHTML(recent[i])).join('')}</div></div>` : ''}
    <div class="section-title">${tx("Library")} <span class="count">${txn(list.length, "{0} game", "{0} games")}</span>
      <span class="tools">${manualLib() && S.found ? `<button class="btn outline small" data-act="foundPick" title="${tx("Games found on this PC that aren't in your library")}">${I.plus}${tx("On this PC ({0})", S.found)}</button>` : ''}<div class="chips">${filters.map(([k, l]) => `<button class="chip ${S.filter === k ? 'on' : ''}" data-act="filter" data-k="${k}">${l}</button>`).join('')}</div>
      <select class="sel" id="storeSel" title="${tx("Store")}"><option value="all">${tx("All stores")}</option>${storeOpts}</select>
      <select class="sel" id="groupSel" title="${tx("View")}"><option value="none">${tx("Single list")}</option><option value="store">${tx("By store")}</option></select>
      <select class="sel" id="sortSel" title="${tx("Sort")}"><option value="time">${tx("Most played")}</option><option value="recent">${tx("Recently played")}</option><option value="name">${tx("Name")}</option><option value="added">${tx("Date added")}</option></select></span>
    </div>
    ${body}
  </div>`;
  const ss = $('#storeSel');
  ss.value = S.store;
  if (ss.value !== S.store) { S.store = 'all'; ss.value = 'all'; }
  ss.onchange = () => { S.store = ss.value; setPref('store', S.store); renderLibrary(); };
  const gs = $('#groupSel');
  gs.value = S.group;
  gs.onchange = () => { S.group = gs.value; setPref('group', S.group); renderLibrary(); };
  const sel = $('#sortSel');
  sel.value = S.sort;
  sel.onchange = () => { S.sort = sel.value; setPref('sort', S.sort); renderLibrary(); };
}

// ---------------------------------------------------------------- oyun sayfası
function playBtnHTML(g) {
  if (g.missing) return `<button class="play missing" data-act="relocate" data-id="${g.id}" title="${tx("Game folder not found. If you moved or reinstalled it, show where it is now.")}">${I.folder}${tx("Locate")}</button>`;
  if (isRunning(g.id)) return `<button class="play running">● ${tx("Playing")} <span data-clock="${g.id}">${fmtClock(runSec(g.id))}</span></button>`;
  if (S.busy[g.id]) return `<button class="play busy">${esc(S.busy[g.id])}</button>`;
  return `<button class="play" data-act="play" data-id="${g.id}" ${g.launchUri && g.store ? `title="${esc(tx("Opens through {0}", storeName(g.store)))}"` : ''}>${I.play}${tx("Play")}</button>`;
}

// "Save" düğmesi: Drive'daki save'i bilgisayara indirir. Drive'daki daha yeniyse YENİ işareti çıkar.
function saveBtnHTML(g) {
  const c = S.cmp[g.id] && S.cmp[g.id].data;
  const fresh = S.google.signedIn && c && (c.state === 'cloudNewer' || c.state === 'noLocal');
  const off = g.missing || isRunning(g.id) || !!S.busy[g.id];
  let tip = tx("Download the save from Drive to this PC");
  if (isRunning(g.id)) tip = tx("Saves can't be downloaded while the game is running");
  else if (fresh) tip = tx("Drive has a newer save than this PC");
  else if (c && c.state === 'same') tip = tx("The save on this PC is the same as on Drive");
  return `<button class="savebtn ${fresh ? 'fresh' : ''}" data-act="cloudSave" data-id="${g.id}" ${off ? 'disabled' : ''} title="${esc(tip)}">${I.cloudDown}<span>Save</span>${fresh ? `<i class="new">${tx("New")}</i>` : ''}</button>`;
}

function cloudStat(g) {
  if (!S.google.signedIn) return `<div class="v" style="color:var(--dim)">${tx("Not connected")}</div>`;
  if (S.google.driveOk === false) return `<div class="v yellow">${tx("No Drive permission")}</div>`;
  if (S.busy[g.id]) return `<div class="v yellow">${esc(S.busy[g.id])}</div>`;
  if (g.pendingUpload) return `<div class="v yellow">${tx("Waiting to upload")}</div>`;
  if (valid(g.lastUploadAt)) return `<div class="v cyan">${tx("Backed up")} <small>${esc(fmtAgo(g.lastUploadAt))}</small></div>`;
  if (g.cloudCount > 0) return `<div class="v cyan">${txn(g.cloudCount, "{0} backup", "{0} backups")} <small>${esc(fmtAgo(g.cloudLatest))}</small></div>`;
  return `<div class="v" style="color:var(--dim)">${tx("None yet")}</div>`;
}

function renderDetail() {
  const g = byId(S.detailId);
  const v = $('#view');
  if (!g) { v.innerHTML = `<div class="page"><div class="loading">${tx("Loading")}</div></div>`; return; }
  $('#crumb').textContent = '// ' + g.name.toLocaleUpperCase('en');
  const heroBg = has(g, 'hero') ? img(g, 'hero') : bgOf(g);
  const blur = !has(g, 'hero');
  const title = has(g, 'logo') ? `<img class="logo" src="${img(g, 'logo')}" alt="${esc(g.name)}">` : `<h1 lang="en">${esc(g.name)}</h1>`;
  const tags = [storeName(g.store || '')];
  if (g.developers && g.developers.length) tags.push(g.developers[0]);
  if (g.release) tags.push(g.release);
  (g.genres || []).slice(0, 3).forEach((x) => tags.push(x));

  const nSaves = ruleCount(g);
  const tabs = [['general', tx("General")], ['saves', tx("Saves"), nSaves ? '' : '!'], ['mods', tx("Mods"), (g.modFolders || []).length || '']];
  v.innerHTML = `
    <div class="hero">
      <div class="bg ${blur ? 'blur' : ''}" style="${heroBg ? `background-image:url('${heroBg}')` : 'background:radial-gradient(800px 400px at 20% 30%,var(--accDeep),var(--bg))'}"></div>
      <div class="shade"></div>
      <a class="back" href="#/library">${I.back}${tx("Library")}</a>
      <div class="inner">${title}
        <div class="tags">${tags.map((x) => `<span>${esc(x)}</span>`).join('')}</div>
        <div class="actions"><div class="playpair">${playBtnHTML(g)}${saveBtnHTML(g)}</div>
          <button class="iconbtn" data-act="backup" data-id="${g.id}" ${nSaves ? '' : 'disabled'} title="${tx("Back up the save now (uploads to Drive)")}">${I.up}</button>
          <button class="iconbtn ${g.favorite ? 'on' : ''}" data-act="fav" data-id="${g.id}" title="${tx("Favorite")}">${I.star}</button>
          <button class="iconbtn" data-act="openDir" data-id="${g.id}" title="${tx("Open game folder")}">${I.folder}</button>
        </div>
        ${isRunning(g.id) && S.runExe[g.id] ? `<div class="runwho">${tx("Detected running program:")} <b class="mono">${esc(S.runExe[g.id])}</b>
          <button class="btn outline small" data-act="notPlaying" data-id="${g.id}" title="${tx("Press this if the program is not the game itself: it stops counting as this game and this session's time is undone.")}">${tx("Not playing")}</button></div>` : ''}
        ${conflictHTML(g)}
      </div>
    </div>
    <div class="stats">
      <div class="stat"><div class="k">${tx("Play time")}</div><div class="v">${esc(fmtPlay(g.playSeconds))}${g.playSource === 'steam' ? `<small>${tx("from Steam")}</small>` : ''}</div></div>
      <div class="stat"><div class="k">${tx("Last played")}</div><div class="v">${isRunning(g.id) ? `<span style="color:var(--red2)">${tx("Right now")}</span>` : esc(fmtAgo(g.lastPlayed))}</div></div>
      <div class="stat"><div class="k">${tx("Last backup")}</div><div class="v">${valid(g.lastBackupAt) ? esc(fmtAgo(g.lastBackupAt)) : nSaves ? tx("None yet") : `<span style="color:var(--yellow)">${tx("Save location unknown")}</span>`}</div></div>
      <div class="stat"><div class="k" lang="en">Google Drive</div>${cloudStat(g)}</div>
    </div>
    <div class="tabs">${tabs.map(([k, l, n]) => `<button class="tab ${S.tab === k ? 'on' : ''}" data-act="tab" data-k="${k}">${l}${n ? `<span class="n">${n}</span>` : ''}</button>`).join('')}</div>
    <div class="tabbody" id="tabbody"></div>`;
  const tb = $('#tabbody');
  if (S.tab === 'saves') tb.innerHTML = savesTab(g);
  else if (S.tab === 'mods') tb.innerHTML = modsTab(g);
  else tb.innerHTML = generalTab(g);
  if (S.tab === 'saves' && S.google.signedIn && S.cloud === null && !S.loading.cloud) loadCloud();
  if (S.tab === 'mods' && S.mods === null) loadMods();
  SHMotion.after();
}

function generalTab(g) {
  const d = S.detail && S.detail.game && S.detail.game.id === g.id ? S.detail.game : g;
  const kv = (k, v) => (v ? `<div class="k">${k}</div><div class="v">${v}</div>` : '');
  return `<div class="cols3">
    <div>
      <div class="panel"><h3>${tx("About")}</h3>
        ${d.description ? `<p class="desc">${esc(d.description)}</p>` : `<p>${tx("No description for this game.")} ${S.settings.onlineMeta ? tx("If I didn't recognize the game, use \"Fix info\" to search the Steam store and pick the right one.") : ''}</p>`}
        <div class="kv" style="margin-top:16px">
          ${kv(tx("Developer"), esc((d.developers || []).join(', ')))}
          ${kv(tx("Publisher"), esc((d.publishers || []).join(', ')))}
          ${kv(tx("Release"), esc(d.release))}
          ${kv(tx("Genre"), esc((d.genres || []).join(', ')))}
          ${kv('Metacritic', d.metacritic ? `<span class="pill ok">${d.metacritic}</span>` : '')}
          ${kv(tx("Info source"), d.metaSource === 'steam' ? tx("Steam store") : tx("Game files (offline)"))}
        </div>
      </div>
      <div class="panel"><h3>${tx("Appearance")}</h3>
        <div class="actions">
          <button class="btn ghost small" data-act="metaFix" data-id="${g.id}">${I.search}${tx("Fix info")}</button>
          <button class="btn ghost small" data-act="image" data-k="cover" data-id="${g.id}">${tx("Choose cover")}</button>
          <button class="btn ghost small" data-act="image" data-k="hero" data-id="${g.id}">${tx("Choose background")}</button>
          <button class="btn ghost small" data-act="image" data-k="logo" data-id="${g.id}">${tx("Choose logo")}</button>
        </div>
        <p class="note">${tx("Cover, background and logo come from the Steam store automatically; you can pick your own images if you like.")}</p>
      </div>
    </div>
    <div>
      <div class="panel"><h3>${tx("Installation")}</h3>
        <div class="kv">
          ${kv(tx("Store"), esc(storeName(g.store || '')) + (g.launchUri ? ` <span class="pill">${tx("Opens through the store")}</span>` : ''))}
          <div class="k">${tx("Folder")}</div><div class="v"><span class="mono">${esc(g.installDir)}</span>${g.missing ? `<span class="pill red">${tx("Not found")}</span>` : ''}<button class="btn outline small" data-act="relocate" data-id="${g.id}">${tx("Change location")}</button></div>
          <div class="k">Exe</div><div class="v"><span class="mono">${esc(g.exe || tx("Not selected"))}</span><button class="btn outline small" data-act="pickExe" data-id="${g.id}">${tx("Change")}</button></div>
          <div class="k" title="${tx("Play Together only works in games with LAN support")}">LAN</div><div class="v" id="lanRow" data-id="${g.id}"><span class="dim">…</span></div>
          ${(g.ignoreExes || []).length ? `<div class="k">${tx("Ignored")}</div><div class="v">${g.ignoreExes.map((x) => `<span class="pill" title="${esc(x)}">${esc(x.split(/[\\/]/).pop())} <a href="#" data-act="unignoreExe" data-id="${g.id}" data-exe="${esc(x)}" title="${tx("Count it again")}">✕</a></span>`).join(' ')}</div>` : ''}
        </div>
        <div class="field-row" style="margin-top:16px"><label>${tx("Name")}</label><input class="field" id="fName" value="${esc(g.name)}"></div>
        <div class="field-row"><label>${tx("Arguments")}</label><input class="field" id="fArgs" value="${esc(g.args || '')}" placeholder="${tx("e.g. -skipStartScreen")}"></div>
        <div class="actions"><button class="btn small" data-act="saveGeneral" data-id="${g.id}">${tx("Save changes")}</button></div>
      </div>
      <div class="panel"><h3>${tx("Library")}</h3>
        <div class="actions">
          <button class="btn ghost small" data-act="hide" data-id="${g.id}">${g.hidden ? tx("Unhide") : tx("Hide")}</button>
          <button class="btn danger small" data-act="remove" data-id="${g.id}">${tx("Remove from library")}</button>
        </div>
        <p class="note">${tx("Removing doesn't delete the game; it only takes it off the list and scans won't add it again. Your save backups stay where they are.")}</p>
      </div>
    </div></div>`;
}

// ---------------------------------------------------------------- save zaman çizelgesi (0.9.1)
const shotURL = (id, name) => `/shot/${encodeURIComponent(id)}/${encodeURIComponent(name)}?t=${encodeURIComponent(T)}`;
function dayLabel(d) {
  const x = new Date(d), now = new Date();
  const start = (t) => new Date(t.getFullYear(), t.getMonth(), t.getDate()).getTime();
  const days = Math.round((start(now) - start(x)) / 86400000);
  if (days === 0) return tx("Today");
  if (days === 1) return tx("Yesterday");
  return fmtDate(d, false);
}
const pad2 = (n) => String(n).padStart(2, '0');
const hhmm = (d) => { const x = new Date(d); return `${pad2(x.getHours())}:${pad2(x.getMinutes())}`; };

// Yereldeki ve Drive'daki yedekleri tek listede birleştirir (aynı save iki yerdeyse tek satır).
function timelineItems(d) {
  const items = [];
  const byHash = {};
  (d.backups || []).forEach((b) => {
    const it = { at: b.created, local: b, cloud: null, hash: b.hash, play: b.play || 0, reason: b.reason, size: b.size, files: b.files, machine: b.machine, shot: b.shot ? b.name : '',
      version: b.version || '', world: b.world || '', worldName: b.worldName || '', seed: b.seed || '', pinned: !!b.pinned };
    items.push(it);
    if (b.hash && b.reason !== 'geri-yukleme-oncesi' && !byHash[b.hash]) byHash[b.hash] = it;
  });
  const cloud = (S.cloud && S.cloud.backups) || [];
  cloud.forEach((c, i) => {
    const m = c.hash && byHash[c.hash];
    if (m && !m.cloud) { m.cloud = c; m.cloudNewest = i === 0; if (!m.play) m.play = c.play || 0; m.pinned = m.pinned || !!c.pinned; return; }
    items.push({ at: c.created, local: null, cloud: c, cloudNewest: i === 0, hash: c.hash, play: c.play || 0, reason: '', size: c.size, machine: c.machine, shot: '',
      version: c.version || '', world: c.world || '', worldName: c.worldName || '', seed: c.seed || '', pinned: !!c.pinned });
  });
  items.sort((a, b) => new Date(b.at) - new Date(a.at));
  return items;
}

// 0.9.6: Minecraft: önce sürüm, sonra o sürümdeki dünya seçilir.
function slotFilterHTML(d, all) {
  const vers = {};
  all.forEach((it) => { const v = it.world ? it.version : ''; vers[v] = (vers[v] || 0) + 1; });
  (d.worlds || []).forEach((w) => { if (!(w.version in vers)) vers[w.version] = 0; });
  if (S.tlVer !== 'all' && !(S.tlVer in vers)) S.tlVer = 'all';
  const vlist = Object.keys(vers).filter(Boolean).sort(verCmp);
  const vopts = [`<option value="all">${tx("All versions")}</option>`,
    ...vlist.map((v) => `<option value="${esc(v)}" ${S.tlVer === v ? 'selected' : ''}>${esc(verLabel(v))} · ${vers[v]}</option>`),
    ...('' in vers ? [`<option value="" ${S.tlVer === '' ? 'selected' : ''}>${tx("Older backups (all worlds)")} · ${vers['']}</option>`] : [])];
  const wmap = {};
  const inVer = (v) => S.tlVer === 'all' || v === S.tlVer;
  (d.worlds || []).forEach((w) => { if (inVer(w.version)) wmap[wkey(w).toLowerCase()] = { key: wkey(w), folder: w.folder, name: w.name, n: 0, here: true }; });
  all.forEach((it) => {
    if (!it.world || !inVer(it.version)) return;
    const k = wkey(it).toLowerCase();
    if (!wmap[k]) wmap[k] = { key: wkey(it), folder: it.world, name: it.worldName || it.world, n: 0, machine: it.machine };
    wmap[k].n++;
  });
  const wlist = Object.values(wmap).sort((a, b) => a.name.localeCompare(b.name));
  if (S.tlWorld !== 'all' && !wlist.some((w) => sameKey(w.key, S.tlWorld))) S.tlWorld = 'all';
  const dupName = {}, dupFolder = {};
  wlist.forEach((w) => { dupName[w.name.toLowerCase()] = (dupName[w.name.toLowerCase()] || 0) + 1; dupFolder[w.folder.toLowerCase()] = (dupFolder[w.folder.toLowerCase()] || 0) + 1; });
  const wlabel = (w) => {
    if (dupFolder[w.folder.toLowerCase()] > 1) return `${w.name} (${w.here ? tx("on this PC") : w.machine || tx("another PC")})`; // aynı klasör adlı başka bir dünya
    if (dupName[w.name.toLowerCase()] > 1 && w.folder !== w.name) return `${w.name} (${w.folder})`;
    return w.name;
  };
  const wopts = [`<option value="all">${tx("All worlds")}</option>`,
    ...wlist.map((w) => `<option value="${esc(w.key)}" ${sameKey(S.tlWorld, w.key) ? 'selected' : ''}>${esc(wlabel(w))} · ${w.n}</option>`)];
  return `<div class="tl-filter"><label>${tx("Version")}</label><select class="sel" data-act-change="tlVer">${vopts.join('')}</select>
    ${S.tlVer === '' ? '' : `<label>${tx("World")}</label><select class="sel" data-act-change="tlWorld">${wopts.join('')}</select>`}</div>`;
}
const slotMatch = (it) => (S.tlVer === 'all' || (S.tlVer === '' ? !it.world : it.version === S.tlVer)) && (S.tlWorld === 'all' || sameKey(wkey(it), S.tlWorld));

// Kovanın okunur adı: "Benim Dunyam (v1.21.4)".
function bucketLabel(g, d, bucket) {
  if (!bucket) return isSlots(g) ? tx("the older backups") : `<b>${esc(g.name)}</b>`;
  const i = bucket.indexOf('/');
  const ver = bucket.slice(0, i), folder = bucket.slice(i + 1);
  let name = folder;
  (d.worlds || []).forEach((w) => { if (sameKey(w.folder, folder)) name = w.name; });
  [...(d.backups || []), ...((S.cloud && S.cloud.backups) || [])].forEach((b) => { if (sameKey(b.world, folder) && b.worldName) name = b.worldName; });
  return `<b>${esc(name)}</b> (${esc(verLabel(ver))})`;
}

// 0.9.6: sabitli yedekler sınıra yaklaşınca / dolunca uyarı.
function limitBarHTML(g, d) {
  const L = d.limits;
  if (!L || L.pinsOutside) return '';
  const slot = isSlots(g);
  const rel = (L.buckets || []).filter((b) => b.warn && (!slot ? b.bucket === ''
    : (S.tlVer === 'all' || (S.tlVer === '' ? b.bucket === '' : b.bucket.startsWith(S.tlVer.toLowerCase() + '/'))) && (S.tlWorld === 'all' || b.bucket.endsWith('/' + wfolder(S.tlWorld).toLowerCase()))));
  return rel.map((b) => {
    const label = bucketLabel(g, d, b.bucket);
    const text = b.full ? tx("All {0} backups of {1} are pinned, so no new backup is taken. Unpin one, raise the limit or let pinned backups not count (in the Backup panel).", L.limit, label)
      : tx("{0} of {1} backups of {2} are pinned. When all are pinned, no new backup is taken.", b.pinned, L.limit, label);
    return `<div class="limitbar ${b.full ? 'full' : ''}"><b>${b.full ? tx("Limit reached") : tx("Limit almost reached")}</b><span>${text}</span>
      <small>${tx("Keep a copy of the important ones on your PC too: press {0} Export on a backup to save it to a folder of your choice.", I.exp)}</small></div>`;
  }).join('');
}

function timelineHTML(g, d) {
  const all = timelineItems(d);
  const f = S.tl;
  const slot = isSlots(g);
  const list = all.filter((it) => (f === 'all' || (f === 'pc' && it.local) || (f === 'drive' && it.cloud)) && (!slot || slotMatch(it)));
  const chips = [['all', tx("All")], ['pc', tx("This PC")], ['drive', 'Drive']].map(([k, l]) => `<button class="chip ${f === k ? 'on' : ''}" data-act="tlFilter" data-k="${k}">${l}</button>`).join('');
  let cloudNote = '';
  if (!S.google.signedIn) cloudNote = `<p class="note">${tx("Connect your Google account and your saves are also uploaded to your Drive; they come back even if you delete the game or change PCs.")} <a class="link" href="#/settings">${tx("Connect with Google")}</a></p>`;
  else if (S.cloud === null || S.loading.cloud) cloudNote = `<div class="loading" style="padding:8px 0">${tx("Checking Drive")}</div>`;
  else if (S.cloud.error) cloudNote = `<p style="color:var(--err)">${esc(S.cloud.error)} <button class="btn outline small" data-act="cloudRefresh">${tx("Try again")}</button></p>`;
  // Son geri yüklemeyi geri al: en yeni yerel yedek "geri yükleme öncesi" ve bir gün içindeyse
  const lastLocal = (d.backups || [])[0];
  const undo = lastLocal && lastLocal.reason === 'geri-yukleme-oncesi' && Date.now() - new Date(lastLocal.created) < 86400000
    ? `<div class="tl-undo"><span>${tx("You restored a save {0}. Changed your mind?", esc(fmtAgo(lastLocal.created)))}</span>
        <button class="btn outline small" data-act="restore" data-src="local" data-ref="${esc(lastLocal.name)}" data-date="${esc(lastLocal.created)}" data-id="${g.id}">${tx("Undo restore")}</button></div>` : '';
  const filters = slot ? slotFilterHTML(d, all) : '';
  if (!all.length) return `${filters}<div class="chips tl-chips">${chips}</div>${cloudNote}<p>${tx("No backups yet. Your save is backed up automatically when you close the game.")}</p>`;
  let html = '', lastDay = '';
  const cover = has(g, 'header') ? img(g, 'header') : has(g, 'cover') ? img(g, 'cover') : '';
  list.forEach((it) => {
    const day = dayLabel(it.at);
    if (day !== lastDay) { html += `<div class="tl-day">${esc(day)}</div>`; lastDay = day; }
    const thumb = it.shot
      ? `<button class="tl-shot" data-act="shotView" data-id="${g.id}" data-name="${esc(it.shot)}" data-date="${esc(it.at)}" title="${tx("Enlarge")}"><img src="${shotURL(g.id, it.shot)}" alt="" loading="lazy"></button>`
      : `<div class="tl-shot none">${cover ? `<img src="${cover}" alt="" loading="lazy">` : I.cloud}</div>`;
    const where = [it.local ? `<span class="pill">${tx("This PC")}</span>` : '', it.cloud ? `<span class="pill cyan">Drive</span>` : '', it.cloudNewest ? `<span class="pill ok">${tx("Newest on Drive")}</span>` : ''].join('');
    const reason = it.reason ? `<span class="pill ${it.reason === 'geri-yukleme-oncesi' ? 'user' : ''}">${esc(REASON[it.reason] || it.reason)}</span>` : '';
    const ver = slot ? (it.world ? `<span class="pill cyan">${esc(verLabel(it.version))}</span>` : `<span class="pill">${tx("All worlds")}</span>`) : '';
    const pinTag = it.pinned ? `<span class="pill user pin">${I.pin}${tx("Pinned")}</span>` : '';
    const wname = slot && it.world ? `<span class="tl-world" title="${esc(it.world)}">${esc(it.worldName || it.world)}</span>` : '';
    const facts = [it.play ? tx("played {0}", esc(fmtPlay(it.play))) : '', it.files ? txn(it.files, "{0} file", "{0} files") : '', it.size ? fmtSize(it.size) : '', it.machine ? esc(it.machine) : ''].filter(Boolean).join(' · ');
    const src = it.local ? 'local' : 'cloud';
    const ref = it.local ? it.local.name : it.cloud.id;
    const fname = it.local ? it.local.name : it.cloud.name;
    html += `<div class="tl-item ${it.pinned ? 'pinned' : ''}">${thumb}
      <div class="tl-main"><div class="t"><b>${hhmm(it.at)}</b>${wname} <span class="dim">${esc(fmtAgo(it.at))}</span></div>
        <div class="s">${facts}</div><div class="tl-tags">${pinTag}${ver}${reason}${where}</div></div>
      <div class="tl-acts">
        <button class="iconbtn sm pinbtn ${it.pinned ? 'on' : ''}" data-act="pin" data-id="${g.id}" data-name="${esc(fname)}" data-cloud="${esc(it.cloud ? it.cloud.id : '')}" data-ver="${esc(it.version)}" data-world="${esc(it.world)}" data-pin="${it.pinned ? '0' : '1'}"
          title="${it.pinned ? tx("Unpin") : tx("Pin: never deleted automatically")}">${I.pin}</button>
        <button class="iconbtn sm" data-act="exportBackup" data-id="${g.id}" data-src="${src}" data-ref="${esc(ref)}" title="${tx("Export: save a copy to a folder on your PC")}">${I.exp}</button>
        <button class="iconbtn sm delbtn" data-act="deleteBackup" data-id="${g.id}" data-name="${esc(fname)}" data-cloud="${esc(it.cloud ? it.cloud.id : '')}" data-local="${it.local ? '1' : ''}" data-newest="${it.cloudNewest ? '1' : ''}" data-pinned="${it.pinned ? '1' : ''}" data-date="${esc(it.at)}"
          title="${tx("Delete this backup")}">${I.trash}</button>
        <button class="btn outline small" data-act="restore" data-src="${src}" data-ref="${esc(ref)}" data-date="${esc(it.at)}" data-world="${esc(it.worldName || '')}" data-ver="${esc(it.world ? verLabel(it.version) : '')}" data-id="${g.id}" title="${tx("Go back to this save")}">${I.down}${tx("Restore")}</button></div></div>`;
  });
  if (!list.length) html = `<p class="dim">${tx("Nothing here with this filter.")}</p>`;
  return `${filters}<div class="chips tl-chips">${chips}</div>${limitBarHTML(g, d)}${undo}${cloudNote}<div class="tl">${html}</div>`;
}

// ---------------------------------------------------------------- save çakışması (0.9.1)
function conflictHTML(g) {
  const c = g.conflict;
  if (!c) return '';
  const what = c.world
    ? tx("Drive has a newer save of the world <b>{3}</b> ({4}) from <b>{0}</b> ({1}) that this PC hasn't downloaded. This PC's save of it is from {2}. Which one should continue?", esc(c.machine), esc(fmtDate(c.created)), esc(valid(c.localAt) ? fmtDate(c.localAt) : tx("now")), esc(c.worldName || c.world), esc(verLabel(c.version)))
    : tx("Drive has a newer save from <b>{0}</b> ({1}) that this PC hasn't downloaded. This PC's save is from {2}. Which one should continue?", esc(c.machine), esc(fmtDate(c.created)), esc(valid(c.localAt) ? fmtDate(c.localAt) : tx("now")));
  return `<div class="conflictbar"><div class="cb-t"><b>${tx("Two different saves")}</b>
      ${what}
      <small>${tx("Nothing has been overwritten. The other save isn't deleted either: it stays in the save timeline.")}</small></div>
    <div class="cb-b"><button class="btn small cyan" data-act="conflict" data-keep="drive" data-id="${g.id}" ${isRunning(g.id) ? 'disabled' : ''}>${I.down}${tx("Continue with Drive's")}</button>
      <button class="btn small outline" data-act="conflict" data-keep="pc" data-id="${g.id}">${I.up}${tx("Keep this PC's")}</button></div></div>`;
}

// ---------------------------------------------------------------- kaldırılan oyunlar (0.9.1)
async function loadRemoved() {
  try { S.removed = await api('/api/removed'); } catch (_) { S.removed = []; }
  const p = $('#removedPanel');
  if (p) p.innerHTML = removedHTML();
}
function removedHTML() {
  const list = S.removed || [];
  const rows = list.map((r) => `<div class="row"><div class="grow"><div class="t">${esc(r.name)}</div><div class="s mono">${esc(r.dir)}</div></div>
      <button class="btn outline small" data-act="removedRestore" data-dir="${esc(r.dir)}">${tx("Bring back")}</button></div>`).join('');
  return `<h3>${tx("Removed from the library")}</h3>
    ${S.removed === null ? `<div class="loading">${tx("Loading")}</div>` : list.length ? `<div class="list">${rows}</div>` : `<p>${tx("Nothing removed. Right-click a game in the library and choose \"Remove from library\" to hide it for good.")}</p>`}
    <p class="note">${tx("Removed games stay on your disk with their saves; scans just don't add them back. Programs that aren't games (Adobe, Blender, AutoCAD…) are left out automatically.")}</p>`;
}

// ---------------------------------------------------------------- kütüphanede sağ tık menüsü (0.9.1)
function openGameCtx(id, x, y) {
  const g = byId(id);
  if (!g) return;
  closeCtx();
  const items = [];
  if (!g.missing && !isRunning(g.id)) items.push(`<button data-act="ctxPlay" data-id="${g.id}"><b>${I.play}${tx("Play")}</b></button>`);
  items.push(`<button data-act="ctxOpen" data-id="${g.id}"><b>${I.search}${tx("Open game page")}</b></button>`);
  items.push(`<button data-act="ctxFav" data-id="${g.id}"><b>${I.star}${g.favorite ? tx("Remove from favorites") : tx("Add to favorites")}</b></button>`);
  if (canShowcase() && !g.hidden) items.push(`<button data-act="ctxShowcase" data-id="${g.id}"><b>${I.check}${isShowcased(g.id) ? tx("Remove from your profile") : tx("Showcase on your profile")}</b><span>${tx("Everyone who opens your profile sees it with its play time.")}</span></button>`);
  items.push(`<button data-act="ctxHide" data-id="${g.id}"><b>${I.x}${g.hidden ? tx("Unhide") : tx("Hide")}</b><span>${tx("Stays in the library under the Hidden filter; friends don't see you playing it.")}</span></button>`);
  items.push(`<button data-act="remove" data-id="${g.id}" ${isRunning(g.id) ? 'disabled' : ''}><b style="color:var(--err)">${I.trash}${tx("Remove from library")}</b><span>${tx("The game and its saves stay on your disk; scans won't add it back.")}</span></button>`);
  const m = document.createElement('div');
  m.id = 'ctxMenu';
  m.className = 'ctx';
  m.innerHTML = `<div class="ctx-h" lang="en">${esc(g.name)}<span style="color:var(--muted)">${esc(fmtPlay(g.playSeconds))}</span></div>${items.join('')}`;
  document.body.appendChild(m);
  const r = m.getBoundingClientRect();
  m.style.left = Math.min(x, innerWidth - r.width - 8) + 'px';
  m.style.top = Math.min(y, innerHeight - r.height - 8) + 'px';
}

// ---------------------------------------------------------------- sorun bildir (0.9.1)
async function reportFlow(withCrash) {
  const body = `<p>${tx("What happened? A sentence or two is enough (what you clicked, what you expected).")}</p>
    <textarea class="field" id="repText" rows="4" style="width:100%;height:96px;padding:10px 12px;resize:vertical;line-height:1.5" placeholder="${tx("e.g. I pressed Save on Cyberpunk and got an error")}"></textarea>
    <label class="toggle" style="margin-top:12px"><input type="checkbox" id="repLog" checked><span class="sw"></span><span class="lbl">${tx("Add the log file")}<small>${tx("Your email, Windows user name, PC name and Google keys are removed from it automatically.")}</small></span></label>
    <p class="note">${tx("The report is copied to the clipboard and GitHub opens: paste it there and send. No GitHub account? Email it to {0}.", '<span class="mono selectable">seffiiim@gmail.com</span>')}</p>`;
  const wait = modal(tx("Report a problem"), body, [{ label: tx("Cancel"), value: false, cls: 'ghost' }, { label: tx("Copy and open GitHub"), value: true }]);
  const form = { text: '', log: true };
  $('#repText').oninput = (e) => { form.text = e.target.value; };
  $('#repLog').onchange = (e) => { form.log = e.target.checked; };
  setTimeout(() => { const t = $('#repText'); if (t) t.focus(); }, 50);
  if (!(await wait)) return;
  const text = form.text, withLog = form.log;
  const r = await act(() => api('/api/diag/report', { text, log: withLog, crash: !!withCrash }));
  if (!r) return;
  try { await navigator.clipboard.writeText(r.report); toast(tx("Report copied. Paste it on the GitHub page that opens."), 'success'); }
  catch (_) { toast(tx("Couldn't copy to the clipboard; the report was saved to the log folder."), 'info'); api('/api/diag/open-logs', {}); }
  api('/api/open-url', { url: r.issueUrl });
}

const REASON = { auto: tx("Game closed"), 'oyun-ici': tx("In-game"), manual: tx("By hand"), 'geri-yukleme-oncesi': tx("Before restore") };

function savesTab(g) {
  const d = S.detail && S.detail.game && S.detail.game.id === g.id ? S.detail : null;
  if (!d) return `<div class="loading">${tx("Loading saves")}</div>`;
  const rules = d.rules || [];
  const rulesHTML = rules.length ? rules.map((r) => {
    const found = (r.resolved || []).length;
    return `<div class="row ${r.ignored ? 'off' : ''}">
      <div class="grow"><div class="t mono" title="${esc(r.display)}">${esc(r.display)}</div>
        <div class="s">${r.ignored ? tx("Ignored") : found ? txn(found, "{0} location exists on this PC", "{0} locations exist on this PC") : tx("Not on this PC yet (appears when the game saves)")}</div></div>
      ${r.registry ? `<span class="pill cyan">${tx("Registry")}</span>` : ''}<span class="pill ${r.source === 'user' ? 'user' : ''}">${r.source === 'user' ? tx("Added by you") : tx("Database")}</span>
      ${found ? `<span class="pill ok">${tx("Found")}</span>${r.registry ? '' : `<button class="btn outline small" data-act="openPath" data-id="${g.id}" data-path="${esc(r.resolved[0])}">${tx("Open")}</button>`}` : `<span class="pill no">${tx("Missing")}</span>`}
      ${r.ignored ? '' : `<button class="iconbtn" style="width:30px;height:30px" title="${tx("Remove")}" data-act="ruleRemove" data-id="${g.id}" data-rule="${esc(r.rule)}">${I.x}</button>`}
    </div>`;
  }).join('') : `<p>${tx("I couldn't recognize this game's save location. Just point to the folder with the save files and SaveHarbor will back it up.")}<br><span class="dim">${tx("Tip: most games save under <b>Documents\\My Games</b>, <b>Saved Games</b> or <b>%AppData%</b>.")}</span></p>`;
  const anyIgnored = (g.ignoredRules || []).length > 0;
  const local = d.local || {};
  const slot = isSlots(g);
  // "Bu dünyayı yedekle" sadece bu bilgisayardaki bir dünya seçiliyken
  const selWorld = slot && S.tlWorld !== 'all' && (d.worlds || []).some((w) => sameKey(wkey(w), S.tlWorld)) ? wfolder(S.tlWorld) : '';
  return `<div class="cols3">
    <div>
      <div class="panel tl-panel"><h3>${tx("Save timeline")} <span class="r">
          ${S.google.signedIn ? `<button class="btn outline small" data-act="cloudRefresh">${tx("Refresh")}</button>` : ''}
          <button class="btn outline small" data-act="openBackups" data-id="${g.id}">${I.folder}${tx("Folder")}</button></span></h3>
        ${driveWarnHTML()}${timelineHTML(g, d)}
        <p class="note">${tx("Every backup of this game, newest first: when it was made, how long you had played by then and what was on screen. Pick any point and go back to it. Before any restore, your current save is backed up separately, so you can always undo.")}</p>
      </div>
    </div>
    <div>
      <div class="panel"><h3>${tx("Save locations")} <span class="r">
          ${anyIgnored ? `<button class="btn outline small" data-act="ruleReset" data-id="${g.id}">${tx("Reset")}</button>` : ''}
          <button class="btn small" data-act="saveFolder" data-id="${g.id}">${I.plus}${tx("Add folder")}</button></span></h3>
        <div class="list">${rulesHTML}</div>
        ${g.manifestName ? `<p class="note">${tx("Save locations came from the community database (<b>{0}</b>).", esc(g.manifestName))}</p>` : ''}
      </div>
      <div class="panel"><h3>${tx("Backup")} <span class="r"><button class="btn small" data-act="backup" data-id="${g.id}" data-world="${esc(selWorld)}" ${ruleCount(g) ? '' : 'disabled'}>${I.up}${selWorld ? tx("Back up this world") : tx("Back up now")}</button></span></h3>
        <label class="toggle"><input type="checkbox" data-act-change="autoBackup" data-id="${g.id}" ${g.autoBackup ? 'checked' : ''}><span class="sw"></span>
          <span class="lbl">${tx("Back up this game automatically")}<small>${S.settings.liveBackup ? tx("The moment the game saves, and when it closes.") : tx("When the game closes.")} ${tx("No backup is made if the save hasn't changed.")}</small></span></label>
        ${d.watch && d.watch.active ? `<p class="note live"><span class="dot"></span>${tx("Game running:")} ${d.watch.dirs ? txn(d.watch.dirs, "{0} save folder is being watched; your next save will be caught.", "{0} save folders are being watched; your next save will be caught.") : tx("no save folder yet; it will be watched once the game first saves.")}</p>` : ''}
        <p class="note" style="margin-top:14px">${tx("On this PC now:")} <b>${txn(local.files || 0, "{0} file", "{0} files")} · ${fmtSize(local.size || 0)}</b>${valid(local.newest) ? ` · ${tx("last changed")} <b>${esc(fmtAgo(local.newest))}</b>` : ''}</p>
        ${slot ? `<p class="note">${(d.worlds || []).length ? txn(d.worlds.length, "Each world is backed up separately, in a folder for the game version it was last played in: {0} world on this PC.", "Each world is backed up separately, in a folder for the game version it was last played in: {0} worlds on this PC.") : tx("Each world is backed up separately, in a folder for the game version it was last played in.")} ${selWorld ? '' : tx("Pick a world in the timeline to back up just that one.")}</p>` : ''}
        ${limitsHTML(g, d)}
      </div>
    </div></div>`;
}

// 0.9.6: oyunun yedek sınırı ve sabitleme kuralı.
function limitsHTML(g, d) {
  const L = d.limits;
  if (!L) return '';
  return `<div class="limits">
      <div class="field-row"><label>${tx("Backups to keep")}</label><input class="field num" type="number" min="1" max="500" id="gKeep" value="${L.custom || ''}" placeholder="${L.default}">
        <button class="btn outline small" data-act="saveKeep" data-id="${g.id}">${tx("Save")}</button>
        ${L.custom ? `<button class="btn ghost small" data-act="resetKeep" data-id="${g.id}">${tx("Default")}</button>` : ''}</div>
      <p class="note">${L.slots ? tx("For each world, separately in every game version (default {0}).", L.default) : tx("For this game (default {0}, set in Settings).", L.default)} ${tx("When the limit is reached, the oldest backup that isn't pinned is deleted, on this PC and on Drive.")}</p>
      <label class="toggle"><input type="checkbox" data-act-change="pinsCount" data-id="${g.id}" ${L.pinsOutside ? '' : 'checked'}><span class="sw"></span>
        <span class="lbl">${tx("Pinned backups count toward the limit")}<small>${L.pinsOutside
          ? tx("Off: pin as many backups as you like; the limit only counts the ones that aren't pinned. Pinned backups pile up on Drive, so keep an eye on its space.")
          : tx("On: you're warned when pinned backups get within {0} of the limit, and once all are pinned no new backup is taken.", L.warnMargin)}</small></span></label>
    </div>`;
}

function modsTab(g) {
  if (!S.mods) return `<div class="loading">${tx("Loading mods")}</div>`;
  const m = S.mods;
  const folders = (m.folders || []).map((f) => `<div class="panel"><h3><span class="mono" style="letter-spacing:0;text-transform:none">${esc(f.key)}</span>
      <span class="r"><button class="btn small" data-act="modInstall" data-id="${g.id}" data-k="${esc(f.key)}">${I.plus}${tx("Install mod")}</button>
      <button class="btn outline small" data-act="openPath" data-id="${g.id}" data-path="${esc(f.path)}">${I.folder}${tx("Open")}</button>
      <button class="iconbtn" style="width:30px;height:30px" title="${tx("Remove from list")}" data-act="modFolderRemove" data-id="${g.id}" data-k="${esc(f.key)}">${I.x}</button></span></h3>
      <div class="list">${(f.entries || []).length ? f.entries.map((e) => `<div class="row ${e.enabled ? '' : 'off'}">
        <label class="toggle"><input type="checkbox" data-act-change="modToggle" data-id="${g.id}" data-k="${esc(f.key)}" data-name="${esc(e.name)}" ${e.enabled ? 'checked' : ''}><span class="sw"></span></label>
        <div class="grow"><div class="t">${esc(e.name)}</div><div class="s">${e.isDir ? tx("Folder") : tx("File")} · ${fmtSize(e.size)} · ${esc(fmtAgo(e.mod))}</div></div>
        <button class="iconbtn" style="width:30px;height:30px" title="${tx("Send to the Recycle Bin")}" data-act="modDelete" data-id="${g.id}" data-k="${esc(f.key)}" data-name="${esc(e.name)}">${I.trash}</button>
      </div>`).join('') : `<p>${tx("No mods in this folder.")}</p>`}</div></div>`).join('');
  return `<div class="cols3"><div>
      ${folders || `<div class="panel"><h3>${tx("No mod folder")}</h3><p>${tx("Add the folder the game reads mods from. Known folders are suggested on the right.")}</p></div>`}
    </div><div>
      <div class="panel"><h3>${tx("Mod folders")}</h3>
        ${(m.suggestions || []).length ? `<p>${tx("Known mod folders found in this game:")}</p><div class="chips" style="margin-bottom:14px">${m.suggestions.map((s) => `<button class="chip" data-act="modFolderAdd" data-id="${g.id}" data-k="${esc(s)}">+ ${esc(s)}</button>`).join('')}</div>` : ''}
        <button class="btn small" data-act="modFolderAdd" data-id="${g.id}" data-k="">${I.folder}${tx("Choose folder")}</button>
        <p class="note">${tx("<b>How does it work?</b> When you turn a mod off, its file moves to the <b>…_SaveHarbor_Kapali</b> folder next to it and the game no longer sees it. Turn it on and it comes back.<br>")}
        ${tx("<b>Install mod:</b> if the archive's layout matches the game's folder structure (e.g. <span class=\"mono\">archive/pc/mod/…</span>), it is extracted straight into the game folder and the files it overwrites are backed up to the <span class=\"mono\">_SaveHarbor_ModYedek</span> folder. .7z/.rar support uses the tool built into Windows 11.")}</p>
      </div>
    </div></div>`;
}

// ---------------------------------------------------------------- ayarlar
// ---------------------------------------------------------------- kütüphane seçimi (0.9.5)
// Games that stay when the library is started over: favorites and games added by hand.
const resettable = () => S.games.filter((g) => !g.favorite && g.source !== 'manual').length;

// setLibrary saves the choice; with reset the current games move to the "Add game" list and the list opens.
async function setLibrary(mode, reset) {
  const r = await act(() => api('/api/library-mode', { mode, reset }));
  if (!r) return false;
  await loadState();
  route();
  if (mode === 'auto') toast(tx("Games found on your PC are being added to your library."), 'success');
  else if (r.shelved) {
    toast(txn(r.shelved, "{0} game moved to the Add game list. Tick the ones you want back.", "{0} games moved to the Add game list. Tick the ones you want back."), 'success');
    await foundPicker();
  } else toast(tx("New games will wait in \"Add game\" until you add them."), 'success');
  return true;
}

// Asked once when the library was never set up (SaveHarbor updated itself from before 0.9.5).
async function maybeLibraryChoice() {
  if (!S.settings || S.settings.libraryMode) return;
  const has = resettable() > 0;
  let choice = 'manual';
  const m = $('#modal');
  const onChange = (e) => { if (e.target.name === 'libm') choice = e.target.value; };
  const wait = modal(tx("How should your library be built?"), `<p>${tx("SaveHarbor finds the games on your PC either way. You decide whether they go straight into your library.")}</p>
    <div class="libopts">
      <label class="opt"><input type="radio" name="libm" value="auto"><span class="rd"></span><div><b>${tx("Add all games to my library automatically")}</b>
        <span class="d">${tx("Every game found on your PC goes straight into your library, and games you install later are added as they're found.")}</span></div></label>
      <label class="opt"><input type="radio" name="libm" value="manual" checked><span class="rd"></span><div><b>${tx("I'll build my library myself")}<span class="rec">${tx("Recommended")}</span></b>
        <span class="d">${tx("Found games wait in a list and you add only the ones you want. Nothing lands in your library on its own.")}</span>
        ${has ? `<span class="d up">${tx("Your current games move to that list with their play time and save backups, so you can pick them again. Favorites and games you added yourself stay.")}</span>` : ''}</div></label>
    </div>
    <p class="note">${tx("You can change this later in Settings → Game folders.")}</p>`, [{ label: tx("Continue"), value: true }], true);
  m.addEventListener('change', onChange);
  const ok = await wait;
  m.removeEventListener('change', onChange);
  if (!ok) return; // closed without choosing: asked again next time
  await setLibrary(choice, choice === 'manual' && has);
}

// ---------------------------------------------------------------- bulunan oyunlar (0.9.3)
// "Add game" in a manual library: the games the scan found on this PC, to tick and add.
async function foundPicker() {
  let list;
  try { list = await api('/api/found'); } catch (e) { toast(e.message, 'error'); return; }
  const pick = new Set();
  const meta = (f) => [f.playSeconds ? tx("Played {0}", fmtPlay(f.playSeconds)) : '', f.saves ? tx("Saves backed up") : ''].filter(Boolean).join(' · ');
  const rows = list.map((f) => `<label class="pick" data-name="${esc(lower(f.name))}"><input type="checkbox" value="${esc(f.id)}"><span class="bx"></span>
      <div class="grow"><div class="t" lang="en">${esc(f.name)}</div><div class="s mono">${esc(f.dir)}</div>${meta(f) ? `<div class="m">${esc(meta(f))}</div>` : ''}</div>
      ${f.mcLauncher && MC_LAUNCHERS[f.mcLauncher] ? mcBadge(f.mcLauncher) : `<span class="badge st st-${esc(f.store || 'none')}" lang="${f.store ? 'en' : LANG}">${esc(storeName(f.store || ''))}</span>`}</label>`).join('');
  const body = list.length
    ? `<p>${tx("Tick the games you want in your library. The others stay out; you can add them here any time.")}</p>
      <div class="found-tools"><input class="field" id="fpQ" placeholder="${tx("Search games…")}" autocomplete="off" spellcheck="false">
        <button class="btn outline small" id="fpAll">${tx("Select all")}</button></div>
      <div class="found-list" id="fpList">${rows}</div>`
    : `<p>${S.scanning ? tx("Still scanning your PC; found games will show up here.") : tx("Every game found on this PC is already in your library.")}</p>
      <p class="note">${tx("If a game isn't found, add its folder under Settings → Game folders, or pick its exe.")}</p>`;
  const addLbl = (n) => (n ? tx("Add ({0})", n) : tx("Add"));
  const wait = modal(tx("Add games to your library"), body, [
    { label: tx("Pick an exe…"), cls: 'ghost', value: 'exe' },
    { label: tx("Cancel"), cls: 'outline', value: null },
    ...(list.length ? [{ label: addLbl(0), value: 'add' }] : []),
  ], true);
  const addBtn = $('#modal .btns button[data-i="2"]');
  const sync = () => { if (addBtn) { addBtn.textContent = addLbl(pick.size); addBtn.disabled = !pick.size; } };
  sync();
  const box = $('#fpList');
  if (box) {
    box.addEventListener('change', (e) => { const c = e.target; if (c.checked) pick.add(c.value); else pick.delete(c.value); sync(); });
    const shown = () => [...box.querySelectorAll('.pick')].filter((r) => r.style.display !== 'none');
    $('#fpQ').oninput = (e) => { const q = lower(e.target.value).trim(); box.querySelectorAll('.pick').forEach((r) => { r.style.display = !q || r.dataset.name.includes(q) ? '' : 'none'; }); };
    $('#fpAll').onclick = () => {
      const rs = shown().map((r) => r.querySelector('input'));
      const on = rs.some((c) => !c.checked);
      rs.forEach((c) => { c.checked = on; if (on) pick.add(c.value); else pick.delete(c.value); });
      sync();
    };
    setTimeout(() => $('#fpQ') && $('#fpQ').focus(), 30);
  }
  const r = await wait;
  if (r === 'exe') { ACT.addExe(); return; }
  if (r !== 'add' || !pick.size) return;
  const res = await act(() => api('/api/found/add', { ids: [...pick] }));
  if (!res) return;
  await loadState();
  const added = res.added || [];
  if (added.length === 1) location.hash = `#/game/${added[0]}`;
  else { if (location.hash !== '#/library') location.hash = '#/library'; route(); }
}

function renderSettings() {
  $('#crumb').textContent = '// ' + tx("SETTINGS");
  const s = S.settings, gg = S.google;
  let google;
  if (gg.signedIn) {
    google = `<div class="account"><div class="av">${avatarHTML()}</div>
      <div class="who"><b>${esc(gg.name || tx("Google account"))}</b><span>${esc(gg.email)}</span></div>
      <a class="btn outline small" href="#/profile" style="margin-left:auto">${tx("Profile")}</a></div>${driveWarnHTML()}
      <p style="margin-top:14px">${tx("Your saves are kept in the <b style=\"color:var(--text)\">{0}</b> folder on your Drive, in a separate folder for each game. SaveHarbor can only see the files it created.", esc(gg.folder || "SaveHarbor-Don't Delete"))}</p>
      <button class="btn outline small" data-act="googleLogout">${tx("Sign out")}</button>`;
  } else if (gg.configured) {
    google = `<p>${tx("Sign in with your Google account: your profile is created automatically and your saves are backed up to your Drive. Even if you install a game years later on another PC, your save will be waiting on Drive.")}</p>
      <button class="btn gbtn" data-act="googleLogin">${I.google}${tx("Sign in with Google")}</button>
      <p class="note">${tx("Google's sign-in page opens in your browser. Your name, email and profile photo are requested for your profile, and Google Drive access for your saves. <b>Don't forget to tick the Google Drive box on the permission screen.</b>")}</p>`;
  } else {
    google = `<p>${tx("Google sign-in needs a one-time <b style=\"color:var(--text)\">Google Cloud client ID</b> (free, 5 minutes):")}</p>
      <ol class="steps">
        <li>${tx("Create a new project at {0} (e.g. <code>SaveHarbor</code>).", '<a href="#" class="link" data-act="openUrl" data-url="https://console.cloud.google.com/">console.cloud.google.com</a>')}</li>
        <li>${tx("In <b>APIs &amp; Services → Library</b>, find <b>Google Drive API</b> and click <b>Enable</b>.")}</li>
        <li>${tx("Fill in the <b>OAuth consent screen</b>: app name SaveHarbor, user type <b>External</b>. Add the scopes <code>openid</code>, <code>email</code>, <code>profile</code> and <code>.../auth/drive.file</code>. Then publish it with <b>Publish app</b>; otherwise sign-in expires every 7 days.")}</li>
        <li>${tx("<b>Credentials → Create credentials → OAuth client ID</b>, application type <b>Desktop app</b>.")}</li>
        <li>${tx("Paste the <b>Client ID</b> and <b>Client secret</b> below and save.")}</li>
      </ol>`;
  }
  // İstemci kimliği programa gömülüyse kullanıcıya hiç gösterilmez; sadece kendi derlemesini
  // gömülü kimlik olmadan yapan biri için kurulum adımlarıyla birlikte görünür.
  const creds = gg.embedded ? '' : `<details ${gg.configured ? '' : 'open'} style="margin-top:14px"><summary class="dim" style="cursor:pointer">${tx("Client ID")} ${gg.embedded && !s.googleClientId ? tx("(using the one built into the program)") : ''}</summary>
      <div style="margin-top:12px"><div class="field-row"><label>Client ID</label><input class="field" id="gId" value="${esc(s.googleClientId || '')}" placeholder="1234…apps.googleusercontent.com"></div>
      <div class="field-row"><label>Client secret</label><input class="field" id="gSecret" value="${esc(s.googleClientSecret || '')}" placeholder="GOCSPX-…"></div>
      <button class="btn small" data-act="saveCreds">${tx("Save changes")}</button></div></details>`;
  const folders = (s.libraryFolders || []).map((f) => `<div class="row"><div class="grow"><div class="t mono">${esc(f)}</div></div>
      <button class="iconbtn" style="width:30px;height:30px" data-act="libRemove" data-path="${esc(f)}" title="${tx("Remove")}">${I.x}</button></div>`).join('');
  const tg = (key, on, label, small, inv) => `<label class="toggle" style="margin-bottom:14px"><input type="checkbox" data-act-change="setting" data-k="${key}" ${inv ? 'data-inv="1"' : ''} ${on ? 'checked' : ''}><span class="sw"></span><span class="lbl">${label}${small ? `<small>${small}</small>` : ''}</span></label><br>`;
  $('#view').innerHTML = `<div class="page"><div class="section-title">${tx("Settings")}</div><div class="cols">
    <div>
      <div class="panel"><h3>${I.cloud} <span lang="en">Google Drive</span></h3>${google}${creds}</div>
      ${socialSettingsHTML()}
      ${typeof coopSettingsHTML === 'function' ? coopSettingsHTML() : ''}
      <div class="panel"><h3>${tx("Backup")}</h3>
        ${tg('autoBackup', s.autoBackup, tx("Back up saves automatically when a game closes"), tx("Can also be turned off per game."))}
        ${tg('liveBackup', s.liveBackup, tx("Also back up the moment the game saves"), tx("While a game runs, only its save folders are watched with Windows file notifications; nothing is scanned and no CPU is used unless the game writes. A save is caught ~15 s after it happens, uploaded at most every 3 minutes, and replaces the previous one from the same session."))}
        ${tg('noShots', !s.noShots, tx("Keep a screenshot with each backup"), tx("For the save timeline: a small picture of the game, taken only while the game's window is in front. Stays on this PC; it isn't uploaded to Drive."), true)}
        <p class="note" style="margin:-4px 0 14px">${tx("Nothing is downloaded from Drive automatically: you download with the <b>Save</b> button on the game page.")}</p>
        <div class="field-row"><label>${tx("Backups to keep")}</label><input class="field num" type="number" min="1" max="500" id="keepBackups" value="${s.keepBackups}"><span class="dim">${tx("per game (Drive and PC)")}</span></div>
        <p class="note" style="margin:-4px 0 14px">${tx("The default for every game. Minecraft keeps 20 per world in each version. Each game can have its own limit, and pinned backups are never deleted: see the game's Saves tab.")}</p>
        <div class="field-row"><label>${tx("Backup limit")}</label><input class="field num" type="number" min="10" max="50000" id="maxBackupMB" value="${s.maxBackupMB}"><span class="dim">${tx("MB — save folders larger than this aren't backed up")}</span></div>
        <button class="btn small" data-act="saveNumbers">${tx("Save changes")}</button>
      </div>
    </div>
    <div>
      <div class="panel" id="themePanel">${SHTheme.panelHTML()}</div>
      <div class="panel" id="updPanel">${updPanelHTML()}</div>
      <div class="panel"><h3>${tx("Game folders")} <span class="r"><button class="btn outline small" data-act="scan">${tx("Scan now")}</button><button class="btn small" data-act="libAdd">${I.plus}${tx("Add folder")}</button></span></h3>
        <div class="field-row"><label>${tx("Found games")}</label><select class="sel" data-act-change="libraryMode">
          <option value="manual" ${manualLib() ? 'selected' : ''}>${tx("I'll build my library myself")}</option>
          <option value="auto" ${manualLib() ? '' : 'selected'}>${tx("Add all games to my library automatically")}</option></select></div>
        <p class="note" style="margin:-4px 0 14px">${manualLib() ? tx("Games found on your PC wait under <b>Add game</b>; only the ones you pick go in your library.") : tx("Every game found on your PC goes straight into your library.")}
          ${manualLib() && resettable() ? `<button class="btn outline small" style="margin-left:8px" data-act="libReset">${tx("Pick my games again")}</button>` : ''}</p>
        <div class="list">${folders || `<p>${tx("No extra folders.")}</p>`}</div>
        <p class="note">${tx("<b>Steam, Epic, EA, Ubisoft, GOG, Battle.net and Xbox</b> libraries, installed programs and common folders like <b>C:\\GOG Games</b> and <b>D:\\Games</b> are scanned automatically. Steam play time is imported from Steam; other stores keep play time only on their own servers, so for those it starts from zero in SaveHarbor.")}</p>
      </div>
      <div class="panel" id="removedPanel">${removedHTML()}</div>
      <div class="panel"><h3>${tx("General")}</h3>
        <div class="field-row"><label>Language / Dil</label><select class="sel" id="langSel">${[['en', 'English'], ['tr', 'Türkçe']].map(([k, n]) => `<option value="${k}" ${LANG === k ? 'selected' : ''}>${n}</option>`).join('')}</select></div>
        ${tg('autostart', S.autostart, tx("Start SaveHarbor when Windows starts"), tx("Runs quietly in the system tray, so it never misses your play time or saves."))}
        ${tg('closeToTray', s.closeToTray, tx("Keep running in the system tray when closed"), tx("When off, your games aren't tracked and saves aren't backed up when they close."))}
        ${tg('onlineMeta', s.onlineMeta, tx("Get game info and covers from the internet"), tx("Uses the Steam store's public data. When off, only the info in the game files is shown."))}
        <div class="row" style="border-top:1px solid var(--line);padding-top:14px"><div class="grow"><div class="t">${tx("Save database")}</div>
          <div class="s">${S.manifest.count ? `${tx("Save locations known for {0} games", S.manifest.count.toLocaleString(LOC))} · ${esc(fmtAgo(S.manifest.updated))}` : tx("Not downloaded yet")}</div></div>
          <button class="btn outline small" data-act="manifestUpdate">${tx("Update")}</button></div>
      </div>
      <div class="panel"><h3>${tx("About")}</h3>
        <p><b style="color:var(--text);letter-spacing:.14em">SAVEHARBOR</b> <span class="pill">v${esc(S.version)}</span></p>
        <p>${tx("Made by Mehmet Onurlu with Claude.")}</p>
        <p class="note">© 2026 Mehmet Onurlu · ${tx("Free software under the GNU GPL v3 with additional terms. It comes with no warranty.")} <a href="#" class="link" data-act="openUrl" data-url="https://github.com/mehmetonurlu/saveharbor">github.com/mehmetonurlu/saveharbor</a></p>
        <p class="note">${tx("Save locations: Ludusavi community database (PCGamingWiki). Game info and images: Steam store. Data folder: {0}", `<span class="mono">${esc(S.dataDir)}</span>`)}</p>
        <div class="actions" style="margin-top:14px"><button class="btn small" data-act="reportProblem">${tx("Report a problem")}</button>
          <button class="btn outline small" data-act="openLogs">${I.folder}${tx("Log files")}</button></div>
        ${S.sentry ? tg('crashAuto', s.crashAuto, tx("Send crash reports automatically"), tx("If SaveHarbor crashes, a report without personal details (no email, user name or game saves) is sent so the bug can be fixed.")) : ''}
      </div>
    </div></div></div>`;
  if (S.removed === null) loadRemoved();
  const ls = $('#langSel');
  if (ls) ls.onchange = async () => { const l = ls.value; if (await act(() => api('/api/settings', { language: l }))) reloadInLanguage(l); else ls.value = LANG; };
}

// Google'ın izin ekranında Drive kutucuğu işaretlenmediyse görünen uyarı.
function driveWarnHTML() {
  const g = S.google || {};
  if (!g.signedIn || g.driveOk !== false) return '';
  return `<div class="drivewarn">${tx("<b>Google Drive access wasn't granted.</b> You're signed in and your profile is ready, but the <b>Google Drive</b> box wasn't ticked on Google's permission screen. That's why saves can't be uploaded to Drive; for now they're backed up on your PC.")}
    <div style="margin-top:10px"><button class="btn small gbtn" data-act="googleLogin">${I.google}${tx("Grant Drive access")}</button></div>
    <small>${tx("On the Google page that opens, tick the box “See, edit, create and delete only the specific Google Drive files you use with this app” and click Continue.")}</small></div>`;
}

function avatarHTML() {
  const g = S.google || {};
  if (g.photo) return `<img src="${esc(g.photo)}" referrerpolicy="no-referrer" alt="" onerror="this.replaceWith(document.createTextNode('${esc(initials())}'))">`;
  return `<span class="ini">${esc(initials())}</span>`;
}
function initials() {
  const n = (S.google && (S.google.name || S.google.email)) || '';
  return n.split(/[\s@.]+/).filter(Boolean).slice(0, 2).map((x) => x[0].toLocaleUpperCase(LOC)).join('') || '?';
}
function renderAccount() {
  const a = $('#railAccount');
  const g = S.google || {};
  a.classList.toggle('on', !!g.signedIn);
  a.href = '#/profile';
  a.title = g.signedIn ? tx("Profile: {0} ({1})", g.name || '', g.email) : tx("Profile · Sign in with Google");
  a.innerHTML = g.signedIn ? avatarHTML() : I.user;
  // 0.9.6: Liman temasında hesap sağ üstte, adı ve durumuyla (klasikte gizli).
  const u = $('#topUser');
  if (!u) return;
  u.title = a.title;
  const so = S.soc || {};
  let st = '';
  if (g.signedIn && so.signedIn) {
    st = so.invisible ? `<span class="tu-s"><i class="dot"></i>${tx("Invisible")}</span>`
      : so.game ? `<span class="tu-s game"><i class="dot game"></i>${esc(tx("Playing {0}", so.game))}</span>`
      : `<span class="tu-s on"><i class="dot online"></i>${tx("Online")}</span>`;
  } else if (g.signedIn) st = `<span class="tu-s">${esc(g.email || '')}</span>`;
  else st = `<span class="tu-s">${tx("Sign in with Google")}</span>`;
  u.innerHTML = `<span class="tu-av">${g.signedIn ? avatarHTML() : I.user}</span><span class="tu-t"><b>${esc(g.signedIn ? (g.name || g.email) : tx("Profile"))}</b>${st}</span>`;
}

// ---------------------------------------------------------------- profil
function renderProfile() {
  $('#crumb').textContent = '// ' + tx("PROFILE");
  const gg = S.google || {}, p = S.profile;
  const v = $('#view');
  if (!gg.signedIn) {
    v.innerHTML = `<div class="page"><div class="pf-empty">
      <div class="pf-av big">${I.user}</div>
      <h2>${tx("No profile yet? One click creates it.")}</h2>
      <p>${tx("When you sign in with your Google account, your SaveHarbor profile is created automatically <b>with your name, email and profile photo</b>. No separate sign-up or password. Your saves are kept in the <b>{0}</b> folder on your Drive.", esc(gg.folder || "SaveHarbor-Don't Delete"))}</p>
      ${gg.configured ? `<button class="btn gbtn" data-act="googleLogin">${I.google}${tx("Sign in with Google")}</button>` : `<p class="note">${tx("First set the client ID in Settings → Google Drive.")}</p><a class="btn outline" href="#/settings">${tx("Go to Settings")}</a>`}
    </div></div>`;
    return;
  }
  const games = S.games.filter((g) => !g.hidden);
  const total = games.reduce((n, g) => n + (g.playSeconds || 0), 0);
  const inCloud = games.filter((g) => g.cloudCount > 0 || valid(g.lastUploadAt)).length;
  const pending = games.filter((g) => g.pendingUpload).length;
  const lastUp = games.map((g) => g.lastUploadAt).filter(valid).sort().pop();
  const top = [...games].sort((a, b) => b.playSeconds - a.playSeconds).filter((g) => g.playSeconds > 0).slice(0, 5);
  const max = top.length ? top[0].playSeconds : 1;
  v.innerHTML = `<div class="page">
    <div class="pf-head">
      <div class="pf-av">${avatarHTML()}</div>
      <div class="pf-who"><div class="kicker">${tx("SaveHarbor profile")}</div><h1>${esc(gg.name || gg.email)}</h1>
        <div class="dim">${esc(gg.email)}${p && valid(p.created) ? ` · ${tx("since {0}", esc(fmtDate(p.created, false)))}` : ''}</div></div>
      <div class="pf-btns"><button class="btn outline small" data-act="googleSwitch">${tx("Switch account")}</button><button class="btn danger small" data-act="googleLogout">${tx("Sign out")}</button></div>
    </div>
    ${driveWarnHTML()}
    <div class="stats pf-stats">
      <div class="stat"><div class="k">${tx("Games")}</div><div class="v">${games.length}</div></div>
      <div class="stat"><div class="k">${tx("Total play time")}</div><div class="v">${esc(fmtPlay(total))}</div></div>
      <div class="stat"><div class="k">${tx("Backed up on Drive")}</div><div class="v cyan">${txn(inCloud, "{0} game", "{0} games")}</div></div>
      <div class="stat"><div class="k">${tx("Last upload")}</div><div class="v ${pending ? 'yellow' : ''}">${pending ? tx("{0} waiting", pending) : esc(fmtAgo(lastUp))}</div></div>
    </div>
    ${publicProfileHTML()}
    <div class="cols" style="margin-top:26px">
      <div><div class="panel"><h3>${tx("Your most played")}</h3>
        ${top.length ? `<div class="list">${top.map((g) => `<div class="row pf-top" data-act="open" data-id="${g.id}">
            <div class="grow"><div class="t" lang="en">${esc(g.name)}</div><div class="bar"><i style="width:${Math.max(4, Math.round((g.playSeconds / max) * 100))}%"></i></div></div>
            <div class="s">${esc(fmtPlay(g.playSeconds))}</div></div>`).join('')}</div>` : `<p>${tx("No play time yet.")}</p>`}
      </div></div>
      <div><div class="panel"><h3>${I.cloud} <span lang="en">Google Drive</span></h3>
        <p>${tx("Your saves are in the <b style=\"color:var(--text)\">{0}</b> folder on your Drive, with a separate folder for each game. Don't delete or rename this folder; it's SaveHarbor's memory.", esc(gg.folder || "SaveHarbor-Don't Delete"))}</p>
        <p class="note">${tx("Saves upload automatically as games save and close. Downloading is always up to you: the <b>Save</b> button on the game page. Sign in with the same account on another PC and you get the same profile and the same saves.")}</p>
        <p class="note">${tx("SaveHarbor can only see the files it created on your Drive; it can't access your other files.")}</p>
      </div></div>
    </div></div>`;
}

// 1.1.0: herkese açık profil (bio + vitrin). Giriş yapmış her SaveHarbor kullanıcısı görebilir.
const steamHeader = (id) => `https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/${id}/header.jpg`;
function scCardHTML(x, removable) {
  const art = x.appId > 0 ? `<img src="${steamHeader(x.appId)}" alt="" loading="lazy" referrerpolicy="no-referrer" onerror="this.remove()">` : '';
  return `<div class="sc-card"><div class="sc-art"><span class="sc-ph" lang="en">${esc(x.name)}</span>${art}</div>
    <div class="sc-meta"><div class="t" lang="en" title="${esc(x.name)}">${esc(x.name)}</div><div class="s">${x.seconds > 0 ? esc(fmtPlay(x.seconds)) : tx("Not played yet")}</div></div>
    ${removable ? `<button class="iconbtn sm sc-x" data-act="unshowcase" data-sid="${esc(x.id)}" title="${tx("Remove from your profile")}">${I.x}</button>` : ''}</div>`;
}
function publicProfileHTML() {
  const so = S.soc;
  if (!so || !so.signedIn || !so.configured) return '';
  if (!so.uid) return `<div class="panel pf-public"><h3>${tx("Public profile")}</h3><p class="dim">${tx("Connecting to the friends server…")}</p></div>`;
  const sc = so.showcase || [];
  const bio = so.bio || '';
  return `<div class="panel pf-public">
    <div class="pf-pub-h"><h3>${tx("Public profile")}</h3><a class="btn ghost small" href="#/friends/u/${esc(so.uid)}">${tx("See how others see it")}</a></div>
    <p class="note" style="margin-top:0">${tx("Anyone signed in to SaveHarbor who opens your profile sees your name, photo, bio and showcased games with their play time.")}</p>
    <div class="field-row pf-bio"><label for="bioIn">${tx("Bio")}</label>
      <input class="field" id="bioIn" maxlength="100" value="${esc(bio)}" placeholder="${tx("One sentence about you, e.g. “Co-op fan, mostly plays at night.”")}" autocomplete="off" spellcheck="false">
      <span class="pf-count" id="bioCount">${[...bio].length}/100</span>
      <button class="btn small" data-act="saveBio">${tx("Save")}</button></div>
    <div class="pf-sc-h"><b>${tx("Showcased games")}</b><span class="dim">${sc.length}/6</span></div>
    ${sc.length ? `<div class="sc-grid">${sc.map((x) => scCardHTML(x, true)).join('')}</div>`
      : `<p class="dim pf-sc-empty">${tx("Nothing here yet. In the library, hover over a game and press <b>Showcase</b>.")}</p>`}
  </div>`;
}
document.addEventListener('input', (e) => {
  if (e.target && e.target.id === 'bioIn') { const c = $('#bioCount'); if (c) c.textContent = `${[...e.target.value].length}/100`; }
});
document.addEventListener('keydown', (e) => { if (e.target && e.target.id === 'bioIn' && e.key === 'Enter') { e.preventDefault(); ACT.saveBio(); } });
// İlk açılışta Google girişini öner (bir kez; "Şimdilik geç" denirse bir daha sorulmaz).
async function maybeWelcome() {
  const gg = S.google || {};
  if (S.welcomed || gg.signedIn || !gg.configured || (S.settings && S.settings.welcomeShown)) return;
  S.welcomed = true;
  const go = await modal(tx("Welcome to SaveHarbor"), `<div class="welcome">
      <div class="w-ico">${I.cloud}</div>
      <p>${tx("<b>Sign in with Google and your profile is created automatically.</b> Your name and photo come from your Google account; no password or sign-up form.")}</p>
      <ul class="ticks"><li>${tx("Your saves are backed up to the <b>{0}</b> folder on your Drive", esc(gg.folder || "SaveHarbor-Don't Delete"))}</li>
        <li>${tx("Works for every game: GOG, Steam, Epic or added by hand")}</li>
        <li>${tx("Change PCs and your save comes back in one click")}</li></ul>
    </div>`, [{ label: tx("Not now"), cls: 'outline', value: false }, { label: tx("Sign in with Google"), cls: 'gbtn', value: true }]);
  if (go) loginFlow();
  else act(() => api('/api/settings', { welcomeShown: true }));
}

async function loginFlow(el) {
  if (el) { el.disabled = true; el.textContent = tx("Waiting for sign-in in the browser…"); }
  else toast(tx("Google sign-in opened in your browser. Tick the Google Drive box on the permission screen too, then come back here."), 'info');
  await act(() => api('/api/google/login', {}));
  await loadState(); route();
}

// ---------------------------------------------------------------- oyna akışı
async function play(id) {
  const g = byId(id);
  if (!g) return;
  // Drive'dan indirme burada yapılmaz (çakışma olmasın diye); onu Save düğmesi yapar.
  await act(() => api(`/api/games/${id}/launch`, { restoreCloud: '' }));
  route();
}

// "Save" düğmesi: Drive'daki en son save'i karşılaştırıp onayla indirir.
async function cloudSave(id) {
  const g = byId(id);
  if (!g) return;
  if (isRunning(id)) { toast(tx("Close the game first; the save can't be changed while it's running."), 'error'); return; }
  if (!S.google.signedIn) {
    const go = await modal(tx("Download save from the cloud"), `<p>${tx("To download your saves from Drive you need to sign in with your Google account. Your profile is created automatically when you sign in.")}</p>`,
      [{ label: tx("Cancel"), cls: 'outline', value: false }, ...(S.google.configured ? [{ label: tx("Sign in with Google"), cls: 'gbtn', value: true }] : [])]);
    if (go) loginFlow();
    return;
  }
  if (S.google.driveOk === false) {
    const go = await modal(tx("No Google Drive access"), `<p>${tx("You signed in with Google but the <b>Google Drive</b> box wasn't ticked on the permission screen. This permission is needed to download saves from Drive.")}</p>`,
      [{ label: tx("Cancel"), cls: 'outline', value: false }, { label: tx("Grant Drive access"), cls: 'gbtn', value: true }]);
    if (go) loginFlow();
    return;
  }
  S.busy[id] = tx("Checking Drive…"); route();
  const c = await loadCompare(id, true);
  delete S.busy[id]; route();
  if (!c) { toast((S.cmp[id] && S.cmp[id].error) || tx("Couldn't reach Drive."), 'error'); return; }
  if (c.slots) { worldPicker(id, c); return; }
  if (!c.hasRules) {
    const go = await modal(tx("Save location unknown"), `<p>${tx("I don't know where <b>{0}</b> keeps its saves yet, so I wouldn't know where to put a save downloaded from Drive. Just show me the save folder on the Saves tab.", esc(g.name))}</p>`,
      [{ label: tx("OK"), cls: 'outline', value: false }, { label: tx("Go to Saves"), value: true }]);
    if (go) location.hash = `#/game/${id}/saves`;
    return;
  }
  if (c.state === 'none' || !c.latest) {
    modal(tx("No save on Drive"), `<p>${tx("There's no save for <b>{0}</b> on Drive yet. When you play, your save will upload by itself as the game saves and when it closes.", esc(g.name))}</p>`, [{ label: tx("OK"), value: true }]);
    return;
  }
  const L = c.latest;
  const row = (k, v, cls = '') => `<div class="scmp-row ${cls}"><div class="k">${k}</div><div class="v">${v}</div></div>`;
  const cloudV = `${esc(fmtDate(L.created))} <small>${esc(fmtAgo(L.created))}${L.machine ? ' · ' + esc(L.machine) : ''} · ${fmtSize(L.size)}</small>`;
  const localV = c.localFiles ? `${esc(fmtDate(c.localNewest))} <small>${esc(fmtAgo(c.localNewest))} · ${txn(c.localFiles, "{0} file", "{0} files")}</small>` : `<span class="dim">${tx("No save on this PC")}</span>`;
  if (c.state === 'same') {
    modal(tx("Save is up to date"), `<div class="scmp">${row("Google Drive", cloudV, 'win')}${row(tx("This PC"), localV, 'win')}</div><p style="margin-top:14px">${tx("The save on your PC is exactly the same as on Drive; no need to download.")}</p>`, [{ label: tx("OK"), value: true }]);
    return;
  }
  const cloudWins = c.state !== 'localNewer';
  const warn = cloudWins
    ? `<p class="scmp-msg ok">${c.state === 'noLocal' ? tx("There's no save on this PC; the save from Drive will be downloaded and put in the game's save folder.") : tx("The save on Drive is newer. You can download it to replace the one on this PC.")}</p>`
    : `<p class="scmp-msg warn">${tx("<b>Careful:</b> the save on this PC is newer than the one on Drive. If you download, you'll go back to older progress.")}</p>`;
  const choice = await modal(tx("Download save from Drive"), `<div class="scmp">${row('Google Drive', cloudV, cloudWins ? 'win' : '')}${row(tx("This PC"), localV, cloudWins ? '' : 'win')}</div>${warn}
      <p class="note">${tx("Before downloading, your current save is backed up separately for safety. If you need an older backup, look at the Saves tab.")}</p>`,
    [{ label: tx("Cancel"), cls: 'outline', value: null }, { label: cloudWins ? tx("Download") : tx("Download anyway"), cls: cloudWins ? 'outline' : 'danger', value: 'dl' }, ...(cloudWins ? [{ label: tx("Download and play"), value: 'play' }] : [])]);
  if (!choice) return;
  S.busy[id] = tx("Downloading from Drive…"); route();
  const ok = await act(() => api(`/api/games/${id}/restore`, { source: 'cloud', ref: L.id }));
  delete S.busy[id];
  S.cloud = null;
  await loadCompare(id, true);
  route();
  if (ok && choice === 'play') play(id);
}

// 0.9.6 (Minecraft): Drive'dan indirirken önce sürüm, sonra dünya, sonra yedek seçilir.
async function worldPicker(id, c) {
  const g = byId(id);
  const worlds = c.worlds || [];
  if (!worlds.length) {
    modal(tx("No save on Drive"), `<p>${tx("There's no world of <b>{0}</b> on Drive yet. When you play, each world is uploaded by itself as the game saves and when it closes.", esc(g.name))}</p>`, [{ label: tx("OK"), value: true }]);
    return;
  }
  S.busy[id] = tx("Checking Drive…"); route();
  let all = [];
  try { const cl = await api(`/api/games/${id}/cloud`); all = (cl.backups || []).filter((b) => b.world); }
  catch (e) { toast(e.message, 'error'); }
  delete S.busy[id]; route();
  if (!all.length) return;
  const pick = worlds.find((w) => w.state === 'cloudNewer') || worlds[0];
  const st = { ver: pick.version, world: wkey(pick), ref: '' };
  const versions = [...new Set(worlds.map((w) => w.version))].sort(verCmp);
  const STATE = {
    same: ['ok', tx("This PC already has exactly this save of the world.")],
    cloudNewer: ['ok', tx("Drive's save of this world is newer than the one on this PC.")],
    localNewer: ['warn', tx("<b>Careful:</b> the world on this PC is newer than this backup. If you download, you'll go back to older progress.")],
    noLocal: ['ok', tx("This world isn't on this PC yet; it'll be added to your worlds.")],
    otherVersion: ['warn', ''],
    otherWorld: ['ok', tx("This PC has a different world in a folder with the same name. Downloading adds this one next to it as a new world; yours isn't touched.")],
  };
  const draw = () => {
    const ws = worlds.filter((w) => w.version === st.ver);
    if (!ws.some((w) => sameKey(wkey(w), st.world))) st.world = wkey(ws[0]);
    const W = ws.find((w) => sameKey(wkey(w), st.world));
    const list = all.filter((b) => b.version === st.ver && sameKey(wkey(b), st.world));
    if (!list.some((b) => b.id === st.ref)) st.ref = list.length ? list[0].id : '';
    const B = list.find((b) => b.id === st.ref) || W.latest;
    let [cls, msg] = STATE[W.state] || ['ok', ''];
    if (list.length && B.id !== list[0].id && W.state !== 'otherVersion') { // seçilen, dünyanın en yeni yedeği değil
      cls = 'warn';
      msg = tx("This is an older backup of the world: downloading it takes the world back to {0}.", esc(fmtDate(B.created)));
    }
    const wlabel = (w) => {
      if (ws.filter((x) => sameKey(x.world, w.world)).length > 1) return `${w.worldName} (${w.latest && w.latest.machine ? w.latest.machine : tx("another PC")})`;
      if (ws.filter((x) => sameKey(x.worldName, w.worldName)).length > 1 && w.world !== w.worldName) return `${w.worldName} (${w.world})`;
      return w.worldName;
    };
    const row = (k, v, win) => `<div class="scmp-row ${win ? 'win' : ''}"><div class="k">${k}</div><div class="v">${v}</div></div>`;
    const local = W.localVersion
      ? `${esc(W.localName || W.worldName)} · ${esc(verLabel(W.localVersion))} <small>${tx("last played")} ${esc(fmtAgo(W.localNewest))}</small>`
      : `<span class="dim">${tx("Not on this PC")}</span>`;
    $('#wpBody').innerHTML = `
      <div class="wp-sel">
        <label>${tx("Version")}<select class="sel" id="wpVer">${versions.map((v) => `<option value="${esc(v)}" ${v === st.ver ? 'selected' : ''}>${esc(verLabel(v))}</option>`).join('')}</select></label>
        <label>${tx("World")}<select class="sel" id="wpWorld">${ws.map((w) => `<option value="${esc(wkey(w))}" ${sameKey(wkey(w), st.world) ? 'selected' : ''}>${esc(wlabel(w))}${w.state === 'cloudNewer' ? ' · ' + tx("New") : ''}</option>`).join('')}</select></label>
        <label>${tx("Which backup")}<select class="sel" id="wpRef">${list.map((b, i) => `<option value="${esc(b.id)}" ${b.id === st.ref ? 'selected' : ''}>${esc(fmtDate(b.created))}${i === 0 ? ' · ' + tx("newest") : ''}${b.pinned ? ' · ' + tx("pinned") : ''}</option>`).join('')}</select></label>
      </div>
      <div class="scmp">${row('Google Drive', `${esc(fmtDate(B.created))} <small>${esc(fmtAgo(B.created))}${B.machine ? ' · ' + esc(B.machine) : ''} · ${fmtSize(B.size)}</small>`, W.state !== 'localNewer')}${row(tx("This PC"), local, W.state === 'localNewer')}</div>
      <p class="scmp-msg ${cls}">${W.state === 'otherVersion' ? tx("On this PC this world was last played in <b>{0}</b>. This backup is from <b>{1}</b>; open it with the same version (or newer) of Minecraft.", esc(verLabel(W.localVersion)), esc(verLabel(W.version))) : msg}</p>
      ${W.state === 'otherWorld' || W.state === 'noLocal' ? '' : `<p class="note">${tx("Only this world is replaced; your other worlds aren't touched. Its current state is backed up first, so you can undo from the Saves tab.")}</p>`}`;
    $('#wpVer').onchange = (e) => { st.ver = e.target.value; st.world = ''; st.ref = ''; draw(); };
    $('#wpWorld').onchange = (e) => { st.world = e.target.value; st.ref = ''; draw(); };
    $('#wpRef').onchange = (e) => { st.ref = e.target.value; draw(); };
  };
  const wait = modal(tx("Download a world from Drive"), `<div id="wpBody"></div>`,
    [{ label: tx("Cancel"), cls: 'outline', value: null }, { label: tx("All backups"), cls: 'ghost', value: 'list' }, { label: tx("Download"), cls: 'outline', value: 'dl' }, { label: tx("Download and play"), value: 'play' }], true);
  draw();
  const choice = await wait;
  if (choice === 'list') { S.tlVer = st.ver; S.tlWorld = st.world; location.hash = `#/game/${id}/saves`; return; }
  if (!choice || !st.ref) return;
  S.busy[id] = tx("Downloading from Drive…"); route();
  const ok = await act(() => api(`/api/games/${id}/restore`, { source: 'cloud', ref: st.ref }));
  delete S.busy[id];
  S.cloud = null;
  await loadCompare(id, true);
  if (S.detailId === id) await loadDetail();
  route();
  if (ok && choice === 'play') play(id);
}

async function metaFix(id) {
  const g = byId(id);
  const body = `<p>${tx("Pick the game's match in the Steam store; the cover, background and info come from there. (You don't need to own the game on Steam.)")}</p>
    <div class="field-row"><input class="field" id="mq" value="${esc(g.name)}"><button class="btn small" id="mgo">${I.search}${tx("Search")}</button></div>
    <div class="results" id="mres"></div>`;
  const p = modal(tx("Fix info"), body, [{ label: tx("Close"), cls: 'outline', value: null }], true);
  const run = async () => {
    const box = $('#mres');
    box.innerHTML = `<div class="loading">${tx("Searching")}</div>`;
    try {
      const items = await api(`/api/games/${id}/meta-search?q=${encodeURIComponent($('#mq').value)}`);
      box.innerHTML = items.length ? items.map((it) => `<div class="result" data-app="${it.id}"><img src="https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/${it.id}/capsule_231x87.jpg" onerror="this.style.visibility='hidden'" alt=""><div><div>${esc(it.name)}</div><div class="dim" style="font-size:12px">Steam #${it.id}</div></div></div>`).join('') : `<p class="dim">${tx("No results.")}</p>`;
    } catch (e) { box.innerHTML = `<p style="color:var(--err)">${esc(e.message)}</p>`; }
  };
  $('#mgo').onclick = run;
  $('#mq').onkeydown = (e) => { if (e.key === 'Enter') run(); };
  $('#mres').onclick = async (e) => {
    const r = e.target.closest('.result');
    if (!r) return;
    $('#mres').innerHTML = `<div class="loading">${tx("Downloading info")}</div>`;
    const ok = await act(() => api(`/api/games/${id}/meta-set`, { appId: +r.dataset.app }), tx("Game info updated."));
    if (ok) { $('#modal')._close(null); await loadState(); route(); }
    else run();
  };
  run();
  await p;
}

// ---------------------------------------------------------------- eylemler
const ACT = {
  conflict: async (d) => {
    const g = byId(d.id);
    if (!g || !g.conflict) return;
    const c = g.conflict;
    if (d.keep === 'drive') {
      if (!(await confirmBox(tx("Continue with Drive's save?"), `<p>${tx("The save from <b>{0}</b> ({1}) will be downloaded to this PC.", esc(c.machine), esc(fmtDate(c.created)))}</p><p class="note">${tx("This PC's current save is backed up first; you can go back to it from the save timeline.")}</p>`, tx("Download"), 'cyan'))) return;
      S.busy[d.id] = tx("Downloading from Drive…"); route();
      await act(() => api(`/api/games/${d.id}/conflict`, { keep: 'drive' }), tx("Drive's save is on this PC now."));
    } else {
      if (!(await confirmBox(tx("Keep this PC's save?"), `<p>${tx("This PC's save will be uploaded and become the newest on Drive.")}</p><p class="note">${tx("The save from <b>{0}</b> stays on Drive as an older backup in the timeline.", esc(c.machine))}</p>`, tx("Upload")))) return;
      await act(() => api(`/api/games/${d.id}/conflict`, { keep: 'pc' }), tx("Uploading this PC's save."));
    }
    delete S.busy[d.id];
    await loadState(); if (S.detailId === d.id) { await loadDetail(); S.cloud = null; delete S.cmp[d.id]; }
    route();
  },
  tlFilter: (d) => { S.tl = d.k; setPref('tl', d.k); renderDetail(); },
  shotView: (d) => modal(fmtDate(d.date), `<img class="shot-big" src="${shotURL(d.id, d.name)}" alt="">`, [{ label: tx("Close"), value: false }], true),
  ctxPlay: (d) => { closeCtx(); play(d.id); },
  ctxOpen: (d) => { closeCtx(); location.hash = `#/game/${d.id}`; },
  ctxFav: async (d) => { closeCtx(); const g = byId(d.id); await act(() => api(`/api/games/${d.id}/update`, { favorite: !g.favorite })); },
  ctxShowcase: (d) => { closeCtx(); ACT.showcase(d); },
  // 1.1.0: oyunu profilde sergile / kaldır
  showcase: async (d) => {
    const on = !isShowcased(d.id);
    const r = await act(() => api('/api/social/showcase', { game: d.id, on }));
    if (!r) return;
    toast(r.message, 'success', on ? '#/profile' : '');
    await loadSocial();
    rerender();
  },
  ctxHide: async (d) => { closeCtx(); ACT.hide(d); },
  removedRestore: async (d) => {
    if (await act(() => api('/api/removed/restore', { dir: d.dir }), tx("It'll be back in the library after the scan."))) { S.removed = null; loadRemoved(); }
  },
  reportProblem: (d) => reportFlow(!!d.crash),
  openLogs: () => act(() => api('/api/diag/open-logs', {})),
  crashSend: async () => {
    const wait = modal(tx("Send crash report"), `<p>${tx("A short technical report about the crash is sent (version, Windows version and where the program stopped). Your email, user name, saves and games are not included.")}</p>
      <label class="toggle"><input type="checkbox" id="crAlways"><span class="sw"></span><span class="lbl">${tx("From now on, send without asking")}</span></label>`,
      [{ label: tx("Cancel"), value: false, cls: 'ghost' }, { label: tx("Send"), value: true }]);
    let always = false;
    $('#crAlways').onchange = (e) => { always = e.target.checked; };
    if (!(await wait)) return;
    if (await act(() => api('/api/diag/crash', { action: 'send', always }), tx("Thanks! The report was sent."))) { S.crash = null; renderUpdBar(); }
  },
  crashDismiss: async () => { S.crash = null; S.crashHide = true; renderUpdBar(); api('/api/diag/crash', { action: 'dismiss' }).catch(() => {}); },
  open: (d) => { location.hash = `#/game/${d.id}`; },
  play: (d) => play(d.id),
  cloudSave: (d) => cloudSave(d.id),
  tab: (d) => { location.hash = `#/game/${S.detailId}/${d.k}`; },
  filter: (d) => { S.filter = d.k; renderLibrary(); },
  fav: async (d) => { const g = byId(d.id); g.favorite = !g.favorite; route(); await act(() => api(`/api/games/${d.id}/update`, { favorite: g.favorite })); },
  hide: async (d) => { const g = byId(d.id); await act(() => api(`/api/games/${d.id}/update`, { hidden: !g.hidden }), g.hidden ? tx("The game is visible again.") : tx("Game hidden (Library → Hidden). Your friends won't see you playing it.")); },
  remove: async (d) => {
    closeCtx();
    const g = byId(d.id);
    if (!(await confirmBox(tx("Remove from library"), `<p>${tx("Remove <b>{0}</b> from the list? Game files and save backups are not deleted.", esc(g.name))}</p>`, tx("Remove")))) return;
    if (await act(() => api(`/api/games/${d.id}/remove`, {}), tx("Game removed from the library. You can bring it back in Settings."))) {
      S.removed = null;
      await loadState();
      if (location.hash.startsWith('#/game/')) location.hash = '#/library'; else route();
    }
  },
  backup: async (d) => { await act(() => api(`/api/games/${d.id}/backup`, { world: d.world || '' })); if (S.detailId === d.id) { await loadDetail(); renderDetail(); } },
  // 0.9.6: sabitleme, dışa aktarma, oyunun yedek sınırı
  pin: async (d) => {
    const r = await act(() => api(`/api/games/${d.id}/pin`, { name: d.name, cloudId: d.cloud, version: d.ver, world: d.world, pin: d.pin === '1' }));
    if (!r) return;
    [...((S.detail && S.detail.backups) || []), ...((S.cloud && S.cloud.backups) || [])].forEach((b) => { if (b.name === d.name) b.pinned = r.pinned; });
    if (r.driveErr) toast(r.driveErr, 'error');
    else if (r.pinned && r.full) toast(tx("All {0} backups here are pinned now. No new backup is taken until you unpin one or raise the limit.", r.limit), 'error');
    else if (r.pinned && r.warn) toast(tx("{0} of {1} backups here are pinned. Keep a copy of the important ones on your PC too (Export).", r.count, r.limit), 'info');
    else toast(r.pinned ? tx("Pinned. This backup won't be deleted automatically.") : tx("Unpinned."), 'success');
    if (S.detailId === d.id) { await loadDetail(); renderDetail(); }
  },
  // 1.1.1: yedek silme (bu bilgisayar / Drive / ikisi). Sabitli yedek silinmez; Drive'daki kopya çöp kutusuna gider.
  deleteBackup: async (d) => {
    if (d.pinned) { toast(tx("This backup is pinned. Unpin it first, then delete it."), 'error'); return; }
    const hasLocal = !!d.local, hasCloud = !!d.cloud;
    const notes = [];
    if (hasCloud) notes.push(tx("The copy on Drive goes to Drive's trash; you can bring it back from there for 30 days."));
    if (hasLocal) notes.push(tx("The copy on this PC is deleted for good."));
    if (hasCloud && d.newest) notes.push(tx("<b>This is the newest backup on Drive.</b> Your other PCs will see the one before it as the newest."));
    const body = `<p>${tx("Delete the backup from <b>{0}</b>?", esc(fmtDate(d.date)))}</p>${notes.map((n) => `<p class="note">${n}</p>`).join('')}`;
    const buttons = [{ label: tx("Cancel"), cls: 'outline', value: null }];
    if (hasLocal && hasCloud) {
      buttons.push({ label: tx("From this PC"), cls: 'outline', value: 'local' }, { label: tx("From Drive"), cls: 'outline', value: 'cloud' }, { label: tx("From both"), cls: 'danger', value: 'both' });
    } else {
      buttons.push({ label: tx("Delete"), cls: 'danger', value: hasLocal ? 'local' : 'cloud' });
    }
    const where = await modal(tx("Delete backup"), body, buttons);
    if (!where) return;
    const msg = where === 'both' ? tx("Backup deleted from this PC and Drive.") : where === 'cloud' ? tx("Backup moved to Drive's trash.") : tx("Backup deleted from this PC.");
    const r = await act(() => api(`/api/games/${d.id}/delete-backup`, { name: d.name, cloudId: where === 'local' ? '' : d.cloud, where }), msg);
    if (!r) return;
    if (S.detailId === d.id) {
      await loadDetail();
      if (where !== 'local') { S.cloud = null; loadCloud(true); }
      renderDetail();
    }
  },
  exportBackup: async (d) => {
    const r = await act(() => api(`/api/games/${d.id}/export`, { source: d.src, ref: d.ref }));
    if (r && r.path) toast(tx("Saved: {0}", r.path), 'success');
  },
  saveKeep: async (d) => {
    const L = (S.detail && S.detail.limits) || {};
    const n = Math.round(+$('#gKeep').value || 0);
    if (n < 0 || n > 500) { toast(tx("Enter a number between 1 and 500."), 'error'); return; }
    const next = n || L.default;
    if (next < L.limit && !(await confirmBox(tx("Lower the limit?"), `<p>${tx("Backups beyond the new limit of {0} are deleted now, oldest first, on this PC and on Drive. Pinned backups stay.", next)}</p>`, tx("Lower the limit"), 'danger'))) return;
    if (await act(() => api(`/api/games/${d.id}/update`, { keepBackups: n }), tx("Saved."))) { await loadDetail(); renderDetail(); }
  },
  resetKeep: async (d) => {
    const L = (S.detail && S.detail.limits) || {};
    if (L.default < L.limit && !(await confirmBox(tx("Lower the limit?"), `<p>${tx("Backups beyond the new limit of {0} are deleted now, oldest first, on this PC and on Drive. Pinned backups stay.", L.default)}</p>`, tx("Lower the limit"), 'danger'))) return;
    if (await act(() => api(`/api/games/${d.id}/update`, { keepBackups: 0 }), tx("Saved."))) { await loadDetail(); renderDetail(); }
  },
  openDir: (d) => act(() => api(`/api/games/${d.id}/open`, { what: 'install' })),
  openBackups: (d) => act(() => api(`/api/games/${d.id}/open`, { what: 'backups' })),
  openPath: (d) => act(() => api(`/api/games/${d.id}/open`, { what: 'path', path: d.path })),
  pickExe: async (d) => { const r = await act(() => api(`/api/games/${d.id}/pick-exe`, {})); if (r && r.ok) toast(tx("Exe updated."), 'success'); },
  image: async (d) => { const r = await act(() => api(`/api/games/${d.id}/image`, { kind: d.k })); if (r && r.ok) toast(tx("Image updated."), 'success'); },
  metaFix: (d) => metaFix(d.id),
  saveGeneral: (d) => act(() => api(`/api/games/${d.id}/update`, { name: $('#fName').value, args: $('#fArgs').value }), tx("Saved.")),
  saveFolder: async (d) => { const r = await act(() => api(`/api/games/${d.id}/save-folder`, {})); if (r && r.ok) { toast(tx("Save folder added."), 'success'); } },
  ruleRemove: async (d) => {
    if (!(await confirmBox(tx("Remove save location"), `<p class="mono">${esc(d.rule)}</p><p>${tx("Stop backing up this location? (The files are not touched.)")}</p>`, tx("Remove")))) return;
    act(() => api(`/api/games/${d.id}/save-rule/remove`, { rule: d.rule }));
  },
  ruleReset: (d) => act(() => api(`/api/games/${d.id}/save-rule/reset`, {}), tx("Database locations restored.")),
  cloudRefresh: () => { S.cloud = null; loadCloud(true); renderDetail(); },
  restore: async (d) => {
    const g = byId(d.id);
    if (isRunning(d.id)) { toast(tx("Close the game first."), 'error'); return; }
    let msg = d.src === 'cloud' ? tx("The Google Drive backup from <b>{1}</b> will be restored for <b>{0}</b>.", esc(g.name), esc(fmtDate(d.date))) : tx("The backup on this PC from <b>{1}</b> will be restored for <b>{0}</b>.", esc(g.name), esc(fmtDate(d.date)));
    if (d.world) msg += ' ' + tx("Only the world <b>{0}</b> ({1}) is replaced; your other worlds aren't touched.", esc(d.world), esc(d.ver));
    if (!(await confirmBox(tx("Restore this save?"), `<p>${msg}</p><p class="note">${tx("Your current save is backed up separately first, for safety.")}</p>`, tx("Restore"), 'cyan'))) return;
    S.busy[d.id] = tx("Restoring…"); route();
    await act(() => api(`/api/games/${d.id}/restore`, { source: d.src, ref: d.ref }));
    delete S.busy[d.id];
    if (S.detailId === d.id) { await loadDetail(); delete S.cmp[d.id]; }
    route();
  },
  modFolderAdd: (d) => act(() => api(`/api/games/${d.id}/mods/folder`, { key: d.k })).then(() => { S.mods = null; route(); }),
  modFolderRemove: (d) => act(() => api(`/api/games/${d.id}/mods/folder/remove`, { key: d.k })).then(() => { S.mods = null; route(); }),
  modInstall: async (d) => {
    const r = await act(() => api(`/api/games/${d.id}/mods/install`, { key: d.k }));
    if (r && r.ok) { modal(tx("Mod installed"), `<p style="white-space:pre-line">${esc(r.note)}</p>`, [{ label: tx("OK"), value: true }]); S.mods = null; route(); }
  },
  modDelete: async (d) => {
    if (!(await confirmBox(tx("Delete mod"), `<p>${tx("Send <b>{0}</b> to the Recycle Bin?", esc(d.name))}</p>`, tx("Delete")))) return;
    await act(() => api(`/api/games/${d.id}/mods/delete`, { key: d.k, name: d.name }));
    S.mods = null; route();
  },
  addGame: () => (manualLib() ? foundPicker() : ACT.addExe()),
  addExe: async () => { const r = await act(() => api('/api/add-game', {})); if (r && r.id) { await loadState(); location.hash = `#/game/${r.id}`; } },
  foundPick: () => foundPicker(),
  libReset: async () => {
    if (!(await confirmBox(tx("Pick your games again?"), `<p>${tx("The games now in your library move to the <b>Add game</b> list with their play time and save backups, and you tick the ones you want back. Favorites and games you added yourself stay.")}</p>`, tx("Move them to the list")))) return;
    await setLibrary('manual', true);
  },
  scan: () => { S.scanning = true; updateScanBtn(); act(() => api('/api/scan', {})); },
  libAdd: async () => { const r = await act(() => api('/api/library-folder/add', {})); if (r && r.ok) toast(tx("Folder added, scanning…"), 'success'); },
  libRemove: (d) => act(() => api('/api/library-folder/remove', { path: d.path })),
  googleLogin: (d, el) => loginFlow(el),
  googleLogout: async () => {
    if (!(await confirmBox(tx("Sign out of Google"), `<p>${tx("Your backups on Drive stay where they are; sign in again with the same account and your profile and saves pick up where they left off.")}</p>`, tx("Sign out")))) return;
    await act(() => api('/api/google/logout', {}), tx("Signed out of Google."));
    S.cmp = {}; await loadState(); route();
  },
  googleSwitch: async () => {
    if (!(await confirmBox(tx("Switch account"), `<p>${tx("You'll sign out of this account and sign in with another Google account. A separate profile is created for the new account and saves are backed up to that account's Drive. The backups on this account's Drive stay where they are.")}</p>`, tx("Continue")))) return;
    await act(() => api('/api/google/logout', {}));
    S.cmp = {}; await loadState();
    loginFlow();
  },
  saveCreds: async () => {
    await act(() => api('/api/settings', { googleClientId: $('#gId').value, googleClientSecret: $('#gSecret').value }), tx("Google client details saved."));
    await loadState(); route();
  },
  saveNumbers: () => act(() => api('/api/settings', { keepBackups: +$('#keepBackups').value, maxBackupMB: +$('#maxBackupMB').value }), tx("Saved.")),
  manifestUpdate: () => act(() => api('/api/manifest/update', {})),
  relocate: async (d) => { const r = await act(() => api(`/api/games/${d.id}/relocate`, {})); if (r && r.ok) { await loadState(); route(); } },
  openUrl: (d) => act(() => api('/api/open-url', { url: d.url })),
  // 0.9.6: Ayarlar → Görünüm
  themePick: (d) => SHTheme.switchTo(d.t, () => { route(); renderAccount(); }),
  themePreset: (d) => SHTheme.preset(d.k),
  themeReset: () => SHTheme.reset(),
};

const CHANGE = {
  autoBackup: (d, el) => act(() => api(`/api/games/${d.id}/update`, { autoBackup: el.checked })),
  tlVer: (d, el) => { S.tlVer = el.value; S.tlWorld = 'all'; renderDetail(); },
  tlWorld: (d, el) => { S.tlWorld = el.value; renderDetail(); },
  pinsCount: async (d, el) => {
    const on = el.checked;
    const L = (S.detail && S.detail.limits) || {};
    const over = on && (L.buckets || []).some((b) => b.pinned >= L.limit);
    if (over && !(await confirmBox(tx("Count pinned backups?"), `<p>${tx("Somewhere you already have {0} or more pinned backups. Backups that aren't pinned there are deleted now, and no new backup is taken until you unpin some or raise the limit.", L.limit)}</p>`, tx("Count them"), 'danger'))) { el.checked = false; return; }
    if (await act(() => api(`/api/games/${d.id}/update`, { pinsOutside: !on }))) { await loadDetail(); renderDetail(); } else el.checked = !on;
  },
  cloudRestore: async (d, el) => {
    const g = byId(d.id);
    if (g) g.cloudRestore = el.checked;
    await act(() => api(`/api/games/${d.id}/update`, { cloudRestore: el.checked }), el.checked ? tx("For this game, newer saves on Drive will download when you press Play.") : tx("Automatic download from Drive is off for this game."));
  },
  libraryMode: async (d, el) => {
    const m = el.value;
    const revert = () => { el.value = manualLib() ? 'manual' : 'auto'; };
    let reset = false;
    if (m === 'manual' && resettable()) {
      const r = await modal(tx("Start your library over?"), `<p>${tx("Move the games now in your library to the <b>Add game</b> list, so you pick only the ones you want? Their play time and save backups are kept. Favorites and games you added yourself stay.")}</p>`,
        [{ label: tx("Cancel"), cls: 'outline', value: null }, { label: tx("Keep my games"), cls: 'outline', value: 'keep' }, { label: tx("Move them to the list"), value: 'reset' }]);
      if (!r) { revert(); return; }
      reset = r === 'reset';
    }
    if (!(await setLibrary(m, reset))) revert();
  },
  setting: async (d, el) => {
    const v = d.inv ? !el.checked : el.checked; // "inv": ayar ters tutuluyor (ör. noShots)
    await act(() => api('/api/settings', { [d.k]: v }));
    if (d.k === 'autostart') S.autostart = v;
    else S.settings[d.k] = v;
  },
  modToggle: async (d, el) => {
    const ok = await act(() => api(`/api/games/${d.id}/mods/toggle`, { key: d.k, name: d.name }));
    if (!ok) el.checked = !el.checked;
    S.mods = null; loadMods();
  },
};

document.addEventListener('click', (e) => {
  const el = e.target.closest('[data-act]');
  if (!el || el.closest('#modal')) return;
  e.preventDefault();
  e.stopPropagation();
  const f = ACT[el.dataset.act];
  if (f) f(el.dataset, el, e);
});
document.addEventListener('change', (e) => {
  const el = e.target.closest('[data-act-change]');
  if (!el) return;
  const f = CHANGE[el.dataset.actChange];
  if (f) f(el.dataset, el, e);
});
$('#search').addEventListener('input', (e) => {
  S.query = e.target.value;
  if (S.detailId) location.hash = '#/library'; else renderLibrary();
  setTimeout(() => $('#search').focus(), 0);
});
$('#btnAdd').onclick = () => ACT.addGame();
// Masaüstü uygulaması gibi davran: yenileme/yazdırma kısayollarını kapat, Ctrl+F arama kutusuna gitsin.
document.addEventListener('keydown', (e) => {
  const k = e.key.toLowerCase();
  if (e.key === 'F5' || (e.ctrlKey && (k === 'r' || k === 'p' || k === 'u' || k === 's'))) { e.preventDefault(); return; }
  if (e.ctrlKey && k === 'f') { e.preventDefault(); $('#search').focus(); $('#search').select(); }
  if (e.key === 'Escape' && document.activeElement === $('#search') && S.query) { $('#search').value = ''; S.query = ''; renderLibrary(); }
});
document.addEventListener('dragover', (e) => e.preventDefault());
document.addEventListener('drop', (e) => e.preventDefault());
$('#btnScan').onclick = () => ACT.scan();

function updateScanBtn() {
  const b = $('#btnScan');
  b.classList.toggle('spin', S.scanning);
  b.querySelector('span').textContent = S.scanning ? tx("Scanning") : tx("Scan");
}

// ---------------------------------------------------------------- güncellemeler
// Release notes: "- item", "## heading", **bold**. Everything is escaped first.
// Notes can be bilingual: English first, then a line "<!-- tr -->" and the Turkish notes (0.9.0).
function pickNotes(t) {
  const parts = String(t || '').split(/^\s*<!--\s*tr\s*-->\s*$/m);
  if (LANG !== 'tr' || parts.length < 2 || !parts[1].trim()) return parts[0];
  return parts[1].replace(/^\s*#+\s*Türkçe\s*$/m, '');
}
function notesHTML(t) {
  const inline = (s) => esc(s).replace(/\*\*(.+?)\*\*/g, '<b>$1</b>');
  let html = '', list = false;
  for (const raw of pickNotes(t).split('\n')) {
    const l = raw.trim();
    const bullet = l.match(/^[-*•]\s+(.*)$/);
    if (bullet) { if (!list) { html += '<ul class="notes">'; list = true; } html += `<li>${inline(bullet[1])}</li>`; continue; }
    if (list) { html += '</ul>'; list = false; }
    if (!l) continue;
    const h = l.match(/^#+\s+(.*)$/);
    html += h ? `<h4 class="notes-h">${inline(h[1])}</h4>` : `<p class="notes-p">${inline(l)}</p>`;
  }
  if (list) html += '</ul>';
  return html || `<p class="notes-p">${tx("No notes were written for this version.")}</p>`;
}
const updHidden = (v) => pref('updHide', '') === v;
function updSize(n) { return n ? fmtSize(n) : ''; }

function applyUpd(u) {
  const before = JSON.stringify(S.upd);
  S.upd = u || {};
  if (JSON.stringify(S.upd) === before) return;
  renderUpdBar();
  const p = $('#updPanel');
  const a = document.activeElement;
  if (p && $('#modal').classList.contains('hidden') && !(a && p.contains(a) && a.tagName === 'INPUT')) p.innerHTML = updPanelHTML();
}

function renderUpdBar() {
  const u = S.upd || {}, bar = $('#updBar');
  const r = u.ready, av = u.avail;
  let cls = '', html = '';
  const restartBtn = (urgent) => u.gameRunning
    ? `<span class="upd-wait">${tx("Will install when the game closes")}</span><button class="btn small outline" data-act="updForce" title="${tx("If the game looks open but isn't, or you don't want to wait: only SaveHarbor restarts, the game isn't touched.")}">${tx("Install now anyway")}</button>`
    : `<button class="btn small ${urgent ? '' : 'outline'}" data-act="updInstall">${tx("Restart now")}</button>`;
  if (u.justUpdated) {
    cls = 'ok';
    html = `<span class="upd-ico">✓</span><span class="upd-t">${tx("Updated to <b>SaveHarbor v{0}</b>.", esc(u.current))}</span>
      <button class="btn small outline" data-act="updNotes" data-cur="1">${tx("What's new?")}</button>
      <button class="iconbtn upd-x" data-act="updSeen" title="${tx("Close")}">${I.x}</button>`;
  } else if (r && r.urgent) {
    cls = 'urgent';
    html = `<span class="upd-ico">⚠</span><span class="upd-t"><b>${tx("Important update ready: v{0}", esc(r.version))}</b> · ${esc(updSize(r.size))}<small>${esc(firstNote(r.notes))}</small></span>
      <button class="btn small outline" data-act="updNotes">${tx("Details")}</button>${restartBtn(true)}`;
  } else if (r && !updHidden(r.version)) {
    html = `<span class="upd-ico">⟳</span><span class="upd-t"><b>${tx("v{0} ready", esc(r.version))}</b> · ${u.mode === 'auto' && !u.userWants ? tx("SaveHarbor will update itself the next time it starts.") : tx("Restart to install.")}</span>
      <button class="btn small outline" data-act="updNotes">${tx("What's new?")}</button>${restartBtn(false)}
      <button class="iconbtn upd-x" data-act="updHide" data-v="${esc(r.version)}" title="${tx("Hide")}">${I.x}</button>`;
  } else if (u.phase === 'downloading' && av && (u.userWants || av.urgent)) {
    cls = av.urgent ? 'urgent' : '';
    html = `<span class="upd-ico">↓</span><span class="upd-t"><b>${tx("Downloading v{0}", esc(av.version))}</b> · ${pct(u)}%</span><span class="prog"><i style="width:${pct(u)}%"></i></span>`;
  } else if (av && u.mode === 'manual' && !av.bad && !r && (av.urgent || (!av.skipped && !updHidden(av.version)))) {
    cls = av.urgent ? 'urgent' : '';
    html = `<span class="upd-ico">${av.urgent ? '⚠' : '★'}</span><span class="upd-t"><b>${av.urgent ? tx("Important update: v{0}", esc(av.version)) : tx("New version: v{0}", esc(av.version))}</b> · ${esc(updSize(av.size))}<small>${esc(firstNote(av.notes))}</small></span>
      <button class="btn small outline" data-act="updNotes">${tx("Details")}</button>
      <button class="btn small" data-act="updInstall">${tx("Download and install")}</button>
      ${av.urgent ? '' : `<button class="iconbtn upd-x" data-act="updHide" data-v="${esc(av.version)}" title="${tx("Hide")}">${I.x}</button>`}`;
  }
  if (!html && S.crash && !S.crashHide) {
    // 0.9.1: önceki açılışta program çöktü
    cls = 'urgent';
    html = `<span class="upd-ico">⚠</span><span class="upd-t"><b>${tx("SaveHarbor closed unexpectedly last time")}</b> · ${esc(fmtAgo(S.crash.at))}<small>${tx("Sending a report helps get it fixed. It contains no personal details.")}</small></span>
      ${S.sentry ? `<button class="btn small" data-act="crashSend">${tx("Send report")}</button>` : `<button class="btn small" data-act="reportProblem" data-crash="1">${tx("Report")}</button>`}
      <button class="iconbtn upd-x" data-act="crashDismiss" title="${tx("Close")}">${I.x}</button>`;
  }
  if (S.launch === 'archive' && S.setupUrl) {
    // 0.8.2: WinRAR/zip'in İÇİNDEN açılmış: exe geçici klasörde tek başına; güncelleme ve Birlikte Oyna çalışmaz.
    // Güncelleme şeridinden önce gelir (bu kopyaya güncelleme kurulmaz).
    cls = 'urgent';
    html = `<span class="upd-ico">⚠</span><span class="upd-t">${tx("<b>SaveHarbor was opened from inside an archive (WinRAR / zip).</b> Updates and Play Together don't work this way, and the program is deleted when you close the archive.")}<small>${tx("Download and run the installer: it takes a few seconds, and your play times, settings and Google connection are kept.")}</small></span>
      <button class="btn small" data-act="openUrl" data-url="${esc(S.setupUrl)}">${tx("Download installer")}</button>`;
  } else if (!html && S.launch === 'portable' && !S.portHide && S.setupUrl) {
    // 0.8.2: kurulum sihirbazı olmadan (ör. GitHub'daki güncelleme zip'i bir klasöre çıkarılıp) açılmış kopya
    html = `<span class="upd-ico">⬇</span><span class="upd-t">${tx("<b>SaveHarbor is running without being installed.</b> Install it for a Start menu shortcut and Play Together.")}<small>${tx("After installing you can delete this folder; your play times, settings and Google connection are kept.")}</small></span>
      <button class="btn small" data-act="openUrl" data-url="${esc(S.setupUrl)}">${tx("Download installer")}</button>
      <button class="iconbtn upd-x" data-act="portHide" title="${tx("Hide for now")}">${I.x}</button>`;
  }
  bar.className = html ? cls : 'hidden';
  bar.innerHTML = html;
  const dot = (r && r.urgent) || (av && av.urgent && !r) || (av && u.mode === 'manual' && !av.skipped && !av.bad) || (r && !updHidden(r.version));
  $('#updDot').classList.toggle('hidden', !dot);
  $('#updDot').classList.toggle('red', !!((r && r.urgent) || (av && av.urgent)));
}
function firstNote(t) {
  const l = pickNotes(t).split('\n').map((x) => x.trim().replace(/^[-*•#]+\s*/, '').replace(/\*\*/g, '')).find(Boolean);
  return l || '';
}
const pct = (u) => (u.total ? Math.min(100, Math.floor((u.done * 100) / u.total)) : 0);

function updPanelHTML() {
  const u = S.upd || {}, r = u.ready, av = u.avail;
  const mode = u.mode || 'auto';
  const check = u.lastCheck ? tx("Last checked {0}", esc(fmtAgo(u.lastCheck))) : tx("Not checked yet");
  let card = '';
  if (u.failed) {
    card = `<div class="upd-card bad"><b>${tx("v{0} couldn't start on this PC.", esc(u.failed))}</b><p>${tx("Nothing was lost: SaveHarbor went back to v{0} by itself. This version won't be tried automatically again.", esc(u.current))}</p>
      <button class="btn small outline" data-act="updRetry" data-v="${esc(u.failed)}">${tx("Try again anyway")}</button></div>`;
  } else if (r) {
    card = `<div class="upd-card ${r.urgent ? 'urgent' : 'ready'}"><div class="upd-head"><b>${tx("v{0} ready", esc(r.version))}</b>${r.urgent ? `<span class="pill red">${tx("Urgent")}</span>` : ''}<span class="pill">${esc(updSize(r.size))}</span></div>
      <div class="upd-notes">${notesHTML(r.notes)}</div>
      <div class="upd-btns">${u.gameRunning ? `<span class="upd-wait">${tx("Game running: will install when it closes")}</span><button class="btn small outline" data-act="updForce">${tx("Install now anyway")}</button>` : `<button class="btn small" data-act="updInstall">${tx("Restart now")}</button>`}
      <span class="dim">${mode === 'auto' ? tx("If you don't press it, it installs by itself next time SaveHarbor starts or while it's in the tray.") : ''}</span></div></div>`;
  } else if (u.phase === 'downloading' && av) {
    card = `<div class="upd-card"><div class="upd-head"><b>${tx("Downloading v{0}", esc(av.version))}</b><span class="pill">${esc(updSize(u.done))} / ${esc(updSize(u.total || av.size))}</span></div>
      <span class="prog big"><i style="width:${pct(u)}%"></i></span><p class="note">${tx("When the download finishes, its signature is verified; a file with a bad signature is never installed.")}</p></div>`;
  } else if (av && av.bad) {
    card = `<div class="upd-card bad"><b>${tx("v{0} failed to start on this PC before.", esc(av.version))}</b><p>${tx("That's why it isn't tried automatically.")}</p>
      <button class="btn small outline" data-act="updRetry" data-v="${esc(av.version)}">${tx("Try again")}</button></div>`;
  } else if (av) {
    const date = av.published ? ` · ${esc(fmtDate(av.published, false))}` : '';
    card = `<div class="upd-card ${av.urgent ? 'urgent' : ''}"><div class="upd-head"><b>${tx("New version: v{0}", esc(av.version))}</b>${av.urgent ? `<span class="pill red">${tx("Urgent")}</span>` : ''}<span class="pill">${esc(updSize(av.size))}</span>${av.skipped ? `<span class="pill no">${tx("Skipped")}</span>` : ''}<span class="dim">${date}</span></div>
      <div class="upd-notes">${notesHTML(av.notes)}</div>
      <div class="upd-btns"><button class="btn small" data-act="updInstall">${tx("Download and install")}</button>
      ${av.skipped || av.urgent ? '' : `<button class="btn small outline" data-act="updSkip" data-v="${esc(av.version)}">${tx("Skip this version")}</button>`}</div></div>`;
  } else if (u.phase === 'checking') {
    card = `<div class="upd-card"><span class="dim">${tx("Checking…")}</span></div>`;
  } else if (!u.err) {
    card = `<div class="upd-card ok"><b>${tx("SaveHarbor is up to date")} ✓</b><span class="dim">${tx("You're using the latest version.")}</span></div>`;
  }
  const err = u.err ? `<p class="note upd-err">${esc(u.err)}</p>` : '';
  const cur = u.currentNotes ? `<details class="upd-cur"><summary>${tx("What's new in v{0}", esc(u.current))}</summary><div class="upd-notes">${notesHTML(u.currentNotes)}</div></details>` : '';
  return `<h3>${tx("Updates")} <span class="r"><button class="btn outline small" data-act="updCheck" id="updCheckBtn">${tx("Check now")}</button></span></h3>
    <div class="upd-meta">${tx("Installed version")} <span class="pill">v${esc(u.current || S.version)}</span><span class="dim">${check}</span></div>
    <div class="upd-mode">
      <button class="upd-opt ${mode === 'auto' ? 'on' : ''}" data-act="updMode" data-m="auto"><b>${tx("Automatic")}</b><span>${tx("Downloads in the background and installs quietly while SaveHarbor is in the tray or the next time it starts. Never while a game is running.")}</span></button>
      <button class="upd-opt ${mode === 'manual' ? 'on' : ''}" data-act="updMode" data-m="manual"><b>${tx("Manual")}</b><span>${tx("Only lets you know: you see the version, size and what's new, and you decide when to install.")}</span></button>
    </div>
    ${card}${err}${cur}`;
}

function focusUpdPanel() {
  setTimeout(() => {
    const p = $('#updPanel');
    if (!p) return;
    p.scrollIntoView({ block: 'start', behavior: 'smooth' });
    p.classList.remove('flash'); void p.offsetWidth; p.classList.add('flash');
  }, 30);
}

async function updNotesModal(cur) {
  const u = S.upd || {}, r = u.ready || u.avail;
  if (cur || !r) {
    await modal(tx("SaveHarbor v{0} · What's new", u.current), `<div class="upd-notes">${notesHTML(u.currentNotes || (u.justUpdated && u.justUpdated.notes))}</div>`, [{ label: tx("OK"), value: true }], true);
    if (u.justUpdated) ACT.updSeen();
    return;
  }
  const isReady = !!u.ready;
  const btns = [{ label: tx("Close"), cls: 'outline', value: false }];
  if (!(isReady && u.gameRunning)) btns.push({ label: isReady ? tx("Restart now") : tx("Download and install"), value: true });
  const head = `<p class="dim" style="margin:0 0 12px">v${esc(u.current)} → <b style="color:var(--text)">v${esc(r.version)}</b> · ${esc(updSize(r.size))}${r.urgent ? ` · <span class="pill red">${tx("Urgent")}</span>` : ''}</p>`;
  if (await modal(tx("Update: v{0}", r.version), head + `<div class="upd-notes">${notesHTML(r.notes)}</div>`, btns, true)) ACT.updInstall();
}

Object.assign(ACT, {
  updCheck: async () => {
    const b = $('#updCheckBtn');
    if (b) { b.disabled = true; b.textContent = tx("Checking…"); }
    const u = await act(() => api('/api/update/check', {}));
    if (u) { applyUpd(u); const p = $('#updPanel'); if (p) p.innerHTML = updPanelHTML(); if (!u.avail && !u.ready) toast(tx("SaveHarbor is up to date."), 'success'); }
    else if (b) { b.disabled = false; b.textContent = tx("Check now"); }
  },
  updMode: async (d) => {
    if ((S.upd.mode || 'auto') === d.m) return;
    await act(() => api('/api/settings', { updateMode: d.m }), d.m === 'auto' ? tx("Updates are automatic.") : tx("You'll install updates yourself."));
    S.upd.mode = d.m; S.settings.updateMode = d.m;
    const p = $('#updPanel'); if (p) p.innerHTML = updPanelHTML();
    renderUpdBar();
  },
  updInstall: async () => {
    const r = await act(() => api('/api/update/install', {}));
    if (!r) return;
    if (r.waiting === 'game') toast(tx("A game is running. The update installs and SaveHarbor reopens when the game closes."), 'info');
    else if (r.restarting) toast(tx("SaveHarbor is updating and will reopen in a few seconds…"), 'success');
    else if (r.downloading) toast(tx("Downloading the update; SaveHarbor will reopen when it's done."), 'info');
  },
  updForce: async () => {
    if (!(await confirmBox(tx("Install the update now"), `<p>${tx("SaveHarbor sees a game running. If the game really is open it won't be touched; only SaveHarbor closes and reopens with the new version. A few seconds of play time may not be counted.")}</p>`, tx("Install now")))) return;
    const r = await act(() => api('/api/update/install', { force: true }));
    if (r && r.restarting) toast(tx("SaveHarbor is updating and will reopen in a few seconds…"), 'success');
    else if (r && r.downloading) toast(tx("Downloading the update; SaveHarbor will reopen when it's done."), 'info');
  },
  notPlaying: async (d) => {
    const g = byId(d.id), exe = S.runExe[d.id] || tx("This program");
    if (!(await confirmBox(tx("Not playing this game?"), `<p>${tx("While <b class=\"mono\">{0}</b> is open, SaveHarbor thinks <b>{1}</b> is running.", esc(exe), esc(g ? g.name : tx("this game")))}</p><p>${tx("If this program isn't the game itself, confirm: it stops counting as this game, your friends won't see you in it, and this session's time is undone. The program itself isn't touched. You can undo this from the \"Ignored\" row on the General tab.")}</p>`, tx("Not playing")))) return;
    await act(() => api(`/api/games/${d.id}/not-playing`, {}));
  },
  unignoreExe: async (d) => { await act(() => api(`/api/games/${d.id}/unignore-exe`, { exe: d.exe }), tx("This program will count again.")); },
  updSkip: async (d) => { await act(() => api('/api/update/skip', { version: d.v }), tx("v{0} skipped. I'll let you know again when a newer version is out.", d.v)); },
  updRetry: async (d) => { const r = await act(() => api('/api/update/retry', { version: d.v })); if (r) toast(tx("Trying again…"), 'info'); },
  updHide: (d) => { setPref('updHide', d.v); renderUpdBar(); },
  portHide: () => { S.portHide = true; renderUpdBar(); },
  updSeen: async () => { if (S.upd.justUpdated) { delete S.upd.justUpdated; renderUpdBar(); } await act(() => api('/api/update/notes-seen', {})); },
  updNotes: (d) => updNotesModal(!!d.cur),
});

// ---------------------------------------------------------------- canlı durum
let fails = 0;
async function poll() {
  try {
    const openChat = S.chat && document.visibilityState === 'visible' ? '&chat=' + encodeURIComponent(S.chat.id) : '';
    const st = await api(`/api/status?since=${S.lastEvent}${openChat}`);
    fails = 0;
    $('#offline').classList.add('hidden');
    if (!S.firstPoll) (st.events || []).forEach((ev) => toast(ev.text, ev.kind, ev.route));
    // Yedek/yükleme/geri yükleme olduysa o oyunun Drive karşılaştırması tazelensin.
    (st.events || []).forEach((ev) => { if (ev.gameId && ev.kind !== 'info' && S.cmp[ev.gameId]) { delete S.cmp[ev.gameId]; if (S.detailId === ev.gameId) loadCompare(ev.gameId); } });
    S.firstPoll = false;
    S.lastEvent = st.lastEvent;
    const keys = (o) => JSON.stringify(Object.keys(o || {}).sort());
    const changed = keys(st.running) !== keys(S.running) || JSON.stringify(st.busy) !== JSON.stringify(S.busy) || st.scanning !== S.scanning;
    S.running = st.running || {}; S.runExe = st.runExe || {}; S.runAt = Date.now(); S.busy = st.busy || {};
    const scanChanged = st.scanning !== S.scanning;
    S.scanning = st.scanning;
    if (scanChanged) updateScanBtn();
    if (st.update) applyUpd(st.update);
    if (st.social !== undefined && st.social !== S.socRev) {
      await loadSocial();
      renderAccount();
      if ((location.hash || '').startsWith('#/friends')) { if ($('#frSide')) updateFriends(); else route(); }
    }
    if (st.coop !== undefined && st.coop !== S.coopRev && typeof loadCoop === 'function') await loadCoop();
    if (st.rev !== S.rev) { await loadState(); rerender(true); }
    else if (changed) rerender(false);
  } catch (e) {
    if (++fails >= 4) $('#offline').classList.remove('hidden');
  }
  setTimeout(poll, 1500);
}
setInterval(() => {
  document.querySelectorAll('[data-clock]').forEach((el) => { el.textContent = fmtClock(runSec(el.dataset.clock)); });
}, 1000);

(async function init() {
  i18nDom();
  try { await loadState(); await loadSocial(); renderAccount(); } catch (e) { $('#offline').classList.remove('hidden'); }
  updateScanBtn();
  route();
  poll();
  setTimeout(async () => { await maybeLibraryChoice(); maybeWelcome(); }, 700);
})();
