// The house style for a landing page.
//
// Two behaviours, and both of them are opt-out rather than opt-in:
// the page remembers that the reader asked for reduced motion, and the
// copy button on a command line tells you it worked.
//
// Everything here respects prefers-reduced-motion. The standard bans
// motion that cannot be turned off.

(function () {
  'use strict';

  // The reveal rules are scoped to this class, so a page whose script did
  // not load shows everything. It goes on before the page paints.
  document.documentElement.classList.add('js');

  // The copy button. A command line that is hard to copy is a command line
  // nobody runs.
  function setUpCopyButtons() {
    var buttons = document.querySelectorAll('[data-copy]');
    Array.prototype.forEach.call(buttons, function (button) {
      button.addEventListener('click', function () {
        var text = button.getAttribute('data-copy');
        var done = function () {
          var label = button.textContent;
          button.textContent = button.getAttribute('data-copy-label') || 'Copied';
          button.setAttribute('aria-live', 'polite');
          window.setTimeout(function () {
            button.textContent = label;
          }, 1400);
        };

        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(text).then(done, function () {});
          return;
        }

        // A page served over plain HTTP has no clipboard API. The old way
        // still works.
        var area = document.createElement('textarea');
        area.value = text;
        area.setAttribute('readonly', '');
        area.style.position = 'absolute';
        area.style.left = '-9999px';
        document.body.appendChild(area);
        area.select();
        try {
          document.execCommand('copy');
          done();
        } catch (error) {
          // Nothing to do: the text is on screen either way.
        }
        document.body.removeChild(area);
      });
    });
  }

  // The platform-specific download button. A page that shows a Linux
  // button to a Windows reader is a page that has not been looked at.
  function setUpPlatformButtons() {
    var buttons = document.querySelectorAll('[data-os]');
    if (!buttons.length) {
      return;
    }

    var platform = 'unknown';
    var agent = navigator.userAgent.toLowerCase();
    if (agent.indexOf('win') !== -1) {
      platform = 'windows';
    } else if (agent.indexOf('mac') !== -1 || agent.indexOf('darwin') !== -1) {
      platform = 'macos';
    } else if (agent.indexOf('linux') !== -1 || agent.indexOf('x11') !== -1) {
      platform = 'linux';
    }

    Array.prototype.forEach.call(buttons, function (button) {
      var wanted = button.getAttribute('data-os');
      if (wanted === platform) {
        button.removeAttribute('hidden');
      } else {
        button.setAttribute('hidden', 'hidden');
      }
    });
  }

  // Sections that come in when they scroll into view. With reduced motion
  // they are simply there from the start.
  function setUpReveal() {
    var items = document.querySelectorAll('.reveal');
    if (!items.length) {
      return;
    }

    var reduced = window.matchMedia('(prefers-reduced-motion: reduce)');
    if (reduced.matches || !('IntersectionObserver' in window)) {
      Array.prototype.forEach.call(items, function (item) {
        item.classList.add('is-visible');
      });
      return;
    }

    var observer = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (entry.isIntersecting) {
          entry.target.classList.add('is-visible');
          observer.unobserve(entry.target);
        }
      });
    }, { rootMargin: '0px 0px -10% 0px' });

    Array.prototype.forEach.call(items, function (item) {
      observer.observe(item);
    });
  }

  function setUpLightbox() {
    var dialog = document.getElementById('paratrack-lightbox');
    if (!dialog) {
      dialog = document.createElement('dialog');
      dialog.id = 'paratrack-lightbox';
      dialog.className = 'lightbox';
      dialog.setAttribute('aria-label', 'Просмотр изображения');
      dialog.innerHTML = '<div class="lightbox__stage"><img class="lightbox__image" alt=""></div>' +
        '<button class="lightbox__close" type="button" aria-label="Закрыть изображение" autofocus>×</button>' +
        '<div class="lightbox__toolbar"><button type="button" data-lightbox-zoom="out" aria-label="Уменьшить">−</button>' +
        '<button type="button" data-lightbox-zoom="reset" aria-label="Сбросить масштаб">100%</button>' +
        '<button type="button" data-lightbox-zoom="in" aria-label="Увеличить">+</button></div>' +
        '<p class="lightbox__caption"></p>';
      document.body.appendChild(dialog);
    }

    var stage = dialog.querySelector('.lightbox__stage');
    var image = dialog.querySelector('.lightbox__image');
    var caption = dialog.querySelector('.lightbox__caption');
    var closeButton = dialog.querySelector('.lightbox__close');
    var resetButton = dialog.querySelector('[data-lightbox-zoom="reset"]');
    var zoom = 1;
    var offsetX = 0;
    var offsetY = 0;
    var dragStartX = 0;
    var dragStartY = 0;
    var dragOffsetX = 0;
    var dragOffsetY = 0;
    var dragging = false;
    var moved = false;

    function applyTransform() {
      image.style.setProperty('--lightbox-zoom', zoom);
      image.style.setProperty('--lightbox-x', offsetX + 'px');
      image.style.setProperty('--lightbox-y', offsetY + 'px');
      image.classList.toggle('is-zoomed', zoom > 1);
      resetButton.textContent = Math.round(zoom * 100) + '%';
    }

    function setZoom(next) {
      zoom = Math.min(4, Math.max(1, next));
      if (zoom === 1) {
        offsetX = 0;
        offsetY = 0;
      }
      applyTransform();
    }

    function openLightbox(src, alt) {
      image.src = src;
      image.alt = alt || '';
      caption.textContent = alt || '';
      setZoom(1);
      if (!dialog.open) dialog.showModal();
      document.documentElement.classList.add('lightbox-open');
    }

    function closeLightbox() {
      if (dialog.open) dialog.close();
    }

    dialog.addEventListener('close', function () {
      document.documentElement.classList.remove('lightbox-open');
      dragging = false;
      image.classList.remove('is-dragging');
    });
    dialog.addEventListener('click', function (event) {
      if (event.target === dialog || (event.target === stage && !moved)) closeLightbox();
      moved = false;
    });
    closeButton.addEventListener('click', closeLightbox);
    dialog.querySelector('[data-lightbox-zoom="out"]').addEventListener('click', function () { setZoom(zoom / 1.25); });
    dialog.querySelector('[data-lightbox-zoom="in"]').addEventListener('click', function () { setZoom(zoom * 1.25); });
    resetButton.addEventListener('click', function () { setZoom(1); });
    image.addEventListener('dblclick', function () { setZoom(zoom === 1 ? 2 : 1); });
    stage.addEventListener('wheel', function (event) {
      event.preventDefault();
      setZoom(zoom * (event.deltaY < 0 ? 1.15 : 1 / 1.15));
    }, { passive: false });
    stage.addEventListener('pointerdown', function (event) {
      if (zoom <= 1 || event.button !== 0) return;
      dragging = true;
      moved = false;
      dragStartX = event.clientX;
      dragStartY = event.clientY;
      dragOffsetX = offsetX;
      dragOffsetY = offsetY;
      stage.setPointerCapture(event.pointerId);
      image.classList.add('is-dragging');
    });
    stage.addEventListener('pointermove', function (event) {
      if (!dragging) return;
      var dx = event.clientX - dragStartX;
      var dy = event.clientY - dragStartY;
      if (Math.abs(dx) + Math.abs(dy) > 4) moved = true;
      offsetX = dragOffsetX + dx;
      offsetY = dragOffsetY + dy;
      applyTransform();
    });
    stage.addEventListener('pointerup', function (event) {
      dragging = false;
      image.classList.remove('is-dragging');
      if (stage.hasPointerCapture(event.pointerId)) stage.releasePointerCapture(event.pointerId);
    });
    stage.addEventListener('pointercancel', function () {
      dragging = false;
      image.classList.remove('is-dragging');
    });
    dialog.addEventListener('keydown', function (event) {
      if (event.key === '+' || event.key === '=') setZoom(zoom * 1.25);
      if (event.key === '-') setZoom(zoom / 1.25);
      if (event.key === '0') setZoom(1);
    });

    var docImages = document.querySelectorAll('article.doc img');
    Array.prototype.forEach.call(docImages, function (img) {
      img.classList.add('lightbox-trigger');
      img.tabIndex = 0;
      img.setAttribute('role', 'button');
      img.setAttribute('aria-haspopup', 'dialog');
      img.setAttribute('aria-label', 'Открыть изображение: ' + (img.alt || 'без описания'));
    });
    Array.prototype.forEach.call(document.querySelectorAll('a.shot-link'), function (link) {
      link.setAttribute('aria-haspopup', 'dialog');
    });

    document.addEventListener('click', function (event) {
      var link = event.target.closest('a.shot-link');
      if (link) {
        event.preventDefault();
        var linkedImage = link.querySelector('img');
        openLightbox(link.href, linkedImage ? linkedImage.alt : '');
        return;
      }
      var img = event.target.closest('article.doc img');
      if (img) openLightbox(img.currentSrc || img.src, img.alt);
    });
    document.addEventListener('keydown', function (event) {
      if (event.key !== 'Enter' && event.key !== ' ') return;
      var img = event.target.closest('article.doc img');
      if (!img) return;
      event.preventDefault();
      openLightbox(img.currentSrc || img.src, img.alt);
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', function () {
      setUpCopyButtons();
      setUpPlatformButtons();
      setUpReveal();
      setUpLightbox();
    });
  } else {
    setUpCopyButtons();
    setUpPlatformButtons();
    setUpReveal();
    setUpLightbox();
  }
})();
