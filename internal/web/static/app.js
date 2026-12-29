// Tell the program the window is still open; it exits when all windows close.
(function () {
  function beat() { fetch('/api/heartbeat', { method: 'POST' }).catch(function () {}); }
  beat();
  setInterval(beat, 5000);
})();

// Ask before destructive actions: <form data-confirm="...">
document.addEventListener('submit', function (e) {
  var msg = e.target.getAttribute('data-confirm');
  if (msg && !confirm(msg)) e.preventDefault();
});

// Filter a <select> by typed text: <input data-filter-select="id">
document.addEventListener('input', function (e) {
  var id = e.target.getAttribute('data-filter-select');
  if (!id) return;
  var sel = document.getElementById(id);
  var q = e.target.value.toLowerCase();
  var first = null;
  for (var i = 0; i < sel.options.length; i++) {
    var o = sel.options[i];
    if (!o.value) continue;
    var show = o.text.toLowerCase().indexOf(q) >= 0;
    o.hidden = !show;
    if (show && !first) first = o;
  }
  if (q && first && (sel.selectedOptions.length === 0 || sel.selectedOptions[0].hidden || !sel.value)) {
    sel.value = first.value;
    sel.dispatchEvent(new Event('change', { bubbles: true }));
  }
});

// Show/hide parts of a form depending on a radio: data-show-when="name=value"
function updateShowWhen() {
  document.querySelectorAll('[data-show-when]').forEach(function (el) {
    var parts = el.getAttribute('data-show-when').split('=');
    var checked = document.querySelector('input[name="' + parts[0] + '"]:checked');
    // a field with an error stays visible, also when the other choice is picked
    el.hidden = !(checked && checked.value === parts[1]) && !el.querySelector('.field-error');
  });
}
document.addEventListener('change', updateShowWhen);
document.addEventListener('DOMContentLoaded', updateShowWhen);
// after "Back" the browser restores the radios later and without "change"
window.addEventListener('pageshow', updateShowWhen);

// A form sent back with errors: tie each message to its field and put the focus
// in the first field which can be corrected, else on the message at the top.
// Only on page load: the fragments loaded while typing must not take the focus.
document.addEventListener('DOMContentLoaded', function () {
  var first = null;
  document.querySelectorAll('.field-error').forEach(function (err, i) {
    var name = err.getAttribute('data-field');
    var el = name ? document.querySelector('[name="' + name + '"]')
      : err.closest('.field').querySelector('input:not([type=hidden]), select, textarea');
    err.id = 'field-error-' + i;
    el.setAttribute('aria-invalid', 'true');
    el.setAttribute('aria-describedby', err.id);
    var details = el.closest('details');
    if (details) details.open = true;
    if (!first && !el.disabled) first = el;
  });
  var top = document.querySelector('.form-errors');
  if (top) (first || top).focus();
});

// Narrow window: the "Menu" button opens and closes the list of pages.
(function () {
  var btn = document.querySelector('.menu-toggle');
  if (!btn) return;
  var nav = btn.closest('nav');
  function set(open) {
    nav.classList.toggle('open', open);
    btn.setAttribute('aria-expanded', String(open));
  }
  btn.addEventListener('click', function () { set(!nav.classList.contains('open')); });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape' || !nav.classList.contains('open')) return;
    set(false);
    btn.focus();
  });
})();
