/*
 * SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
 * https://github.com/mehmetonurlu/saveharbor
 * SPDX-License-Identifier: GPL-3.0-only
 * Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
 * and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
 */
'use strict';
/* SaveHarbor · Friends and chat — made by Mehmet Onurlu with Claude */

Object.assign(S, { soc: null, socRev: -1, ftab: 'friends', chat: null, pview: null });

const IS = {
  people: '<svg viewBox="0 0 24 24"><path d="M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zm7.5 0a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM9 13c-4 0-7 2-7 4.5V20h14v-2.5C16 15 13 13 9 13zm7.5 0c-.6 0-1.2.1-1.8.2 1.4 1 2.3 2.4 2.3 4.3V20h5v-2.5c0-2.5-2.5-4.5-5.5-4.5z"/></svg>',
  chat: '<svg viewBox="0 0 24 24"><path d="M4 4h16v12H8l-4 4zm4 5v2h8V9zm0-3v2h8V6z"/></svg>',
  send: '<svg viewBox="0 0 24 24"><path d="M3 20l18-8L3 4v6l12 2-12 2z"/></svg>',
  more: '<svg viewBox="0 0 24 24"><path d="M5 10a2 2 0 1 0 0 4 2 2 0 0 0 0-4zm7 0a2 2 0 1 0 0 4 2 2 0 0 0 0-4zm7 0a2 2 0 1 0 0 4 2 2 0 0 0 0-4z"/></svg>',
  copy: '<svg viewBox="0 0 24 24"><path d="M8 3h11v13h-2V5H8zM5 7h10v14H5z"/></svg>',
  group: '<svg viewBox="0 0 24 24"><path d="M12 4a3 3 0 1 1 0 6 3 3 0 0 1 0-6zM5 7a2.5 2.5 0 1 1 0 5 2.5 2.5 0 0 1 0-5zm14 0a2.5 2.5 0 1 1 0 5 2.5 2.5 0 0 1 0-5zM12 12c3.3 0 6 1.6 6 3.6V19H6v-3.4C6 13.6 8.7 12 12 12zm-7 1.2c.3 0 .6 0 .9.1-.6.7-.9 1.5-.9 2.3V19H1v-2.6C1 14.6 2.8 13.2 5 13.2zm14 0c2.2 0 4 1.4 4 3.2V19h-4v-3.4c0-.8-.3-1.6-.9-2.3.3-.1.6-.1.9-.1z"/></svg>',
  block: '<svg viewBox="0 0 24 24"><path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm0 2a8 8 0 0 1 6.3 12.9L7.1 5.7A8 8 0 0 1 12 4zM4 12c0-1.8.6-3.5 1.7-4.9l11.2 11.2A8 8 0 0 1 4 12z"/></svg>',
};

// ---------------------------------------------------------------- yardımcılar
const socOn = () => S.soc && S.soc.uid && S.soc.ready;
function fInitials(n) { return String(n || '?').split(/[\s@.]+/).filter(Boolean).slice(0, 2).map((x) => x[0].toLocaleUpperCase(LOC)).join('') || '?'; }
function avHTML(name, photo, cls = '') {
  const ini = `<span class="ini">${esc(fInitials(name))}</span>`;
  // 0.9.6: Liman temasında her kişinin kendi renginde yuvarlak avatarı (renk addan gelir, hep aynı kalır)
  let h = 0;
  for (const ch of String(name || '')) h = (h * 31 + ch.codePointAt(0)) % 360;
  // sadece Google profil fotoğrafı: başka sunucudaki resim, yollayana bakanın IP'sini gösterirdi
  if (photo && /^https:\/\/lh\d+\.googleusercontent\.com\//.test(photo)) return `<span class="fav-av ${cls}" style="--avh:${h}"><img src="${esc(photo)}" referrerpolicy="no-referrer" alt="" onerror="this.remove()">${ini}</span>`;
  return `<span class="fav-av ${cls}" style="--avh:${h}">${ini}</span>`;
}
function friendOf(uid) { return (S.soc && S.soc.friends || []).find((f) => f.uid === uid); }
function statusText(f) {
  if (f.state === 'game') return `<span class="st-game">${tx("Playing {0}", esc(f.game))}${f.gameSince ? ' · ' + esc(fmtPlay(Math.max(60, (Date.now() - f.gameSince) / 1000))) : ''}</span>`;
  if (f.state === 'online') return `<span class="st-on">${tx("Online")}</span>`;
  return f.lastSeen ? tx("Last seen {0}", esc(fmtAgo(new Date(f.lastSeen)))) : tx("Offline");
}
const capsule = (id) => `https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/${id}/capsule_231x87.jpg`;
const codeText = (c) => (c ? 'SH-' + c : '…');
function fmtTime(ms) { const d = new Date(ms); return `${pad(d.getHours())}:${pad(d.getMinutes())}`; }
function fmtDay(ms) {
  const d = new Date(ms), t = new Date();
  const y = new Date(); y.setDate(t.getDate() - 1);
  if (d.toDateString() === t.toDateString()) return tx("Today");
  if (d.toDateString() === y.toDateString()) return tx("Yesterday");
  return fmtDate(d, false);
}
function chatAgo(ms) {
  if (!ms) return '';
  const d = new Date(ms);
  if (d.toDateString() === new Date().toDateString()) return fmtTime(ms);
  return LANG === 'tr' ? `${d.getDate()} ${MON[d.getMonth()]}` : `${MON[d.getMonth()]} ${d.getDate()}`;
}

async function loadSocial() {
  try { S.soc = await api('/api/social'); S.socRev = S.soc.rev; }
  catch (_) { /* arka uç kapalı */ }
  socialBadge();
}
function socialBadge() {
  const b = $('#friendsBadge');
  if (!b) return;
  const n = S.soc ? (S.soc.unread || 0) + (S.soc.requests || 0) : 0;
  b.textContent = n > 99 ? '99+' : n;
  b.classList.toggle('hidden', !n);
}

// ---------------------------------------------------------------- sayfa
function friendsKey(sub) { return sub || 'friends'; }

function renderFriends(sub, arg) {
  $('#crumb').textContent = '// ' + tx("FRIENDS");
  const v = $('#view');
  const isProf = sub === 'u' && /^[A-Za-z0-9]{1,128}$/.test(arg || '');
  const key = isProf ? 'u/' + arg : friendsKey(sub);
  const s = S.soc;
  if (!s || !s.signedIn || !s.configured) { v.dataset.fr = ''; v.innerHTML = friendsGateHTML(); return; }
  const isChat = /^(dm-|g-)/.test(sub || '');
  if (['requests', 'blocked'].includes(sub)) S.ftab = sub;
  else if (!isChat && !isProf) S.ftab = 'friends';
  if (v.dataset.fr === key && $('#frSide')) { updateFriends(); return; }
  v.dataset.fr = key;
  v.innerHTML = `<div class="fr-page"><aside class="fr-side" id="frSide"></aside><section class="fr-main" id="frMain"></section></div>`;
  S.chat = null; S.pview = null;
  if (isChat) openChat(sub);
  else if (isProf) openProfile(arg);
  updateFriends(true);
}

function friendsGateHTML() {
  const s = S.soc || {};
  if (!s.signedIn) {
    return `<div class="page"><div class="pf-empty"><div class="pf-av big">${IS.people}</div>
      <h2>${tx("Meet up with your friends")}</h2>
      <p>${tx("Add your friends, see who's playing what, and chat one-on-one or in groups. All you need is to <b>sign in with Google</b>; your name and photo come from your profile.")}</p>
      ${S.google.configured ? `<button class="btn gbtn" data-act="googleLogin">${I.google}${tx("Sign in with Google")}</button>` : ''}</div></div>`;
  }
  return `<div class="page"><div class="pf-empty"><div class="pf-av big">${IS.people}</div>
    <h2>${tx("Social server isn't set up")}</h2>
    <p>${tx("This SaveHarbor build has no friends server details.")} ${s.embedded ? '' : tx("If you use your own build, you can enter the Firebase details in Settings → Friends.")}</p>
    ${s.embedded ? '' : `<a class="btn outline" href="#/settings">${tx("Go to Settings")}</a>`}</div></div>`;
}

// updateFriends sayfayı yeniden kurmadan günceller (yazılan mesaj kaybolmasın).
function updateFriends(first) {
  const side = $('#frSide'), main = $('#frMain');
  if (!side || !main) return;
  side.innerHTML = sideHTML();
  if (S.chat) {
    if (first || !$('#chatMsgs')) main.innerHTML = chatShellHTML();
    updateChatHead();
    updateMute();
    checkChatNew();
  } else if (S.pview) {
    if (first || S.pview.dirty) { main.innerHTML = profViewHTML(); S.pview.dirty = false; }
  } else main.innerHTML = overviewHTML();
  SHMotion.after();
}

function connBanner() {
  const s = S.soc;
  if (s.state === 'online' || s.state === 'poll') return '';
  if (s.state === 'error') return `<div class="fr-banner err">${esc(s.error || tx("Couldn't connect to the server."))} <span class="dim">${tx("Retrying…")}</span></div>`;
  return `<div class="fr-banner">${tx("Connecting…")}${s.error ? ` <span class="dim">${esc(s.error)}</span>` : ''}</div>`;
}

function sideHTML() {
  const s = S.soc;
  const me = s.invisible ? `<span class="dim">${tx("Invisible")}</span>` : s.game ? `<span class="st-game">${tx("Playing {0}", esc(s.game))}</span>` : `<span class="st-on">${tx("Online")}</span>`;
  const cur = S.chat && S.chat.id;
  const chats = (s.chats || []).map((c) => {
    const f = c.type === 'd' ? friendOf(c.other) : null;
    const av = c.type === 'g' ? `<span class="fav-av grp">${IS.group}</span>` : avHTML(c.name, f && f.photo);
    const dot = f ? `<i class="dot ${f.state}"></i>` : '';
    const last = c.lastFrom === s.uid ? tx("You: {0}", c.last) : (c.type === 'g' && c.lastFromName ? c.lastFromName + ': ' + c.last : c.last);
    return `<a class="fr-chat ${cur === c.id ? 'on' : ''} ${c.unread ? 'unread' : ''}" href="#/friends/${esc(c.id)}">
      <span class="avw">${av}${dot}</span>
      <span class="grow"><span class="t">${esc(c.name)}</span><span class="s">${esc(last || '')}</span></span>
      <span class="r"><span class="tm">${esc(chatAgo(c.at))}</span>${c.unread ? `<b class="un">${c.unread > 99 ? '99+' : c.unread}</b>` : ''}</span></a>`;
  }).join('');
  return `<div class="fr-me">
      <span class="avw">${avHTML(s.name, S.google.photo && S.google.photo.startsWith('https') ? S.google.photo : s.photo, 'me')}<i class="dot ${s.invisible ? 'offline' : s.game ? 'game' : 'online'}"></i></span>
      <span class="grow"><span class="t">${esc(s.name || S.google.name || '')}</span><span class="s">${me}</span></span>
    </div>
    <div class="fr-code" title="${tx("Your friends can add you with this code")}"><span class="k">${tx("Your friend code")}</span><b>${esc(codeText(s.code))}</b>
      <button class="iconbtn sm" data-act="copyCode" title="${tx("Copy")}" ${s.code ? '' : 'disabled'}>${IS.copy}</button></div>
    <div class="fr-btns"><button class="btn small" data-act="addFriend">${I.plus}${tx("Add friend")}</button><button class="btn ghost small" data-act="newGroup" ${(s.friends || []).length ? '' : 'disabled'}>${IS.group}${tx("New group")}</button></div>
    <a class="fr-nav ${!S.chat ? 'on' : ''}" href="#/friends">${IS.people}<span class="grow">${tx("Friends")}</span>${s.requests ? `<b class="un">${s.requests}</b>` : `<span class="dim">${(s.friends || []).filter((f) => f.state !== 'offline').length}/${(s.friends || []).length}</span>`}</a>
    <div class="fr-sec">${tx("Chats")}</div>
    <div class="fr-chats">${chats || `<p class="note" style="padding:0 16px">${tx("No chats yet. Press “Message” on a friend or start a group.")}</p>`}</div>`;
}

function overviewHTML() {
  const s = S.soc;
  const tabs = [['friends', tx("Friends"), (s.friends || []).length], ['requests', tx("Requests"), s.requests || ''], ['blocked', tx("Blocked"), (s.blocked || []).length || '']];
  let body = '';
  if (!s.ready) body = `<div class="loading">${tx("Loading your friends list")}</div>`;
  else if (S.ftab === 'requests') body = requestsHTML();
  else if (S.ftab === 'blocked') body = blockedHTML();
  else body = friendListHTML();
  return `<div class="fr-over">${connBanner()}${typeof coopStripHTML === 'function' ? coopStripHTML() : ''}
    <div class="tabs fr-tabs">${tabs.map(([k, l, n]) => `<a class="tab ${S.ftab === k ? 'on' : ''}" href="#/friends${k === 'friends' ? '' : '/' + k}">${l}${n ? `<span class="n">${n}</span>` : ''}</a>`).join('')}</div>
    <div class="fr-body">${body}</div></div>`;
}

function friendRow(f) {
  const game = f.state === 'game' && f.appId ? `<img class="cap" src="${capsule(f.appId)}" alt="" onerror="this.remove()">` : '';
  // 1.1.0: satıra sol tık sohbeti açar (satırdaki düğmeler kendi işini yapar)
  return `<div class="row fr-row fr-click ${f.state}" data-ctx-uid="${esc(f.uid)}" data-act="dm" data-uid="${esc(f.uid)}" title="${tx("Click to chat · right-click for more")}">
    <span class="avw">${avHTML(f.name, f.photo)}<i class="dot ${f.state}"></i></span>
    <div class="grow"><div class="t">${esc(f.name)}</div><div class="s">${statusText(f)}</div></div>${game}
    ${typeof coopBtnHTML === 'function' ? coopBtnHTML(f) : ''}
    <button class="btn outline small" data-act="dm" data-uid="${esc(f.uid)}">${IS.chat}${tx("Message")}</button>
    <button class="iconbtn sm" data-act="friendMenu" data-uid="${esc(f.uid)}" title="${tx("More")}">${IS.more}</button></div>`;
}

function friendListHTML() {
  const fs = S.soc.friends || [];
  if (!fs.length) {
    return `<div class="fr-empty"><h3>${tx("No friends yet")}</h3>
      <p>${tx("Give a friend your code (<b>{0}</b>) or send a request by typing their code or email. Once they accept, you'll see what each other is playing and can chat.", esc(codeText(S.soc.code)))}</p>
      <button class="btn" data-act="addFriend">${I.plus}${tx("Add friend")}</button></div>`;
  }
  const grp = [['game', tx("In game")], ['online', tx("Online")], ['offline', tx("Offline")]];
  return grp.map(([k, l]) => {
    const list = fs.filter((f) => f.state === k);
    return list.length ? `<div class="fr-grp">${l} — ${list.length}</div><div class="list">${list.map(friendRow).join('')}</div>` : '';
  }).join('');
}

function requestsHTML() {
  const s = S.soc;
  const inc = (s.incoming || []).map((p) => `<div class="row fr-row"><span class="avw">${avHTML(p.name, p.photo)}</span>
      <div class="grow"><div class="t"><a class="plink" href="#/friends/u/${esc(p.uid)}" title="${tx("See profile")}">${esc(p.name)}</a></div><div class="s">${tx("Sent you a request")} · ${esc(fmtAgo(new Date(p.at)))}</div></div>
      <button class="btn small" data-act="accept" data-uid="${esc(p.uid)}">${tx("Accept")}</button>
      <button class="btn outline small" data-act="reject" data-uid="${esc(p.uid)}">${tx("Decline")}</button>
      <button class="iconbtn sm" data-act="blockAsk" data-uid="${esc(p.uid)}" data-name="${esc(p.name)}" title="${tx("Block")}">${IS.block}</button></div>`).join('');
  const out = (s.outgoing || []).map((p) => `<div class="row fr-row"><span class="avw">${avHTML(p.name, p.photo)}</span>
      <div class="grow"><div class="t"><a class="plink" href="#/friends/u/${esc(p.uid)}" title="${tx("See profile")}">${esc(p.name)}</a></div><div class="s">${tx("Waiting for an answer")} · ${esc(fmtAgo(new Date(p.at)))}</div></div>
      <button class="btn outline small" data-act="cancelReq" data-uid="${esc(p.uid)}">${tx("Withdraw")}</button></div>`).join('');
  if (!inc && !out) return `<div class="fr-empty"><h3>${tx("No pending requests")}</h3><p>${tx("Friend requests you receive and send show up here.")}</p></div>`;
  return `${inc ? `<div class="fr-grp">${tx("Received")} — ${s.incoming.length}</div><div class="list">${inc}</div>` : ''}
    ${out ? `<div class="fr-grp">${tx("Sent")} — ${s.outgoing.length}</div><div class="list">${out}</div>` : ''}`;
}

function blockedHTML() {
  const b = S.soc.blocked || [];
  if (!b.length) return `<div class="fr-empty"><h3>${tx("You haven't blocked anyone")}</h3><p>${tx("Someone you block can't send you requests or message you one-on-one, and their messages in shared groups are hidden from you.")}</p></div>`;
  return `<div class="list">${b.map((p) => `<div class="row fr-row"><span class="avw">${avHTML(p.name, '')}</span>
      <div class="grow"><div class="t">${esc(p.name)}</div><div class="s">${tx("Blocked {0}", esc(fmtAgo(new Date(p.at))))}</div></div>
      <button class="btn outline small" data-act="unblock" data-uid="${esc(p.uid)}">${tx("Unblock")}</button></div>`).join('')}</div>`;
}

// ---------------------------------------------------------------- profil (1.1.0)
async function openProfile(uid) {
  S.pview = { uid, loading: true, err: '', data: null, rel: '', dirty: true };
  try {
    const r = await api(`/api/social/profile/${encodeURIComponent(uid)}`);
    if (!S.pview || S.pview.uid !== uid) return;
    S.pview.data = r.profile; S.pview.rel = r.relation;
  } catch (e) {
    if (!S.pview || S.pview.uid !== uid) return;
    S.pview.err = e.message;
  }
  S.pview.loading = false; S.pview.dirty = true;
  updateFriends();
}

function profViewHTML() {
  const pv = S.pview;
  if (!pv) return '';
  if (pv.loading) return `<div class="prof"><div class="loading">${tx("Loading profile")}</div></div>`;
  if (pv.err) return `<div class="prof"><div class="fr-empty"><p style="color:var(--err)">${esc(pv.err)}</p><a class="btn outline small" href="#/friends">${tx("Back")}</a></div></div>`;
  const p = pv.data;
  const f = friendOf(p.uid);
  let acts = '';
  switch (pv.rel) {
    case 'me': acts = `<a class="btn outline small" href="#/profile">${tx("Edit profile")}</a>`; break;
    case 'friend': acts = `<button class="btn small" data-act="dm" data-uid="${esc(p.uid)}">${IS.chat}${tx("Message")}</button><button class="iconbtn sm" data-act="friendMenu" data-uid="${esc(p.uid)}" title="${tx("More")}">${IS.more}</button>`; break;
    case 'sent': acts = `<span class="pill">${tx("Request sent")}</span>`; break;
    case 'incoming': acts = `<button class="btn small" data-act="accept" data-uid="${esc(p.uid)}">${tx("Accept")}</button><button class="btn outline small" data-act="reject" data-uid="${esc(p.uid)}">${tx("Decline")}</button>`; break;
    case 'blocked': acts = `<span class="pill red">${tx("You blocked them")}</span>`; break;
    default: acts = `<button class="btn small" data-act="profRequest" data-uid="${esc(p.uid)}">${I.plus}${tx("Send request")}</button>`;
  }
  const sc = p.showcase || [];
  const total = sc.reduce((n, x) => n + (x.seconds || 0), 0);
  return `<div class="prof">
    <div class="prof-head">
      <span class="avw">${avHTML(p.name, p.photo, 'big')}${f ? `<i class="dot ${f.state}"></i>` : ''}</span>
      <div class="grow"><div class="kicker">${pv.rel === 'me' ? tx("Your public profile") : tx("SaveHarbor player")}</div>
        <h2>${esc(p.name)}</h2>
        ${f ? `<div class="s">${statusText(f)}</div>` : ''}
        <p class="prof-bio ${p.bio ? '' : 'dim'}">${p.bio ? esc(p.bio) : (pv.rel === 'me' ? tx("You haven't written a bio yet.") : tx("No bio yet."))}</p></div>
      <div class="prof-acts">${acts}</div>
    </div>
    <div class="prof-sec"><h3>${tx("Showcased games")}</h3>${sc.length > 1 ? `<span class="dim">${tx("Total {0}", esc(fmtPlay(total)))}</span>` : ''}</div>
    ${sc.length ? `<div class="sc-grid">${sc.map((x) => scCardHTML(x, false)).join('')}</div>`
      : `<p class="dim">${pv.rel === 'me' ? tx("Nothing here yet. In the library, hover over a game and press <b>Showcase</b>.") : tx("Nothing showcased yet.")}</p>`}
  </div>`;
}

// ---------------------------------------------------------------- sohbet
function chatItem(id) { return (S.soc && S.soc.chats || []).find((c) => c.id === id); }

function openChat(id) {
  S.chat = { id, msgs: [], more: false, loading: true, sending: false, lastAt: 0, err: '' };
  loadMessages();
}

function chatShellHTML() {
  return `<div class="chat">${connBanner()}<header class="chat-h" id="chatHead"></header>
    <div class="chat-msgs" id="chatMsgs"><div class="loading">${tx("Loading messages")}</div></div>
    <div class="chat-mute hidden" id="chatMute"></div>
    <div class="chat-in"><textarea id="chatText" rows="1" maxlength="500" placeholder="${tx("Type a message…  (Enter sends · Shift+Enter new line)")}"></textarea>
      <span class="chat-count hidden" id="chatCount"></span>
      <button class="btn" data-act="send" title="${tx("Send")}">${IS.send}</button></div></div>`;
}

function updateChatHead() {
  const h = $('#chatHead');
  if (!h || !S.chat) return;
  const c = chatItem(S.chat.id);
  const isGroup = S.chat.id.startsWith('g-');
  let av, title, sub, btns;
  if (isGroup) {
    av = `<span class="fav-av grp">${IS.group}</span>`;
    title = c ? c.name : tx("Group");
    sub = tx("Group chat");
    btns = `<button class="btn outline small" data-act="groupInfo">${IS.group}${tx("Members")}</button>`;
  } else {
    const other = (c && c.other) || S.chat.id.replace('dm-', '').split('-').find((u) => u !== S.soc.uid);
    const f = friendOf(other);
    av = `<a class="avw" href="#/friends/u/${esc(other)}" title="${tx("See profile")}">${avHTML(f ? f.name : c && c.name, f && f.photo)}${f ? `<i class="dot ${f.state}"></i>` : ''}</a>`;
    title = f ? f.name : (c ? c.name : tx("Chat"));
    S.chat.other = other;
    sub = f ? statusText(f) : `<span class="dim">${tx("No longer your friend")}</span>`;
    btns = f ? `<button class="iconbtn sm" data-act="friendMenu" data-uid="${esc(f.uid)}" title="${tx("More")}">${IS.more}</button>` : '';
  }
  const tt = !isGroup && S.chat.other ? `<a class="plink" href="#/friends/u/${esc(S.chat.other)}" title="${tx("See profile")}">${esc(title)}</a>` : esc(title);
  h.innerHTML = `${av}<div class="grow"><div class="t">${tt}</div><div class="s">${sub}</div></div>${btns}
    <button class="iconbtn sm" data-act="hideChat" title="${tx("Remove chat from the list")}">${I.x}</button>`;
}

async function loadMessages(older) {
  const ch = S.chat;
  if (!ch) return;
  const id = ch.id;
  let q = '';
  if (older && ch.msgs.length) q = '?before=' + encodeURIComponent(ch.msgs[0].id);
  try {
    const r = await api(`/api/social/chat/${encodeURIComponent(id)}/messages${q}`);
    if (!S.chat || S.chat.id !== id) return;
    const box = $('#chatMsgs');
    const prevH = box ? box.scrollHeight : 0, prevTop = box ? box.scrollTop : 0;
    ch.msgs = older ? [...(r.messages || []), ...ch.msgs] : (r.messages || []);
    ch.more = !!r.more; ch.loading = false; ch.err = '';
    const c = chatItem(id);
    ch.lastAt = c ? c.at : 0;
    renderMessages(older ? 'keep' : 'bottom', prevH, prevTop);
    markRead();
  } catch (e) {
    if (!S.chat || S.chat.id !== id) return;
    ch.loading = false; ch.err = e.message;
    renderMessages('bottom');
  }
}

// Sohbet listesinde bu sohbetin zamanı ilerlediyse yeni mesajları çek.
async function checkChatNew() {
  const ch = S.chat;
  if (!ch || ch.loading || ch.fetching) return;
  const c = chatItem(ch.id);
  if (!c || c.at <= ch.lastAt) { if (c && c.unread) markRead(); return; }
  ch.fetching = true;
  const id = ch.id;
  try {
    const last = ch.msgs.length ? ch.msgs[ch.msgs.length - 1].id : '';
    const r = await api(`/api/social/chat/${encodeURIComponent(id)}/messages${last ? '?after=' + encodeURIComponent(last) : ''}`);
    if (S.chat && S.chat.id === id) {
      const seen = new Set(ch.msgs.map((m) => m.id));
      const add = (r.messages || []).filter((m) => !seen.has(m.id));
      ch.msgs = last ? [...ch.msgs, ...add] : (r.messages || []);
      ch.lastAt = c.at;
      if (add.length || !last) renderMessages('auto');
      markRead();
    }
  } catch (_) { /* bir sonraki değişiklikte tekrar */ }
  ch.fetching = false;
}

let readBusy = false;
async function markRead() {
  const ch = S.chat;
  if (!ch || readBusy || document.visibilityState !== 'visible') return;
  const c = chatItem(ch.id);
  if (!c || !c.unread) return;
  readBusy = true;
  try { await api(`/api/social/chat/${encodeURIComponent(ch.id)}/read`, {}); } catch (_) { /* önemsiz */ }
  readBusy = false;
}

function renderMessages(scroll, prevH, prevTop) {
  const box = $('#chatMsgs');
  const ch = S.chat;
  if (!box || !ch) return;
  const nearBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 80;
  if (ch.err) { box.innerHTML = `<div class="chat-empty"><p style="color:var(--err)">${esc(ch.err)}</p></div>`; return; }
  if (!ch.msgs.length) {
    const c = chatItem(ch.id);
    box.innerHTML = `<div class="chat-empty">${IS.chat}<p>${c && c.type === 'g' ? tx("No messages in the group yet.") : tx("No messages yet. Be the first to write!")}</p></div>`;
    return;
  }
  const isGroup = ch.id.startsWith('g-');
  let html = ch.more ? `<div class="chat-more"><button class="btn outline small" data-act="olderMsgs">${tx("Older messages")}</button></div>` : '';
  let day = '', prev = null;
  for (const m of ch.msgs) {
    const d = fmtDay(m.at);
    if (d !== day) { html += `<div class="chat-day"><span>${esc(d)}</span></div>`; day = d; prev = null; }
    if (m.sys) {
      // Sistem satırını herhangi bir üye yazabilir: metin yazanın adıyla başlamıyorsa kimin yazdığı da görünsün.
      const by = m.fromName && !String(m.text).startsWith(m.fromName) ? ` — ${esc(m.fromName)}` : '';
      html += `<div class="msg-sys">${esc(m.text)}${by} <span>${fmtTime(m.at)}</span></div>`; prev = null; continue;
    }
    const mine = m.from === S.soc.uid;
    const cont = prev && prev.from === m.from && m.at - prev.at < 5 * 60000;
    const text = m.text ? esc(m.text) : `<i class="dim">${tx("Message from someone you blocked is hidden.")}</i>`;
    html += `<div class="msg ${mine ? 'mine' : ''} ${cont ? 'cont' : ''}">
      ${!mine && isGroup ? `<span class="msg-av">${cont ? '' : avHTML(m.fromName, m.photo)}</span>` : ''}
      <div class="bub">${!mine && isGroup && !cont ? `<div class="who">${esc(m.fromName)}</div>` : ''}<div class="tx">${text}</div><span class="tm">${fmtTime(m.at)}</span></div></div>`;
    prev = m;
  }
  box.innerHTML = html;
  if (scroll === 'keep') box.scrollTop = box.scrollHeight - prevH + prevTop;
  else if (scroll === 'bottom' || nearBottom) box.scrollTop = box.scrollHeight;
}

async function sendMessage() {
  const ta = $('#chatText');
  const ch = S.chat;
  if (!ta || !ch || ch.sending) return;
  const text = ta.value.trim();
  if (!text) return;
  ch.sending = true;
  ta.classList.add('sending');
  try {
    if (muteLeft() > 0) throw Object.assign(new Error(''), { data: { mutedUntil: S.soc.mutedUntil } });
    await api(`/api/social/chat/${encodeURIComponent(ch.id)}/send`, { text });
    ta.value = ''; autosize(ta); updateCount(ta);
    ch.lastAt = 0; // kendi mesajımızı da çek
    await checkChatNew();
    const box = $('#chatMsgs');
    if (box) box.scrollTop = box.scrollHeight;
  } catch (e) {
    if (e.data && e.data.mutedUntil) { if (S.soc) S.soc.mutedUntil = e.data.mutedUntil; updateMute(); }
    else toast(e.message, 'error');
  }
  ch.sending = false;
  ta.classList.remove('sending');
  ta.focus();
}

function autosize(ta) { ta.style.height = 'auto'; ta.style.height = Math.min(160, ta.scrollHeight) + 'px'; }
// 1.1.0: 500 karakter sınırı yaklaşınca sayaç
function updateCount(ta) {
  const c = $('#chatCount');
  if (!c || !ta) return;
  const n = [...ta.value].length;
  c.textContent = `${n}/500`;
  c.classList.toggle('hidden', n < 400);
  c.classList.toggle('full', n >= 500);
}
// 1.1.0: spam cezası (art arda çok hızlı ya da aynı mesaj): geri sayım
const muteLeft = () => Math.max(0, ((S.soc && S.soc.mutedUntil) || 0) - Date.now());
function fmtLeft(ms) {
  const s = Math.ceil(ms / 1000);
  if (s < 60) return tx("{0} s", s);
  const m = Math.ceil(s / 60);
  if (m < 60) return tx("{0} min", m);
  const h = Math.floor(s / 3600), mm = Math.floor((s % 3600) / 60);
  return mm ? tx("{0} h {1} min", h, mm) : tx("{0} h", h);
}
function updateMute() {
  const b = $('#chatMute');
  if (!b) return;
  const left = muteLeft();
  b.classList.toggle('hidden', !left);
  const ta = $('#chatText');
  if (ta) ta.closest('.chat-in').classList.toggle('muted', !!left);
  if (!left) return;
  const long = left > 60000;
  b.innerHTML = `<b>${tx("Slow down a little")}</b> ${tx("You can write again in {0}.", `<span>${esc(fmtLeft(left))}</span>`)}${long ? `<small>${tx("Spam protection: sending many messages in a row or the same message again and again makes the wait longer each time. It goes back to normal after 30 minutes without hitting the limit.")}</small>` : ''}`;
}
setInterval(() => { if ($('#chatMute') && (muteLeft() > 0 || !$('#chatMute').classList.contains('hidden'))) updateMute(); }, 1000);
document.addEventListener('keydown', (e) => {
  if (e.target && e.target.id === 'chatText' && e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); sendMessage(); }
});
document.addEventListener('input', (e) => { if (e.target && e.target.id === 'chatText') { autosize(e.target); updateCount(e.target); } });
document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') markRead(); });

// ---------------------------------------------------------------- pencereler
async function addFriendFlow() {
  const body = `<p>${tx("Type your friend's <b>friend code</b> (e.g. SH-7K2QMX) or the <b>Gmail address</b> they use in SaveHarbor.")}</p>
    <div class="field-row"><input class="field" id="afq" placeholder="${tx("SH-XXXXXX or name@gmail.com")}" autocomplete="off" spellcheck="false"><button class="btn small" id="afgo">${I.search}${tx("Find")}</button></div>
    <div id="afres"></div>
    <p class="note">${tx("Your code: <b>{0}</b> — give it to a friend and they can add you too. Nobody gets on your friends list without you accepting.", esc(codeText(S.soc.code)))}</p>`;
  const p = modal(tx("Add friend"), body, [{ label: tx("Close"), cls: 'outline', value: null }]);
  const box = $('#afres');
  let found = null;
  const show = (html) => { box.innerHTML = html; };
  const run = async () => {
    const q = $('#afq').value.trim();
    if (!q) return;
    show(`<div class="loading">${tx("Searching")}</div>`);
    try {
      const r = await api('/api/social/find', { q });
      found = r.person;
      const act = {
        friend: `<span class="pill ok">${tx("Already friends")}</span>`,
        sent: `<span class="pill">${tx("Request sent")}</span>`,
        incoming: `<button class="btn small" id="afsend">${tx("Accept their request")}</button>`,
        blocked: `<span class="pill red">${tx("You blocked them")}</span>`,
      }[r.relation] || `<button class="btn small" id="afsend">${I.plus}${tx("Send request")}</button>`;
      show(`<div class="af-card">${avHTML(found.name, found.photo)}<div class="grow"><b>${esc(found.name)}</b><span class="dim">${tx("SaveHarbor player")}</span></div>${act}</div>`);
      const b = $('#afsend');
      if (b) b.onclick = async () => {
        b.disabled = true;
        try { const x = await api('/api/social/request', { uid: found.uid }); toast(x.message, 'success'); $('#modal')._close(null); }
        catch (e) { toast(e.message, 'error'); b.disabled = false; }
      };
    } catch (e) { show(`<p style="color:var(--err);margin:6px 0 0">${esc(e.message)}</p>`); }
  };
  $('#afgo').onclick = run;
  $('#afq').onkeydown = (e) => { if (e.key === 'Enter') run(); };
  setTimeout(() => $('#afq') && $('#afq').focus(), 30);
  await p;
}

function pickFriendsHTML(exclude = []) {
  const fs = (S.soc.friends || []).filter((f) => !exclude.includes(f.uid));
  if (!fs.length) return `<p class="dim">${tx("No friends to add.")}</p>`;
  return `<div class="pick">${fs.map((f) => `<label class="pick-row"><input type="checkbox" value="${esc(f.uid)}"><span class="box"></span>${avHTML(f.name, f.photo)}<span class="grow">${esc(f.name)}</span><span class="s">${f.state === 'offline' ? '' : f.state === 'game' ? tx("In game") : tx("Online")}</span></label>`).join('')}</div>`;
}
const picked = () => [...document.querySelectorAll('#modal .pick input:checked')].map((x) => x.value);

async function newGroupFlow() {
  const p = modal(tx("New group"), `<div class="field-row"><label>${tx("Group name")}</label><input class="field" id="gname" maxlength="40" placeholder="${tx("e.g. Night Crew")}"></div>
    <p style="margin:6px 0 8px">${tx("Friends to add to the group:")}</p>${pickFriendsHTML()}
    <p class="note">${tx("A group can have up to 20 people. Whoever creates the group can add and remove members and rename it.")}</p>`,
  [{ label: tx("Cancel"), cls: 'outline', value: null }, { label: tx("Create group"), value: 'ok' }]);
  let name = '', members = [];
  $('#gname').oninput = (e) => { name = e.target.value; };
  document.querySelectorAll('#modal .pick input').forEach((x) => { x.onchange = () => { members = picked(); }; });
  setTimeout(() => $('#gname') && $('#gname').focus(), 30);
  const r = await p;
  if (r !== 'ok') return;
  const res = await act(() => api('/api/social/group', { name, members }), tx("Group created."));
  if (res && res.id) location.hash = '#/friends/' + res.id;
}

async function groupInfoFlow() {
  const cid = S.chat && S.chat.id;
  if (!cid) return;
  let g;
  try { g = await api(`/api/social/group/${encodeURIComponent(cid)}`); } catch (e) { toast(e.message, 'error'); return; }
  const mine = g.owner === S.soc.uid;
  const rows = g.members.map((p) => `<div class="row fr-row">${avHTML(p.name, p.photo)}<div class="grow"><div class="t">${esc(p.name)}${p.uid === S.soc.uid ? ` <span class="dim">${tx("(you)")}</span>` : ''}</div></div>
      ${p.uid === g.owner ? `<span class="pill cyan">${tx("Owner")}</span>` : ''}
      ${mine && p.uid !== g.owner ? `<button class="btn danger small" data-kick="${esc(p.uid)}" data-name="${esc(p.name)}">${tx("Remove")}</button>` : ''}</div>`).join('');
  const body = `${mine ? `<div class="field-row"><input class="field" id="grn" maxlength="40" value="${esc(g.name)}"><button class="btn small" id="grnb">${tx("Save name")}</button></div>` : `<p><b>${esc(g.name)}</b></p>`}
    <div class="list gm-list">${rows}</div>
    ${mine ? `<details class="gm-add"><summary class="btn outline small">${I.plus}${tx("Add friend")}</summary><div style="margin-top:10px">${pickFriendsHTML(g.members.map((x) => x.uid))}<button class="btn small" id="gaddb" style="margin-top:10px">${tx("Add selected")}</button></div></details>` : ''}`;
  const btns = [{ label: tx("Close"), cls: 'outline', value: null }, { label: tx("Leave group"), cls: 'danger', value: 'leave' }];
  if (mine) btns.splice(1, 0, { label: tx("Delete group"), cls: 'danger', value: 'delete' });
  const p = modal(tx("Group · {0}", txn(g.members.length, "{0} member", "{0} members")), body, btns, true);
  const m = $('#modal');
  m.querySelectorAll('[data-kick]').forEach((b) => {
    b.onclick = async () => {
      b.disabled = true;
      if (await act(() => api(`/api/social/group/${encodeURIComponent(cid)}/kick`, { uid: b.dataset.kick }), tx("{0} was removed from the group.", b.dataset.name))) b.closest('.row').remove();
      else b.disabled = false;
    };
  });
  if ($('#grnb')) $('#grnb').onclick = () => act(() => api(`/api/social/group/${encodeURIComponent(cid)}/rename`, { name: $('#grn').value }), tx("Group renamed."));
  if ($('#gaddb')) $('#gaddb').onclick = async () => {
    const uids = picked();
    if (!uids.length) return;
    if (await act(() => api(`/api/social/group/${encodeURIComponent(cid)}/add`, { members: uids }), tx("Added to the group."))) m._close(null);
  };
  const r = await p;
  if (r === 'leave') {
    const msg = mine && g.members.length > 1 ? `<p>${tx("If you leave, ownership passes to another member.")}</p>` : g.members.length <= 1 ? `<p>${tx("You're the only one in the group; if you leave, the group is deleted.")}</p>` : `<p>${tx("You won't see the group's messages anymore.")}</p>`;
    if (!(await confirmBox(tx("Leave group"), msg, tx("Leave"), 'danger'))) return;
    if (await act(() => api(`/api/social/group/${encodeURIComponent(cid)}/leave`, {}), tx("You left the group."))) location.hash = '#/friends';
  } else if (r === 'delete') {
    if (!(await confirmBox(tx("Delete group"), `<p>${tx("<b>{0}</b> will be deleted for everyone, along with its messages. This can't be undone.", esc(g.name))}</p>`, tx("Delete"), 'danger'))) return;
    if (await act(() => api(`/api/social/group/${encodeURIComponent(cid)}/delete`, {}), tx("Group deleted."))) location.hash = '#/friends';
  }
}

async function friendMenu(uid) {
  const f = friendOf(uid);
  if (!f) return;
  const r = await modal(f.name, `<div class="af-card">${avHTML(f.name, f.photo)}<div class="grow"><b>${esc(f.name)}</b><span>${statusText(f)}</span></div></div>
      <p class="note">${f.since ? tx("Friends since {0}.", esc(fmtDate(new Date(f.since), false))) : ''}</p>`,
  [{ label: tx("Close"), cls: 'outline', value: null }, { label: tx("Block"), cls: 'danger', value: 'block' }, { label: tx("Unfriend"), cls: 'danger', value: 'unfriend' }, { label: tx("See profile"), cls: 'outline', value: 'profile' }, { label: tx("Message"), value: 'dm' }]);
  if (r === 'dm') ACT.dm({ uid });
  else if (r === 'profile') location.hash = '#/friends/u/' + uid;
  else if (r === 'unfriend') {
    if (!(await confirmBox(tx("Unfriend"), `<p>${tx("Remove <b>{0}</b> from your friends list? They won't be notified; your one-on-one chat closes, and you can send a request again later if you like.", esc(f.name))}</p>`, tx("Remove"), 'danger'))) return;
    act(() => api('/api/social/unfriend', { uid }), tx("Removed from friends."));
  } else if (r === 'block') ACT.blockAsk({ uid, name: f.name });
}

// ---------------------------------------------------------------- eylemler
Object.assign(ACT, {
  addFriend: () => addFriendFlow(),
  newGroup: () => newGroupFlow(),
  groupInfo: () => groupInfoFlow(),
  friendMenu: (d) => friendMenu(d.uid),
  copyCode: async () => {
    const t = codeText(S.soc.code);
    try { await navigator.clipboard.writeText(t); toast(tx("Code copied: {0}", t), 'success'); }
    catch (_) { toast(tx("Your code: {0}", t), 'info'); }
  },
  dm: async (d) => {
    const r = await act(() => api('/api/social/dm', { uid: d.uid }));
    if (r && r.id) { await loadSocial(); location.hash = '#/friends/' + r.id; }
  },
  accept: async (d) => { if (await act(() => api('/api/social/accept', { uid: d.uid }), tx("You're friends now!")) && S.pview && S.pview.uid === d.uid) { await loadSocial(); openProfile(d.uid); } },
  reject: async (d) => { if (await act(() => api('/api/social/reject', { uid: d.uid })) && S.pview && S.pview.uid === d.uid) { S.pview.rel = ''; S.pview.dirty = true; updateFriends(); } },
  cancelReq: (d) => act(() => api('/api/social/cancel', { uid: d.uid }), tx("Request withdrawn.")),
  unblock: (d) => act(() => api('/api/social/unblock', { uid: d.uid }), tx("Unblocked.")),
  blockAsk: async (d) => {
    if (!(await confirmBox(tx("Block"), `<p>${tx("Block <b>{0}</b>?", esc(d.name || tx("This person")))}</p><ul class="ticks"><li>${tx("Removed from your friends list; they can't send you requests")}</li><li>${tx("They can't message you one-on-one")}</li><li>${tx("Their messages in shared groups are hidden from you")}</li></ul><p class="note">${tx("They won't be notified. You can unblock them in Friends → Blocked.")}</p>`, tx("Block"), 'danger'))) return;
    act(() => api('/api/social/block', { uid: d.uid }), tx("Blocked."));
  },
  send: () => sendMessage(),
  profRequest: async (d) => {
    const r = await act(() => api('/api/social/request', { uid: d.uid }));
    if (r) { toast(r.message, 'success'); if (S.pview && S.pview.uid === d.uid) { S.pview.rel = r.result === 'accepted' ? 'friend' : 'sent'; S.pview.dirty = true; updateFriends(); } }
  },
  olderMsgs: () => loadMessages(true),
  hideChat: async () => {
    const id = S.chat && S.chat.id;
    if (!id) return;
    if (await act(() => api(`/api/social/chat/${encodeURIComponent(id)}/hide`, {}))) location.hash = '#/friends';
  },
});

// 1.1.0: profil sayfasındaki bio ve vitrin
Object.assign(ACT, {
  saveBio: async () => {
    const el = $('#bioIn');
    if (!el) return;
    const r = await act(() => api('/api/social/bio', { bio: el.value }), tx("Bio saved."));
    if (r) { if (S.soc) S.soc.bio = r.bio; el.value = r.bio; el.blur(); }
  },
  unshowcase: async (d) => {
    if (await act(() => api('/api/social/showcase', { id: d.sid, on: false }), tx("Removed from your profile."))) { await loadSocial(); rerender(); }
  },
});

Object.assign(CHANGE, {
  socialSetting: async (d, el) => {
    await act(() => api('/api/social/settings', { [d.k]: el.checked }));
    if (S.soc) S.soc[d.k] = el.checked;
  },
});

// Ayarlar sayfasındaki "Arkadaşlar" paneli.
function socialSettingsHTML() {
  const s = S.soc || {};
  const ig = s.inGame || 'show';
  const igOpt = (m, title, text) => `<button class="upd-opt ${ig === m ? 'on' : ''}" data-act="inGameMode" data-m="${m}"><b>${title}</b><span>${text}</span></button>`;
  const tg = (key, on, label, small) => `<label class="toggle" style="margin-bottom:14px"><input type="checkbox" data-act-change="socialSetting" data-k="${key}" ${on ? 'checked' : ''}><span class="sw"></span><span class="lbl">${label}${small ? `<small>${small}</small>` : ''}</span></label><br>`;
  const cfg = s.embedded ? '' : `<details ${s.configured ? '' : 'open'} style="margin-top:6px"><summary class="dim" style="cursor:pointer">${tx("Social server (Firebase)")}</summary>
      <div style="margin-top:12px"><div class="field-row"><label>Web API Key</label><input class="field" id="fbKey" value="${esc(s.apiKey || '')}" placeholder="AIza…"></div>
      <div class="field-row"><label>Database URL</label><input class="field" id="fbUrl" value="${esc(s.databaseUrl || '')}" placeholder="https://…firebasedatabase.app"></div>
      <button class="btn small" data-act="saveFirebase">${tx("Save changes")}</button></div></details>`;
  return `<div class="panel"><h3>${IS.people} ${tx("Friends")}</h3>
    ${tg('invisible', s.invisible, tx("Invisible mode"), tx("Your friends see you as offline; they can't see what you're playing or when you were last seen. You can still see them and chat."))}
    ${tg('emailFind', s.emailFind !== false, tx("Let people find me by email"), tx("When off, people can only add you with your friend code. Your email address is never shown to anyone."))}
    ${tg('notifyGame', s.notifyGame !== false, tx("Notify me when a friend starts a game"))}
    ${tg('notifyMsg', s.notifyMsg !== false, tx("Notify me about new messages"), tx("When the SaveHarbor window isn't in front (in the tray, minimized or behind a game), a notification card appears at the bottom right. The card never takes focus from the game or minimizes it."))}
    ${tg('notifySound', s.notifySound !== false, tx("Notification sound"), tx("Plays Windows' \"Instant Message Notification\" sound (at most once every 4 seconds when messages arrive back to back)."))}
    <div class="dim" style="font-size:12px;letter-spacing:.12em;text-transform:uppercase;margin:4px 0 8px">${tx("While playing")}</div>
    <div class="upd-mode ig-mode">
      ${igOpt('show', tx("Show"), tx("Like Steam: the card shows at the bottom right for 5 s. Messages from the same person are merged into one card."))}
      ${igOpt('quiet', tx("Show quietly"), tx("The card shows but no sound plays."))}
      ${igOpt('later', tx("After the game"), tx("Nothing appears during the game; when you close it, everything is summed up in one card."))}
    </div>
    <p class="note" style="margin:-4px 0 12px">${tx("If you click a card while in a full-screen game, SaveHarbor doesn't jump in front (so your game isn't minimized); that chat will be open the next time you open SaveHarbor.")}</p>
    <button class="btn small ghost" data-act="testNotify" style="margin:2px 0 14px">${tx("Test notification")}</button><br>
    ${cfg}</div>`;
}
ACT.inGameMode = async (d) => {
  if (await act(() => api('/api/social/settings', { inGame: d.m }))) {
    if (S.soc) S.soc.inGame = d.m;
    document.querySelectorAll('[data-act="inGameMode"]').forEach((b) => b.classList.toggle('on', b.dataset.m === d.m));
  }
};
ACT.testNotify = async () => {
  await act(() => api('/api/social/test-notify', {}), tx("A notification card will appear within 4 seconds; switch to another window to see it."));
};
ACT.saveFirebase = async () => {
  await act(() => api('/api/social/settings', { apiKey: $('#fbKey').value, databaseUrl: $('#fbUrl').value }), tx("Saved, connecting…"));
  await loadSocial();
};
