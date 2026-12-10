/*
 * SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
 * https://github.com/mehmetonurlu/saveharbor
 * SPDX-License-Identifier: GPL-3.0-only
 * Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
 * and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
 */
'use strict';
/* SaveHarbor · Play Together (0.8.0) — made by Mehmet Onurlu with Claude
   "Play Together" button + right-click menu in the friends list, session cards,
   hotkey overlay, Settings → Play Together panel, LAN info on the game page. */

Object.assign(S, { coop: null, coopRev: -1, ovl: false, coopSkew: 0 });

const IC = {
  play: '<svg viewBox="0 0 24 24"><path d="M4 7h16v10H4zm2 2v6h3v-2h2v-2H9V9zm9 1a1 1 0 1 0 0 2 1 1 0 0 0 0-2zm2 2a1 1 0 1 0 0 2 1 1 0 0 0 0-2z"/></svg>',
  lan: '<svg viewBox="0 0 24 24"><path d="M10 2h4v5h-1v3h7v5h1v5h-4v-5h1v-3h-5v3h1v5h-4v-5h1v-3H6v3h1v5H3v-5h1v-5h7V7h-1z"/></svg>',
  x: '<svg viewBox="0 0 24 24"><path d="M6.4 5 12 10.6 17.6 5 19 6.4 13.4 12l5.6 5.6-1.4 1.4-5.6-5.6L6.4 19 5 17.6 10.6 12 5 6.4z"/></svg>',
};

async function loadCoop() {
  try { S.coop = await api('/api/coop'); S.coopRev = S.coop.rev; S.coopSkew = (S.coop.view && S.coop.view.now) ? S.coop.view.now - Date.now() : 0; }
  catch (_) { return; }
  if ((location.hash || '').startsWith('#/friends') && $('#frSide')) updateFriends();
  if (S.ovl) renderOverlay();
  const p = $('#coopPanel');
  if (p) p.outerHTML = coopSettingsHTML();
}

const coopView = () => (S.coop && S.coop.view) || { sessions: [] };
const coopFriend = (uid) => (S.coop && S.coop.friends && S.coop.friends[uid]) || null;

// ---------------------------------------------------------------- arkadaş satırı
function coopBtnHTML(f) {
  if (f.state !== 'game') return '';
  const c = coopFriend(f.uid);
  if (!c) return '';
  if (inSessionWith(f.uid)) return `<span class="coop-tag">${IC.lan}${tx("Together")}</span>`;
  if (c.ok) return `<button class="btn small coop-btn" data-act="coopInvite" data-uid="${esc(f.uid)}" title="${esc(c.warn || tx("You're playing the same game: set up a virtual LAN and join LAN in the game"))}">${IC.play}${tx("Play Together")}</button>`;
  return '';
}

function inSessionWith(uid) {
  return coopView().sessions.some((s) => s.state === 'active' && (s.peers || []).some((p) => p.uid === uid && !['rejected', 'expired'].includes(p.state)));
}

// ---------------------------------------------------------------- oturum kartları
function peerStateHTML(p) {
  const path = { lan: tx("Same network"), v6: tx("Direct · IPv6"), stun: tx("Direct"), upnp: tx("Direct"), relay: tx("Via relay") }[p.path] || '';
  switch (p.state) {
    case 'invited': return `<span class="dim">${tx("Invited — waiting for an answer")}</span>`;
    case 'connecting': return `<span class="coop-wait">${tx("Connecting…")}</span>`;
    case 'reconnecting': return `<span class="coop-wait">${tx("Reconnecting…")}</span>`;
    case 'connected': return `<span class="st-game">${tx("Connected")} · ${esc(path)}${p.rttMs ? ` · ${p.rttMs} ms` : ''}</span>`;
    case 'failed': return `<span class="coop-err">${tx("Couldn't connect")}${p.error ? ': ' + esc(p.error) : ''}</span>`;
    case 'rejected': return `<span class="dim">${tx("Declined")}</span>`;
    case 'expired': return `<span class="dim">${tx("Invite expired")}</span>`;
  }
  return esc(p.state || '');
}

function copyBtn(text) { return `<button class="iconbtn sm" data-act="coopCopy" data-t="${esc(text)}" title="${tx("Copy")}">${IS.copy}</button>`; }

function sessionCardHTML(s) {
  const v = coopView();
  if (s.state === 'pending') {
    const left = Math.max(0, Math.min(120, Math.round((s.at + 120000 - (Date.now() + (S.coopSkew || 0))) / 1000)));
    return `<div class="coop-card invite"><div class="coop-k">${IC.lan}${tx("PLAY TOGETHER INVITE")}</div>
      <div class="coop-t">${tx("<b>{0}</b> invites you to play <b>{1}</b> together.", esc(s.hostName), esc(s.gameName || tx("a game")))}</div>
      <div class="coop-s dim">${tx("If you accept, you'll both join a virtual LAN; go to LAN in the game and you'll see each other. Time left: {0} s", left)}</div>
      <div class="coop-s dim coop-warn">${tx("Only play with people you trust. Never run a game file or program someone sent you.")}</div>
      <div class="coop-acts"><button class="btn outline small" data-act="coopReject" data-sid="${s.sid}">${tx("Decline")}</button><button class="btn small" data-act="coopAccept" data-sid="${s.sid}">${tx("Accept")}</button></div></div>`;
  }
  const peers = (s.peers || []).map((p) => `<div class="coop-peer">
      <span class="avw">${avHTML(p.name, (friendOf(p.uid) || {}).photo)}<i class="dot ${p.state === 'connected' ? 'game' : 'offline'}"></i></span>
      <div class="grow"><div class="t">${esc(p.name || '')}${s.host ? '' : ` <span class="pill">${tx("Host")}</span>`}</div><div class="s">${peerStateHTML(p)}</div></div>
      ${p.ip ? `<span class="mono coop-ip" title="${tx("Your friend's virtual IP")}">${esc(p.ip)}</span>${copyBtn(p.ip)}` : ''}
      ${s.host && p.state !== 'rejected' && p.state !== 'expired' ? `<button class="iconbtn sm" data-act="coopKick" data-sid="${s.sid}" data-uid="${esc(p.uid)}" title="${tx("Remove from session")}">${IC.x}</button>` : ''}
    </div>`).join('');
  const any = (s.peers || []).some((p) => p.state === 'connected');
  const failed = (s.peers || []).length && (s.peers || []).every((p) => ['failed', 'rejected', 'expired'].includes(p.state));
  const hostName = s.host ? tx("You") : s.hostName;
  const hint = any
    ? (s.host
      ? tx("Host the game as <b>LAN</b> (e.g. Multiplayer → LAN → Create game). Your friend will see you in the LAN list.")
      : tx("Go to the <b>LAN</b> section in the game; you'll see the game {0} hosted there. If it's not listed, connect by IP: {1}", esc(hostName), `<span class="mono">${esc(((s.peers || [])[0] || {}).ip || '')}</span>`))
    : failed ? tx("Disconnect and try again. If the problem continues, Settings → Play Together → <b>Connection test</b> shows both your networks.")
      : tx("Connecting… What to do in the game will appear here once connected.");
  return `<div class="coop-card"><div class="coop-k">${IC.lan}${tx("PLAY TOGETHER")} · <span lang="en">${esc((s.gameName || '').toLocaleUpperCase('en'))}</span></div>
    ${peers}
    <div class="coop-hint">${hint}</div>
    <div class="coop-foot"><span class="dim">${tx("Your virtual IP:")} <span class="mono">${esc(v.myIp || '—')}</span></span>
      <button class="btn danger small" data-act="coopEnd" data-sid="${s.sid}">${tx("Disconnect")}</button></div></div>`;
}

function coopStripHTML() {
  const ss = coopView().sessions || [];
  if (!ss.length) return '';
  return `<div class="coop-strip">${ss.map(sessionCardHTML).join('')}</div>`;
}

// ---------------------------------------------------------------- sağ tık menüsü
function closeCtx() { const m = $('#ctxMenu'); if (m) m.remove(); }
function openCtx(uid, x, y) {
  closeCtx();
  const f = friendOf(uid);
  if (!f) return;
  const c = coopFriend(uid) || { ok: false, reason: tx("Your friend isn't in a game right now.") };
  const inS = inSessionWith(uid);
  const items = [];
  if (inS) items.push(`<button data-act="coopShow"><b>${IC.lan}${tx("You're playing together")}</b><span>${tx("Connection details")}</span></button>`);
  else items.push(`<button data-act="coopInvite" data-uid="${esc(uid)}" ${c.ok ? '' : 'disabled'}><b>${IC.play}${tx("Play Together")}</b><span>${esc(c.ok ? (c.warn || tx("Set up a virtual LAN and invite to the game")) : c.reason)}</span></button>`);
  items.push(`<button data-act="dm" data-uid="${esc(uid)}"><b>${IS.chat}${tx("Send message")}</b></button>`);
  items.push(`<button data-act="friendMenu" data-uid="${esc(uid)}"><b>${IS.more}${tx("More")}</b></button>`);
  const m = document.createElement('div');
  m.id = 'ctxMenu';
  m.className = 'ctx';
  m.innerHTML = `<div class="ctx-h">${esc(f.name)}<span>${f.state === 'game' ? tx("Playing {0}", esc(f.game)) : ''}</span></div>${items.join('')}`;
  document.body.appendChild(m);
  const r = m.getBoundingClientRect();
  m.style.left = Math.min(x, innerWidth - r.width - 8) + 'px';
  m.style.top = Math.min(y, innerHeight - r.height - 8) + 'px';
}
document.addEventListener('contextmenu', (e) => {
  const row = e.target.closest('[data-ctx-uid]');
  const game = e.target.closest('[data-ctx-game]');
  e.preventDefault(); // tarayıcı menüsü hiçbir yerde çıkmasın
  if (row) openCtx(row.dataset.ctxUid, e.clientX, e.clientY);
  else if (game && typeof openGameCtx === 'function') openGameCtx(game.dataset.ctxGame, e.clientX, e.clientY); // 0.9.1: kütüphanede oyun menüsü
  else closeCtx();
});
document.addEventListener('mousedown', (e) => { if (!e.target.closest('#ctxMenu')) closeCtx(); }, true);

// ---------------------------------------------------------------- eylemler
async function coopInstallFlow() {
  const yes = await confirmBox(tx("Play Together — one-time setup"),
    `<p>${tx("So you can play LAN games with your friends, SaveHarbor will install a small <b>virtual network service</b> (once).")}</p>
     <ul class="ticks"><li>${tx("Windows will ask for administrator permission (the screen may dim for a moment)")}</li><li>${tx("It only runs during Play Together and shuts itself down afterwards")}</li>
     <li>${tx("Game traffic goes straight to your friend; everything in between is encrypted (WireGuard)")}</li></ul>`, tx("Install"));
  if (!yes) return false;
  toast(tx("Installing… Windows will ask for permission."), 'info');
  const r = await act(() => api('/api/coop/install', {}), tx("Virtual network installed."));
  await loadCoop();
  return !!r;
}

Object.assign(ACT, {
  coopInvite: async (d) => {
    closeCtx();
    const c = coopFriend(d.uid);
    let r = await act(() => api('/api/coop/invite', { uid: d.uid }));
    if (r && r.needInstall) {
      if (!(await coopInstallFlow())) return;
      r = await act(() => api('/api/coop/invite', { uid: d.uid }));
    }
    if (r && r.sid) {
      const f = friendOf(d.uid);
      toast(tx("{0} was invited. You'll connect once they accept.", f ? f.name : tx("Your friend")), 'success');
      if (c && c.warn) toast(c.warn, 'info');
      loadCoop();
    }
  },
  coopAccept: async (d) => { if (await act(() => api('/api/coop/accept', { sid: d.sid }), tx("Accepted — connecting…"))) loadCoop(); },
  coopReject: async (d) => { await act(() => api('/api/coop/reject', { sid: d.sid })); loadCoop(); },
  coopEnd: async (d) => {
    if (!(await confirmBox(tx("Disconnect"), `<p>${tx("End the Play Together session? Your friend's connection closes too.")}</p>`, tx("Disconnect"), 'danger'))) return;
    await act(() => api('/api/coop/end', { sid: d.sid }), tx("Session ended."));
    loadCoop();
  },
  coopKick: async (d) => { await act(() => api('/api/coop/kick', { sid: d.sid, uid: d.uid })); loadCoop(); },
  coopCopy: async (d) => {
    try { await navigator.clipboard.writeText(d.t); toast(tx("Copied: {0}", d.t), 'success'); } catch (_) { toast(d.t, 'info'); }
  },
  coopShow: () => { closeCtx(); if (!S.ovl) location.hash = '#/friends/coop'; },
  coopInstall: () => coopInstallFlow(),
  coopUpdateNet: async () => {
    toast(tx("Updating… Windows will ask for permission."), 'info');
    await act(() => api('/api/coop/install', { update: true }), tx("Virtual network service updated."));
    await loadCoop();
  },
  coopUninstall: async () => {
    if (!(await confirmBox(tx("Remove virtual network"), `<p>${tx("Remove the Play Together service? It's installed again whenever you want to use it.")}</p>`, tx("Remove"), 'danger'))) return;
    await act(() => api('/api/coop/uninstall', {}), tx("Removed."));
    loadCoop();
  },
  coopKey: async (d) => {
    if (await act(() => api('/api/coop/settings', { overlayKey: d.k }))) { await loadCoop(); }
  },
  coopDiag: async () => {
    const box = $('#coopDiag');
    if (box) box.innerHTML = `<span class="coop-wait">${tx("Testing… (about 10 s)")}</span>`;
    let r = await act(() => api('/api/coop/diag', {}));
    if (r && r.needInstall) { if (!(await coopInstallFlow())) { if (box) box.innerHTML = ''; return; } r = await act(() => api('/api/coop/diag', {})); }
    if (!r || !box) { if (box) box.innerHTML = ''; return; }
    const nat = { acik: [tx("NAT§Open"), tx("You can connect directly with everyone."), 'ok'], orta: [tx("Moderate"), tx("You can connect directly with most friends."), 'ok'], siki: [tx("Strict"), tx("Direct connections are hard; a relay may be needed."), 'warn'] }[r.nat] || [tx("Unknown"), tx("Couldn't reach the internet."), 'warn'];
    const relay = r.relay && r.relay.startsWith('ok') ? tx("Reachable ({0})", esc(r.relay.slice(3))) : r.relay === 'yok' ? tx("Not set up yet") : tx("Unreachable");
    box.innerHTML = `<div class="kv coop-kv">
      <div class="k">${tx("NAT type")}</div><div class="v"><span class="pill ${nat[2] === 'ok' ? 'ok' : ''}">${nat[0]}</span> <span class="dim">${nat[1]}</span></div>
      <div class="k">IPv6</div><div class="v">${r.ipv6 ? `<span class="pill ok">${tx("Yes")}</span> <span class="dim">${tx("Can connect directly even behind strict NAT")}</span>` : `<span class="dim">${tx("No")}</span>`}</div>
      <div class="k">${tx("Router port opening")}</div><div class="v">${r.upnp ? `<span class="pill ok">${tx("Working (UPnP)")}</span>` : `<span class="dim">${tx("None or turned off")}</span>`}</div>
      <div class="k">${tx("Relay server")}</div><div class="v">${relay}</div>
      <div class="k">${tx("Your virtual IP")}</div><div class="v"><span class="mono">${esc(r.myIp || '—')}</span></div>
      ${r.conflict ? `<div class="k">${tx("Warning")}</div><div class="v coop-err">${tx("Your home network ({0}) clashes with the virtual network.", esc(r.conflict))}</div>` : ''}</div>`;
  },
  lanMark: async (d) => {
    if (await act(() => api(`/api/games/${d.id}/lan`, { state: d.s }), tx("Saved."))) fillLanRow();
  },
  ovlClose: () => api('/api/coop/overlay/close', {}).catch(() => {}),
});

// ---------------------------------------------------------------- ayarlar paneli
function coopSettingsHTML() {
  const c = S.coop || {};
  const set = c.overlaySetting || 'auto';
  const opt = (k, title, text) => `<button class="upd-opt ${set === k || (k === 'auto' && !set) ? 'on' : ''}" data-act="coopKey" data-k="${k}"><b>${title}</b><span>${text}</span></button>`;
  const st = c.installed && c.netOld
    ? `<p><span class="pill">${tx("Update available")}</span> <span class="dim">${tx("The virtual network service is out of date (v{0}). Windows asks for permission once to update it.", esc(c.netOld))}</span> <button class="btn small" data-act="coopUpdateNet">${tx("Update service")}</button></p>`
    : c.installed
    ? `<p><span class="pill ok">${tx("Installed")}</span> <span class="dim">${tx("Only runs during Play Together.")}</span> <button class="btn ghost small" data-act="coopUninstall">${tx("Remove")}</button></p>`
    : `<p><span class="pill">${tx("Not installed")}</span> <span class="dim">${tx("Installed the first time you Play Together; you can install it now if you like (Windows asks for permission).")}</span> <button class="btn small" data-act="coopInstall">${tx("Install now")}</button></p>`;
  return `<div class="panel" id="coopPanel"><h3>${IC.lan} ${tx("Play Together")}</h3>
    <p class="note" style="margin-top:0">${tx("Right-click a friend playing the same <b>LAN-capable</b> game → <b>Play Together</b>. SaveHarbor connects you both to a free virtual LAN (directly first, via a relay if that fails); go to LAN in the game and you'll see each other.")}</p>
    ${st}
    <div class="dim" style="font-size:12px;letter-spacing:.12em;text-transform:uppercase;margin:10px 0 8px">${tx("In-game panel hotkey")}</div>
    <div class="upd-mode ig-mode">
      ${opt('auto', 'Shift+Tab', tx("Shift+F1 in Steam games (so it doesn't clash with Steam's overlay)."))}
      ${opt('shift+f1', 'Shift+F1', tx("In every game."))}
      ${opt('ctrl+shift+o', 'Ctrl+Shift+O', tx("In every game."))}
      ${opt('off', tx("Off"), tx("No hotkey."))}
    </div>
    <p class="note" style="margin:-4px 0 12px">${tx("The panel opens when the game is in <b>Borderless window</b> or windowed mode. The hotkey only works while the game is in front; it doesn't touch Shift+Tab in other programs.")}</p>
    <button class="btn small ghost" data-act="coopDiag">${tx("Connection test")}</button>
    <div id="coopDiag" style="margin-top:10px"></div></div>`;
}

// ---------------------------------------------------------------- oyun sayfası: LAN satırı
async function fillLanRow() {
  const el = $('#lanRow');
  if (!el) return;
  const id = el.dataset.id;
  let l;
  try { l = await api(`/api/games/${id}/lan`); } catch (_) { return; }
  if (!$('#lanRow') || $('#lanRow').dataset.id !== id) return;
  const txt = { yes: `<span class="pill ok">${tx("Yes")}</span>`, no: `<span class="pill">${tx("No")}</span>` }[l.state] || `<span class="pill">${tx("Unknown")}</span>`;
  const src = { user: tx("your mark"), list: tx("SaveHarbor list"), pcgw: 'PCGamingWiki' }[l.source] || '';
  $('#lanRow').innerHTML = `${txt}${src ? ` <span class="dim">${src}</span>` : ''}
    ${l.source === 'user'
    ? `<button class="btn outline small" data-act="lanMark" data-id="${id}" data-s="">${tx("Remove mark")}</button>`
    : `<button class="btn outline small" data-act="lanMark" data-id="${id}" data-s="${l.state === 'yes' ? 'no' : 'yes'}">${l.state === 'yes' ? tx("Mark as no LAN") : tx("Mark as LAN supported")}</button>`}`;
}
(function hookDetail() {
  if (typeof renderDetail !== 'function') return;
  const orig = renderDetail;
  // eslint-disable-next-line no-global-assign
  renderDetail = function () { const r = orig.apply(this, arguments); fillLanRow(); return r; };
})();

// ---------------------------------------------------------------- overlay
function shOverlay(on) {
  S.ovl = !!on;
  closeCtx();
  const o = $('#overlay');
  if (!o) return;
  o.classList.toggle('hidden', !on);
  document.body.classList.toggle('ovl-on', !!on);
  if (on) { renderOverlay(); loadSocial().then(renderOverlay); loadCoop(); }
}
window.shOverlay = shOverlay;

function ovlFriendRow(f) {
  return `<div class="row fr-row ${f.state}" data-ctx-uid="${esc(f.uid)}">
    <span class="avw">${avHTML(f.name, f.photo)}<i class="dot ${f.state}"></i></span>
    <div class="grow"><div class="t">${esc(f.name)}</div><div class="s">${statusText(f)}</div></div>${coopBtnHTML(f)}</div>`;
}

function renderOverlay() {
  const o = $('#overlay');
  if (!o || !S.ovl) return;
  const s = S.soc || {};
  const fs = s.friends || [];
  const grp = [['game', tx("In game")], ['online', tx("Online")], ['offline', tx("Offline")]];
  const list = fs.length ? grp.map(([k, l]) => {
    const xs = fs.filter((f) => f.state === k);
    return xs.length ? `<div class="fr-grp">${l} — ${xs.length}</div><div class="list">${xs.map(ovlFriendRow).join('')}</div>` : '';
  }).join('') : `<p class="note">${tx("No friends yet.")}</p>`;
  const g = (S.coop && S.coop.game) || {};
  const runId = Object.keys(S.running || {})[0];
  const key = (S.coop && S.coop.hotkey) || 'Shift+Tab';
  const strip = coopStripHTML() || `<div class="coop-card"><div class="coop-k">${IC.lan}${tx("PLAY TOGETHER")}</div>
      <div class="coop-t">${tx("Right-click a friend playing the same LAN game → <b>Play Together</b>.")}</div>
      <div class="coop-s dim">${g.name ? (g.lan === '0' ? tx("{0} doesn't support LAN.", esc(g.name)) : g.lan === '1' ? tx("{0} supports LAN.", esc(g.name)) : tx("LAN support for {0} is unknown; you can still try.", esc(g.name))) : ''}</div></div>`;
  o.innerHTML = `<div class="ovl-top"><div class="brand"><b>SAVE</b>HARBOR</div>
      <div class="ovl-game">${g.name ? `${esc(g.name)}${runId ? ` · <span data-clock="${esc(runId)}">${fmtClock(runSec(runId))}</span>` : ''}` : ''}</div>
      <div class="grow"></div><div class="ovl-clock" id="ovlClock">${new Date().toLocaleTimeString(LOC, { hour: '2-digit', minute: '2-digit' })}</div>
      <button class="btn ghost small" data-act="ovlClose">${tx("Close with {0} or Esc", esc(key.toUpperCase()))} ${IC.x}</button></div>
    <div class="ovl-body"><section class="ovl-fr panel"><h3>${IS.people} ${tx("Friends")} <span class="dim">${fs.filter((f) => f.state !== 'offline').length}/${fs.length}</span></h3>${list}</section>
      <section class="ovl-side">${strip}</section></div>`;
}
setInterval(() => { const c = $('#ovlClock'); if (c && S.ovl) c.textContent = new Date().toLocaleTimeString(LOC, { hour: '2-digit', minute: '2-digit' }); }, 10000);
setInterval(() => { if (S.ovl || coopView().sessions.some((s) => s.state === 'pending')) { if (S.ovl) renderOverlay(); else if ($('#frSide')) updateFriends(); } }, 5000);
document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && S.ovl) { e.preventDefault(); ACT.ovlClose(); } });

loadCoop();
