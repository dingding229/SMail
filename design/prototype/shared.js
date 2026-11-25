/* ==========================================================================
   SMail Prototype Shared Script
   轻量原生 JS：主题切换（支持 ?theme=dark|light）、抽屉菜单、Toast 提示
   ========================================================================== */
(function () {
  var STORAGE_KEY = 'smail-prototype-theme';

  function getPreferredTheme() {
    var params = new URLSearchParams(window.location.search);
    var urlTheme = params.get('theme');
    if (urlTheme === 'dark' || urlTheme === 'light') {
      return urlTheme;
    }
    try {
      var saved = localStorage.getItem(STORAGE_KEY);
      if (saved === 'dark' || saved === 'light') {
        return saved;
      }
    } catch (e) {
      // ignore storage errors on restricted file:// contexts
    }
    if (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) {
      return 'dark';
    }
    return 'light';
  }

  function applyTheme(theme, persist) {
    document.documentElement.setAttribute('data-theme', theme);
    if (persist) {
      try {
        localStorage.setItem(STORAGE_KEY, theme);
      } catch (e) {
        // ignore
      }
    }
    var btns = document.querySelectorAll('[data-theme-toggle]');
    btns.forEach(function (btn) {
      var isDark = theme === 'dark';
      btn.setAttribute('aria-pressed', String(isDark));
      btn.setAttribute('title', isDark ? '切换为亮色模式' : '切换为暗色模式');
      var label = btn.querySelector('[data-theme-label]');
      if (label) {
        label.textContent = isDark ? '亮色' : '暗色';
      }
      var sun = btn.querySelector('[data-icon-sun]');
      var moon = btn.querySelector('[data-icon-moon]');
      if (sun && moon) {
        sun.style.display = isDark ? 'block' : 'none';
        moon.style.display = isDark ? 'none' : 'block';
      }
    });
  }

  window.SMailTheme = {
    get: function () {
      return document.documentElement.getAttribute('data-theme') || 'light';
    },
    set: function (theme) {
      applyTheme(theme, true);
    },
    toggle: function () {
      var next = this.get() === 'dark' ? 'light' : 'dark';
      applyTheme(next, true);
    }
  };

  window.showToast = function (message, actionText) {
    var container = document.getElementById('toast-container');
    if (!container) {
      container = document.createElement('div');
      container.id = 'toast-container';
      container.className = 'toast-container';
      document.body.appendChild(container);
    }
    var toast = document.createElement('div');
    toast.className = 'toast';
    var span = document.createElement('span');
    span.style.flex = '1';
    span.textContent = message;
    toast.appendChild(span);
    if (actionText) {
      var act = document.createElement('button');
      act.type = 'button';
      act.className = 'btn btn-sm btn-ghost';
      act.style.color = 'var(--color-brand-text)';
      act.textContent = actionText;
      act.addEventListener('click', function () {
        toast.remove();
      });
      toast.appendChild(act);
    }
    container.appendChild(toast);
    setTimeout(function () {
      toast.remove();
    }, 3200);
  };

  // 立即应用主题避免闪烁
  applyTheme(getPreferredTheme(), false);

  document.addEventListener('DOMContentLoaded', function () {
    applyTheme(getPreferredTheme(), false);

    document.querySelectorAll('[data-theme-toggle]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        window.SMailTheme.toggle();
      });
    });

    var drawer = document.querySelector('[data-drawer]');
    var backdrop = document.querySelector('[data-drawer-backdrop]');
    function setDrawer(open) {
      if (!drawer || !backdrop) return;
      drawer.classList.toggle('is-open', open);
      backdrop.classList.toggle('is-open', open);
    }

    document.querySelectorAll('[data-drawer-open]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        setDrawer(true);
      });
    });
    document.querySelectorAll('[data-drawer-close]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        setDrawer(false);
      });
    });
    if (backdrop) {
      backdrop.addEventListener('click', function () {
        setDrawer(false);
      });
    }

    // 弹出菜单（更多 ⋯）
    document.querySelectorAll('[data-menu-toggle]').forEach(function (btn) {
      btn.addEventListener('click', function (e) {
        e.stopPropagation();
        var id = btn.getAttribute('data-menu-toggle');
        var menu = document.getElementById(id);
        if (!menu) return;
        var willOpen = !menu.classList.contains('is-open');
        document.querySelectorAll('.dropdown-menu.is-open').forEach(function (m) {
          m.classList.remove('is-open');
        });
        menu.classList.toggle('is-open', willOpen);
      });
    });
    document.addEventListener('click', function () {
      document.querySelectorAll('.dropdown-menu.is-open').forEach(function (m) {
        m.classList.remove('is-open');
      });
    });
  });
})();
