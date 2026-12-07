/*
 * SaveHarbor — Copyright (C) 2026 Mehmet Onurlu
 * https://github.com/mehmetonurlu/saveharbor
 * SPDX-License-Identifier: GPL-3.0-only
 * Website: language switch, screenshots in the chosen language, latest version number.
 */
(function () {
  var root = document.documentElement;

  function apply(lang) {
    root.setAttribute('data-lang', lang);
    // The privacy and terms pages hold both languages, so their lang attribute stays as written.
    if (!document.body.classList.contains('doc')) root.lang = lang;
    document.querySelectorAll('[data-set-lang]').forEach(function (b) {
      b.setAttribute('aria-pressed', String(b.getAttribute('data-set-lang') === lang));
    });
    document.querySelectorAll('img[data-img]').forEach(function (img) {
      var src = 'docs/img/' + img.getAttribute('data-img') + '-' + lang + '.webp';
      if (img.getAttribute('src') !== src) img.setAttribute('src', src);
    });
  }

  document.querySelectorAll('[data-set-lang]').forEach(function (b) {
    b.addEventListener('click', function () {
      var lang = b.getAttribute('data-set-lang');
      try { localStorage.setItem('sh-lang', lang); } catch (e) {}
      apply(lang);
    });
  });
  apply(root.getAttribute('data-lang') === 'tr' ? 'tr' : 'en');

  // Latest release number next to the download button.
  if (window.fetch && document.querySelector('.ver')) {
    fetch('https://api.github.com/repos/mehmetonurlu/saveharbor/releases/latest', { headers: { Accept: 'application/vnd.github+json' } })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (r) {
        if (!r || !/^v?\d+(\.\d+)*$/.test(r.tag_name || '')) return;
        var v = 'v' + r.tag_name.replace(/^v/, '');
        document.querySelectorAll('[data-l="en"] .ver').forEach(function (e) { e.textContent = 'Version ' + v; });
        document.querySelectorAll('[data-l="tr"] .ver').forEach(function (e) { e.textContent = 'Sürüm ' + v; });
      })
      .catch(function () {});
  }
})();
