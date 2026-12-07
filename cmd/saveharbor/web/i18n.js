/*
 * SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
 * https://github.com/mehmetonurlu/saveharbor
 * SPDX-License-Identifier: GPL-3.0-only
 * Licensed under the GNU GPL v3 with additional terms (attribution to Mehmet Onurlu
 * and SaveHarbor; no use of the SaveHarbor name or logo). See LICENSE and ADDITIONAL-TERMS.md.
 */
'use strict';
/* SaveHarbor UI languages. English is the source language; i18n-tr.js holds the Turkish texts.
   The language comes from the page address (?lang=tr), which the app builds from Settings. */
const LANG = new URLSearchParams(location.search).get('lang') === 'tr' ? 'tr' : 'en';
const LOC = LANG === 'tr' ? 'tr-TR' : 'en-US';
document.documentElement.lang = LANG;

// tx('{0} games', n): translated text with {0}, {1}… filled in.
function tx(s, ...a) {
  let r = LANG === 'tr' && typeof SH_TR !== 'undefined' && SH_TR[s] !== undefined ? SH_TR[s] : s;
  if (r === s && s.includes('§')) r = s.slice(s.indexOf('§') + 1); // "context§Text" keys
  if (a.length) r = r.replace(/\{(\d+)\}/g, (m, i) => (a[+i] !== undefined ? a[+i] : m));
  return r;
}
// txn(n, '{0} game', '{0} games'): English singular/plural; Turkish has one form.
const txn = (n, one, many) => tx(n === 1 ? one : many, n);

// Static texts in index.html: data-l (text), data-lt (title), data-lp (placeholder).
function i18nDom(root = document) {
  root.querySelectorAll('[data-l]').forEach((el) => { el.textContent = tx(el.textContent.trim()); });
  root.querySelectorAll('[data-lt]').forEach((el) => { el.title = tx(el.title); });
  root.querySelectorAll('[data-lp]').forEach((el) => { el.placeholder = tx(el.placeholder); });
}

// Reloads the window in another language (the setting is saved first by the caller).
function reloadInLanguage(l) {
  const u = new URL(location.href);
  u.searchParams.set('lang', l);
  location.replace(u.toString());
}
