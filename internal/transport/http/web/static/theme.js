(function () {
  var root = document.documentElement;
  if (root.getAttribute("data-theme")) return;
  var m = document.cookie.match(/(?:^|;\s*)theme=([a-z]+)/);
  if (m) root.setAttribute("data-theme", m[1]);
})();