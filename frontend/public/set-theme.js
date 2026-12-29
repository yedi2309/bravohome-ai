/*
 * Aplica el tema guardado antes de montar la SPA (sin FOUC). Se carga como
 * <script> bloqueante en <head> y no puede importar módulos: las listas se
 * mantienen sincronizadas con domain/themes.ts por tests/themes.spec.ts.
 */
(function () {
  var THEMES = ['bravohome', 'glassdark', 'light', 'dark', 'cupcake', 'bumblebee', 'emerald', 'corporate',
    'synthwave', 'retro', 'cyberpunk', 'valentine', 'halloween', 'garden', 'forest', 'aqua', 'lofi', 'pastel',
    'fantasy', 'wireframe', 'black', 'luxury', 'dracula', 'cmyk', 'autumn', 'business', 'acid', 'lemonade',
    'night', 'coffee', 'winter'];
  var DARK = ['glassdark', 'dark', 'synthwave', 'halloween', 'forest', 'aqua', 'black', 'luxury', 'dracula',
    'business', 'night', 'coffee'];
  var DEFAULT_THEME = 'glassdark';
  var theme = DEFAULT_THEME;
  try {
    var raw = window.localStorage.getItem('bravohome/preferences/location');
    var saved = raw ? JSON.parse(raw).theme : null;
    if (THEMES.indexOf(saved) >= 0) theme = saved;
  }
  catch (e) { /* almacenamiento bloqueado o valor corrupto */ }
  var root = document.documentElement;
  var dark = DARK.indexOf(theme) >= 0;
  root.setAttribute('data-theme', theme);
  root.classList.toggle('dark', dark);
  root.style.colorScheme = dark ? 'dark' : 'light';
})();
