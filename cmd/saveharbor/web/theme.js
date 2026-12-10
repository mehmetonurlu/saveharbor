/*
 * SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
 * https://github.com/mehmetonurlu/saveharbor
 * SPDX-License-Identifier: GPL-3.0-only
 * Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
 * and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
 */
'use strict';
/* 0.9.6: Themes, colors and motion.
   - "classic": the red-and-black CDPR-style interface (app.css).
   - "harbor": navy and teal, rounded, animated (theme-harbor.css, only active under html[data-theme="harbor"]).
   Each theme keeps its own colors (accent, secondary, background): a preset or picked by hand.
   This file runs in <head> before the page paints, so the window opens in the right theme and colors.
   The theme is a skin over the same screens: no feature depends on it. */

const SHTheme = (() => {
  const THEMES = ['classic', 'harbor'];
  const DEF = {
    classic: { accent: '#e4202a', second: '#3fd8e6', bg: '#09090b' },
    harbor: { accent: '#2dd4bf', second: '#38bdf8', bg: '#0c1223' },
  };
  // Presets: [key, English name (translated with tx), accent, secondary, background]
  const PRESETS = {
    classic: [
      ['red', 'Crimson', '#e4202a', '#3fd8e6', '#09090b'],
      ['ember', 'Ember', '#ff6a13', '#3fd8e6', '#0a0908'],
      ['neon', 'Neon yellow', '#f3e33c', '#3fd8e6', '#0a0a08'],
      ['toxic', 'Toxic green', '#39d353', '#f3e33c', '#080a09'],
      ['violet', 'Violet', '#a855f7', '#3fd8e6', '#0a090d'],
      ['ice', 'Ice blue', '#3b82f6', '#f3e33c', '#08090c'],
    ],
    harbor: [
      ['lagoon', 'Lagoon', '#2dd4bf', '#38bdf8', '#0c1223'],
      ['ocean', 'Deep ocean', '#3b82f6', '#22d3ee', '#0a1020'],
      ['lavender', 'Lavender', '#a78bfa', '#f0abfc', '#110f24'],
      ['coral', 'Coral reef', '#fb7185', '#fbbf24', '#150f1d'],
      ['emerald', 'Emerald', '#34d399', '#a3e635', '#08150f'],
      ['sand', 'Sandbar', '#f5b971', '#fde68a', '#15120d'],
    ],
  };
  // Background family: lightness (HSL %) of each surface relative to the background, per theme.
  const FAMILY = {
    classic: { bg2: 2.6, panel: 4.7, panel2: 7.5, line: 11.6, line2: 17.7, railTop: 1.8, bgDeep: -0.4, bgMid: 1.4, dialog: 3.9, phTop: 6.1, lineHover: 16.5, shade: -1.9 },
    harbor: { bg2: 1.8, panel: 3.0, panel2: 5.5, line: 8.8, line2: 15.5, railTop: -1.9, bgDeep: -3.1, bgMid: -1.0, dialog: 3.2, phTop: 4.0, lineHover: 12.0, shade: -5.0 },
  };
  const VARS = ['--red', '--red2', '--redDim', '--accRGB', '--accDeep', '--accDeeper', '--onAcc', '--cyan', '--secRGB', '--secDeep', '--secDeep2', '--secBtn', '--secBtn2',
    '--bg', '--bgRGB', '--bg2', '--bg2RGB', '--panel', '--panelRGB', '--panel2', '--line', '--line2', '--railTop', '--bgDeep', '--bgMid', '--bgMidRGB', '--dialog', '--phTop', '--lineHover', '--shadeRGB'];

  // ---- color math
  const hexRGB = (h) => { const n = parseInt(String(h).slice(1), 16); return [(n >> 16) & 255, (n >> 8) & 255, n & 255]; };
  const rgbHex = (c) => '#' + c.map((x) => Math.max(0, Math.min(255, Math.round(x))).toString(16).padStart(2, '0')).join('');
  const mix = (a, b, t) => { const x = hexRGB(a), y = hexRGB(b); return rgbHex(x.map((v, i) => v + (y[i] - v) * t)); };
  const rgbStr = (h) => hexRGB(h).join(',');
  const okHex = (h) => /^#[0-9a-f]{6}$/i.test(h || '');
  function toHSL(h) {
    let [r, g, b] = hexRGB(h).map((v) => v / 255);
    const mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2;
    let hh = 0, s = 0;
    if (mx !== mn) {
      const d = mx - mn;
      s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn);
      hh = mx === r ? (g - b) / d + (g < b ? 6 : 0) : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
      hh /= 6;
    }
    return [hh, s, l * 100];
  }
  function fromHSL(hh, s, l) {
    l = Math.max(0, Math.min(100, l)) / 100;
    if (!s) return rgbHex([l * 255, l * 255, l * 255]);
    const q = l < 0.5 ? l * (1 + s) : l + s - l * s, p = 2 * l - q;
    const f = (t) => { t = (t + 1) % 1; return t < 1 / 6 ? p + (q - p) * 6 * t : t < 1 / 2 ? q : t < 2 / 3 ? p + (q - p) * (2 / 3 - t) * 6 : p; };
    return rgbHex([f(hh + 1 / 3) * 255, f(hh) * 255, f(hh - 1 / 3) * 255]);
  }
  const lum = (h) => { const c = hexRGB(h).map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
  // The interface is dark: backgrounds are kept between 2% and 16% lightness.
  function darkBg(h) {
    const [hh, s, l] = toHSL(h);
    return l > 16 || l < 2 ? fromHSL(hh, s, Math.max(2, Math.min(16, l))) : h;
  }

  // ---- state
  const store = { get(k) { try { return localStorage.getItem('sh.' + k); } catch (_) { return null; } }, set(k, v) { try { localStorage.setItem('sh.' + k, v); } catch (_) { /* none */ } } };
  const norm = (t) => (t === 'harbor' ? 'harbor' : 'classic');
  let cur = norm(new URLSearchParams(location.search).get('theme') || store.get('theme'));
  let pals = {}; // theme -> {preset, accent, second, bg}
  try { pals = JSON.parse(store.get('palettes') || '{}') || {}; } catch (_) { pals = {}; }
  let busy = false;
  let pending = false; // colors changed here and not saved yet: don't take older ones from the app

  function palette(t = cur) {
    const p = Object.assign({}, pals[t] || {}), d = DEF[t];
    ['accent', 'second', 'bg'].forEach((k) => { if (!okHex(p[k])) p[k] = d[k]; });
    return p;
  }
  const custom = (t = cur) => { const p = palette(t), d = DEF[t]; return p.accent !== d.accent || p.second !== d.second || p.bg !== d.bg; };

  // CSS variables for a palette. Only what differs from the theme's own colors is written, so an untouched
  // theme looks exactly as designed.
  function varsFor(t, p) {
    const d = DEF[t], v = {};
    const acc = p.accent, sec = p.second, bg = darkBg(p.bg);
    if (acc !== d.accent || bg !== d.bg) {
      v['--red'] = acc; v['--red2'] = mix(acc, '#ffffff', t === 'harbor' ? 0.16 : 0.15);
      v['--redDim'] = mix(acc, bg, 0.62); v['--accRGB'] = rgbStr(acc);
      v['--accDeep'] = mix(acc, bg, 0.85); v['--accDeeper'] = mix(acc, bg, 0.92);
      v['--onAcc'] = lum(acc) > 0.42 ? '#07131d' : '#ffffff';
    }
    if (sec !== d.second || bg !== d.bg) {
      v['--cyan'] = sec; v['--secRGB'] = rgbStr(sec);
      v['--secDeep'] = mix(sec, bg, 0.82); v['--secDeep2'] = mix(sec, bg, 0.73);
      v['--secBtn'] = mix(sec, '#000000', 0.45); v['--secBtn2'] = mix(sec, '#000000', 0.3);
    }
    if (bg !== d.bg) {
      const [hh, s, l] = toHSL(bg);
      const at = (dl) => fromHSL(hh, s, l + dl);
      v['--bg'] = bg; v['--bgRGB'] = rgbStr(bg);
      Object.entries(FAMILY[t]).forEach(([k, dl]) => {
        const c = at(dl);
        if (k === 'shade') v['--shadeRGB'] = rgbStr(c);
        else { v['--' + k] = c; if (['bg2', 'panel', 'bgMid'].includes(k)) v['--' + k + 'RGB'] = rgbStr(c); }
      });
    }
    return v;
  }

  function paint(t = cur) {
    const root = document.documentElement;
    root.dataset.theme = t;
    // Keep the address in step, so a reload (e.g. after changing the language) opens in this theme.
    try { const u = new URL(location.href); if (u.searchParams.get('theme') !== t) { u.searchParams.set('theme', t); history.replaceState(history.state, '', u.toString()); } } catch (_) { /* none */ }
    const v = varsFor(t, palette(t));
    VARS.forEach((k) => { if (v[k] === undefined) root.style.removeProperty(k); });
    Object.entries(v).forEach(([k, x]) => root.style.setProperty(k, x));
  }
  paint();

  // Settings from the app (loadState): adopt them unless a switch is animating.
  function sync(settings) {
    if (!settings || busy || pending) return;
    const next = {};
    THEMES.forEach((t) => { if (settings.palettes && settings.palettes[t]) next[t] = settings.palettes[t]; });
    const t = norm(settings.theme);
    const changed = t !== cur || JSON.stringify(next) !== JSON.stringify(pals);
    pals = next; cur = t;
    store.set('theme', t); store.set('palettes', JSON.stringify(pals));
    if (changed) paint();
  }

  const reduced = () => { try { return matchMedia('(prefers-reduced-motion: reduce)').matches; } catch (_) { return false; } };

  // ---- switching theme: a short curtain in the new theme's colors with its logo, then the new interface.
  function curtainHTML(t) {
    return t === 'harbor'
      ? `<div class="tc-in"><img src="icon-harbor.png" alt=""><div class="tc-word h">Save<b>Harbor</b></div></div>`
      : `<div class="tc-in"><img src="icon.png" alt=""><div class="tc-word c"><b>SAVE</b>HARBOR</div></div>`;
  }
  async function switchTo(t, onDone) {
    t = norm(t);
    if (t === cur || busy) return;
    const prev = cur;
    const save = api('/api/settings', { theme: t }).then(() => true, (e) => { toast(e.message, 'error'); return false; });
    if (reduced()) {
      if (!(await save)) return;
      cur = t; store.set('theme', t); if (S.settings) S.settings.theme = t; paint(); if (onDone) onDone(); return;
    }
    busy = true;
    const c = document.createElement('div');
    c.id = 'themeCurtain';
    c.className = 'to-' + t;
    c.style.background = darkBg(palette(t).bg);
    c.innerHTML = curtainHTML(t);
    document.body.appendChild(c);
    const wait = (ms) => new Promise((r) => setTimeout(r, ms));
    requestAnimationFrame(() => c.classList.add('on'));
    await wait(360);
    const ok = await save;
    if (ok) { cur = t; store.set('theme', t); if (S.settings) S.settings.theme = t; paint(); if (onDone) onDone(); }
    c.classList.add('hold');
    await wait(ok ? 520 : 120);
    c.classList.remove('on'); c.classList.add('off');
    await wait(480);
    c.remove();
    busy = false;
    if (ok) {
      SHMotion.entered('enter');
      toast(t === 'harbor' ? tx("Harbor theme is on. The desktop icon is changing too.") : tx("Classic theme is on. The desktop icon is back to the classic one."), 'success');
    } else cur = prev;
  }

  // ---- colors
  let saveTimer = 0;
  function setPalette(p, persist = true) {
    const t = cur;
    const clean = {};
    if (okHex(p.bg)) p.bg = darkBg(p.bg.toLowerCase()); // saved as shown: the app's title bar and cards use it too
    ['accent', 'second', 'bg'].forEach((k) => { if (okHex(p[k]) && p[k].toLowerCase() !== DEF[t][k]) clean[k] = p[k].toLowerCase(); });
    if (p.preset && Object.keys(clean).length) clean.preset = p.preset;
    if (Object.keys(clean).length) pals[t] = clean; else delete pals[t];
    store.set('palettes', JSON.stringify(pals));
    paint();
    pending = true;
    if (!persist) return;
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      api('/api/settings', { palette: Object.assign({ theme: t }, pals[t] || {}) })
        .then(() => { if (S.settings) { S.settings.palettes = Object.assign({}, S.settings.palettes || {}); if (pals[t]) S.settings.palettes[t] = pals[t]; else delete S.settings.palettes[t]; } })
        .catch((e) => toast(e.message, 'error'))
        .finally(() => { pending = false; });
    }, 250);
  }

  // Settings → Appearance panel.
  function panelHTML() {
    const p = palette(), presets = PRESETS[cur];
    const active = custom() ? (p.preset || '') : presets[0][0];
    const card = (t, name, sub) => `<button class="th-card ${cur === t ? 'on' : ''}" data-act="themePick" data-t="${t}" aria-pressed="${cur === t}">
        <span class="th-prev th-prev-${t}"><i class="a"></i><i class="b"></i><i class="c"></i><i class="d"></i><i class="e"></i></span>
        <span class="th-txt"><b>${name}</b><span>${sub}</span></span></button>`;
    const sw = presets.map(([k, n, a, s, b]) => `<button class="th-sw ${active === k ? 'on' : ''}" data-act="themePreset" data-k="${k}" title="${tx(n)}">
        <span class="th-dots" style="background:${b}"><i style="background:${a}"></i><i style="background:${s}"></i></span><span class="th-n">${tx(n)}</span></button>`).join('');
    const pick = (k, label) => `<label class="th-pick"><input type="color" data-k="${k}" value="${p[k]}"><span class="th-chip" style="background:${p[k]}"></span><span><b>${label}</b><small class="mono">${p[k].toUpperCase()}</small></span></label>`;
    return `<h3>${tx("Appearance")}</h3>
      <div class="th-cards">${card('classic', tx("Classic"), tx("Red and black, sharp corners"))}${card('harbor', tx("Harbor"), tx("Navy and teal, smooth motion"))}</div>
      <p class="note" style="margin:10px 0 16px">${tx("Switching the theme also changes SaveHarbor's icon on your desktop, Start menu and taskbar. Nothing else changes: every feature works the same in both.")}</p>
      <div class="th-sec">${tx("Colors of this theme")}</div>
      <div class="th-sws">${sw}</div>
      <div class="th-picks">${pick('accent', tx("Accent"))}${pick('second', tx("Secondary"))}${pick('bg', tx("Background"))}</div>
      <div class="th-foot"><span class="note" style="margin:0">${tx("Backgrounds stay dark so text is easy to read.")}</span>
        <button class="btn outline small" data-act="themeReset" ${custom() ? '' : 'disabled'}>${tx("Default colors")}</button></div>`;
  }
  function refreshPanel() { const el = document.getElementById('themePanel'); if (el) el.innerHTML = panelHTML(); }

  // Color inputs: live preview while dragging, saved when the picker closes.
  document.addEventListener('input', (e) => {
    const el = e.target;
    if (!el.matches || !el.matches('#themePanel input[type=color]')) return;
    const p = palette(); p[el.dataset.k] = el.value; delete p.preset;
    setPalette(p, false);
    const chip = el.parentElement.querySelector('.th-chip'); if (chip) chip.style.background = el.value;
    const sm = el.parentElement.querySelector('small'); if (sm) sm.textContent = el.value.toUpperCase();
  });
  document.addEventListener('change', (e) => {
    const el = e.target;
    if (!el.matches || !el.matches('#themePanel input[type=color]')) return;
    const p = palette(); p[el.dataset.k] = el.value; delete p.preset;
    setPalette(p); refreshPanel();
  });

  return {
    get current() { return cur; }, get busy() { return busy; }, sync, switchTo, panelHTML, refreshPanel, reduced, palette,
    preset(k) { const x = PRESETS[cur].find((r) => r[0] === k); if (x) { setPalette({ preset: k, accent: x[2], second: x[3], bg: x[4] }); refreshPanel(); } },
    reset() { setPalette({}); refreshPanel(); },
  };
})();

/* Motion for the Harbor theme. Classic keeps its own small effects. Everything here only adds classes and
   positions decorative elements; nothing waits on an animation. */
const SHMotion = (() => {
  const on = () => SHTheme.current === 'harbor' && !SHTheme.reduced();
  let timer = 0, t0 = 0, watching = false;
  // If the page is drawn again while it's still sliding in (data arrived), the new content just appears:
  // restarting the animation would flash. Redraws in the first moments are invisible, so they still animate.
  function watch(v) {
    if (watching || typeof MutationObserver === 'undefined') return;
    watching = true;
    new MutationObserver(() => {
      if ((v.classList.contains('sh-enter') || v.classList.contains('sh-swap')) && performance.now() - t0 > 90) v.classList.remove('sh-enter', 'sh-swap');
    }).observe(v, { childList: true });
  }
  // kind: 'enter' (another section) or 'swap' (same section: another tab, chat or game)
  function entered(kind) {
    const v = document.getElementById('view');
    if (!v || !on()) return;
    watch(v);
    v.classList.remove('sh-enter', 'sh-swap');
    void v.offsetWidth;
    v.classList.add(kind === 'swap' ? 'sh-swap' : 'sh-enter');
    t0 = performance.now();
    clearTimeout(timer);
    timer = setTimeout(() => v.classList.remove('sh-enter', 'sh-swap'), 1100);
  }
  const section = (h) => (h || '#/library').slice(2).split('/')[0] || 'library';
  const gameOf = (h) => { const p = (h || '').slice(2).split('/'); return p[0] === 'game' ? p[1] : ''; };
  function nav(prev, next) {
    const same = section(prev) === section(next) && (section(next) !== 'game' || gameOf(prev) === gameOf(next));
    entered(same ? 'swap' : 'enter');
  }
  // The highlight behind the active rail button glides to the new one.
  function rail() {
    const pill = document.querySelector('.rail-pill');
    if (!pill) return;
    const b = document.querySelector('.rail-btn.on');
    if (!b) { pill.style.opacity = '0'; return; }
    if (!pill.dataset.placed) { pill.style.transition = 'none'; requestAnimationFrame(() => requestAnimationFrame(() => { pill.style.transition = ''; })); pill.dataset.placed = '1'; }
    pill.style.opacity = '1';
    pill.style.transform = `translateY(${b.offsetTop}px)`;
    pill.style.height = b.offsetHeight + 'px';
  }
  // Tab underline glides from the previous tab instead of jumping.
  const last = {};
  function ink() {
    document.querySelectorAll('.tabs').forEach((tabs) => {
      const t = tabs.querySelector('.tab.on');
      let i = tabs.querySelector(':scope > .tab-ink');
      if (!t) { if (i) i.remove(); return; }
      if (!i) { i = document.createElement('i'); i.className = 'tab-ink'; tabs.appendChild(i); }
      const key = tabs.classList.contains('fr-tabs') ? 'fr' : 'game';
      const to = { x: t.offsetLeft, w: t.offsetWidth, id: t.textContent };
      const from = last[key];
      if (on() && from && from.id !== to.id && tabs.dataset.inked !== '1') {
        i.style.transition = 'none';
        i.style.transform = `translateX(${from.x}px)`; i.style.width = from.w + 'px';
        void i.offsetWidth;
        i.style.transition = '';
      }
      i.style.transform = `translateX(${to.x}px)`; i.style.width = to.w + 'px';
      tabs.dataset.inked = '1';
      last[key] = to;
    });
  }
  function after() { rail(); ink(); }
  // A closing dialog fades out as a copy, while the real one is already gone (nothing waits for it).
  function ghost(m) {
    if (!on() || !m || !m.firstElementChild) return;
    const g = document.createElement('div');
    g.className = 'modal-ghost';
    g.appendChild(m.firstElementChild.cloneNode(true));
    document.body.appendChild(g);
    setTimeout(() => g.remove(), 260);
  }
  window.addEventListener('resize', () => rail());
  return { on, entered, nav, after, rail, ghost };
})();
