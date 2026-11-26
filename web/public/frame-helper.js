(function () {
  'use strict';

  var root = document.documentElement;
  var frameId = root.getAttribute('data-smail-frame-id') || '';
  var smartDark = root.getAttribute('data-smail-dark') === '1';
  var lastHeight = 0;
  var consecutiveGrowth = 0;
  var lastGrowthRatio = null;
  var growthLocked = false;
  var rafId = 0;

  function parseRgba(str) {
    if (!str || str === 'transparent') return null;
    var m = str.match(/rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)(?:\s*,\s*([\d.]+))?\s*\)/i);
    if (!m) return null;
    var r = Number(m[1]);
    var g = Number(m[2]);
    var b = Number(m[3]);
    var a = m[4] !== undefined ? Number(m[4]) : 1;
    if (!isFinite(r) || !isFinite(g) || !isFinite(b) || !isFinite(a)) return null;
    return { r: r, g: g, b: b, a: a };
  }

  function colorMetrics(c) {
    var lum = (0.299 * c.r + 0.587 * c.g + 0.114 * c.b) / 255;
    var max = Math.max(c.r, c.g, c.b) / 255;
    var min = Math.min(c.r, c.g, c.b) / 255;
    var sat = max === 0 ? 0 : (max - min) / max;
    return { lum: lum, sat: sat };
  }

  function applySmartDark() {
    if (!smartDark || !document.body) return;
    root.style.colorScheme = 'dark';
    root.style.setProperty('background-color', '#151A23', 'important');
    document.body.style.setProperty('background-color', '#151A23', 'important');
    document.body.style.setProperty('color', '#E2E8F0', 'important');

    var skipTags = { IMG: 1, SVG: 1, PICTURE: 1, VIDEO: 1, CANVAS: 1, IFRAME: 1, SCRIPT: 1, STYLE: 1 };
    var nodes = document.body.querySelectorAll('*');

    for (var i = 0; i < nodes.length; i += 1) {
      var el = nodes[i];
      if (!el || skipTags[el.tagName] || (el.closest && el.closest('svg'))) continue;

      var cs = window.getComputedStyle(el);
      if (!cs) continue;

      var hasBgImg = cs.backgroundImage && cs.backgroundImage !== 'none';
      if (hasBgImg) continue;

      var bg = parseRgba(cs.backgroundColor);
      var isBrandBlock = false;
      if (bg && bg.a > 0.05) {
        var bgm = colorMetrics(bg);
        if (bgm.sat >= 0.35 && bgm.lum >= 0.18 && bgm.lum <= 0.72) {
          isBrandBlock = true;
          el.setAttribute('data-smail-brand', '1');
        } else if (bgm.lum > 0.6) {
          var targetBg =
            el.tagName === 'TABLE' ||
            el.tagName === 'TD' ||
            el.tagName === 'TH' ||
            el.tagName === 'PRE' ||
            el.tagName === 'BLOCKQUOTE'
              ? '#1C2330'
              : '#151A23';
          el.style.setProperty('background-color', targetBg, 'important');
        }
      }

      var insideBrand = isBrandBlock || Boolean(el.closest && el.closest('[data-smail-brand="1"]'));
      if (!insideBrand) {
        var fg = parseRgba(cs.color);
        if (fg && fg.a > 0.05) {
          var fgm = colorMetrics(fg);
          if (fgm.lum < 0.4) {
            if (el.tagName === 'A') {
              el.style.setProperty('color', '#60A5FA', 'important');
            } else {
              el.style.setProperty('color', '#E2E8F0', 'important');
            }
          }
        }
      }

      var border = parseRgba(cs.borderTopColor);
      if (border && border.a > 0.05) {
        var bm = colorMetrics(border);
        if (bm.lum > 0.6 && bm.sat < 0.3) {
          el.style.setProperty('border-color', '#2A3345', 'important');
        }
      }
    }
  }

  function setupQuoteFolding() {
    if (!document.body) return;
    var candidates = document.body.querySelectorAll('.gmail_quote, blockquote[type="cite"], #divRplyFwdMsg');
    for (var i = 0; i < candidates.length; i += 1) {
      var target = candidates[i];
      if (!target || !target.parentNode) continue;
      if (target.closest && target.closest('.smail-quote-body')) continue;

      var wrap = document.createElement('div');
      wrap.className = 'smail-quote-wrap';

      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'smail-quote-toggle';
      btn.textContent = '…';
      btn.setAttribute('aria-expanded', 'false');
      btn.setAttribute('aria-label', '展开或收起引用内容');

      var body = document.createElement('div');
      body.className = 'smail-quote-body';
      body.style.display = 'none';

      var parent = target.parentNode;
      parent.insertBefore(wrap, target);

      if (target.id === 'divRplyFwdMsg') {
        var curr = target;
        while (curr) {
          var next = curr.nextSibling;
          body.appendChild(curr);
          curr = next;
        }
      } else {
        body.appendChild(target);
      }

      wrap.appendChild(btn);
      wrap.appendChild(body);

      (function (toggleBtn, quoteBox) {
        toggleBtn.addEventListener('click', function () {
          var expanded = toggleBtn.getAttribute('aria-expanded') === 'true';
          toggleBtn.setAttribute('aria-expanded', expanded ? 'false' : 'true');
          quoteBox.style.display = expanded ? 'none' : 'block';
          scheduleReport();
        });
      })(btn, body);
    }
  }

  function measureHeight() {
    if (!document.body) return 80;
    var docScroll = root.scrollHeight || 0;
    var bodyScroll = document.body.scrollHeight || 0;
    var bodyRect = Math.ceil(document.body.getBoundingClientRect().height || 0);
    var maxH = Math.max(docScroll, bodyScroll, bodyRect);

    var scrollY = window.scrollY || root.scrollTop || 0;
    var nodes = document.body.querySelectorAll('*');
    for (var i = 0; i < nodes.length; i += 1) {
      var el = nodes[i];
      if (!el || el.scrollHeight <= el.clientHeight) continue;
      var cs = window.getComputedStyle(el);
      if (!cs) continue;
      var ov = cs.overflow || '';
      var ovY = cs.overflowY || '';
      if ((ov && ov !== 'visible') || (ovY && ovY !== 'visible')) {
        var rect = el.getBoundingClientRect();
        var bottom = rect.top + scrollY + el.scrollHeight;
        if (bottom > maxH) {
          maxH = bottom;
        }
      }
    }

    return Math.min(Math.max(Math.ceil(maxH), 80), 40000);
  }

  function reportHeightNow() {
    if (!frameId || !window.parent || window.parent === window) return;
    var h = measureHeight();
    if (growthLocked && h > lastHeight) return;
    if (h === lastHeight) return;

    if (lastHeight > 0 && h > lastHeight) {
      var ratio = (h - lastHeight) / lastHeight;
      if (lastGrowthRatio !== null && Math.abs(ratio - lastGrowthRatio) <= 0.05) {
        consecutiveGrowth += 1;
      } else {
        consecutiveGrowth = 1;
      }
      lastGrowthRatio = ratio;
      if (consecutiveGrowth >= 5) {
        growthLocked = true;
        return;
      }
    } else {
      consecutiveGrowth = 0;
      lastGrowthRatio = null;
      if (h < lastHeight) {
        growthLocked = false;
      }
    }

    lastHeight = h;
    try {
      window.parent.postMessage({ type: 'smail-frame-height', id: frameId, height: h }, '*');
    } catch {
      // ignore
    }
  }

  function scheduleReport() {
    if (typeof window.requestAnimationFrame === 'function') {
      if (rafId) return;
      rafId = window.requestAnimationFrame(function () {
        rafId = 0;
        reportHeightNow();
      });
    } else {
      reportHeightNow();
    }
  }

  function init() {
    setupQuoteFolding();
    applySmartDark();
    reportHeightNow();

    if (typeof ResizeObserver !== 'undefined') {
      var ro = new ResizeObserver(function () {
        scheduleReport();
      });
      ro.observe(root);
      if (document.body) ro.observe(document.body);
    }

    var imgs = document.querySelectorAll('img');
    for (var i = 0; i < imgs.length; i += 1) {
      if (!imgs[i].complete) {
        imgs[i].addEventListener('load', scheduleReport);
        imgs[i].addEventListener('error', scheduleReport);
      }
    }

    window.addEventListener('load', function () {
      applySmartDark();
      scheduleReport();
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
