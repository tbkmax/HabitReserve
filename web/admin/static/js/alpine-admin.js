(() => {
  'use strict';
  const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

  document.addEventListener('alpine:init', () => {
    Alpine.data('adminShell', () => ({
      menuOpen: false,
      toggleMenu() { this.menuOpen = !this.menuOpen; },
      closeMenu() { this.menuOpen = false; },
      init() {
        const root = this.$el;
        const target = event => event.target?.closest?.('button, a, tr');
        root.addEventListener('pointerover', event => target(event)?.classList.add('alpine-interacting'));
        root.addEventListener('pointerout', event => {
          const node = target(event);
          if (node && !node.contains(event.relatedTarget) && !node.matches(':focus-visible')) node.classList.remove('alpine-interacting');
        });
        root.addEventListener('focusin', event => target(event)?.classList.add('alpine-interacting'));
        root.addEventListener('focusout', event => target(event)?.classList.remove('alpine-interacting'));
        root.addEventListener('pointerdown', event => { const node = target(event); if (node && !node.disabled) node.classList.add('alpine-pressed'); });
        root.addEventListener('pointerup', event => target(event)?.classList.remove('alpine-pressed'));
        root.addEventListener('pointercancel', event => target(event)?.classList.remove('alpine-pressed'));
        root.addEventListener('pointerout', event => target(event)?.classList.remove('alpine-pressed'));
        root.addEventListener('keydown', event => { if (event.key === 'Enter' || event.key === ' ') target(event)?.classList.add('alpine-pressed'); });
        root.addEventListener('keyup', event => { if (event.key === 'Enter' || event.key === ' ') target(event)?.classList.remove('alpine-pressed'); });
        if (reduceMotion.matches) return;
        const view = location.pathname === '/' ? 'overview' : location.pathname.slice(1);
        const current = root.querySelector(`[data-page="${view}"]`);
        const heading = current?.querySelector('.page-heading');
        const content = current?.querySelector('.metrics-grid, .toolbar, .announcement-layout, .filter-grid, .table-card');
        if (heading) heading.classList.add('alpine-admin-heading');
        if (content) content.classList.add('alpine-admin-content');
      },
    }));
    Alpine.data('adminDialog', () => ({
      visible: false,
      show() {
        this.visible = true;
        Alpine.nextTick(() => this.$el.querySelector('.dialog-close')?.focus());
      },
      hide() { this.visible = false; },
    }));
    Alpine.data('adminLogin', () => ({
      busy: false,
      status: '',
      async signIn() {
        this.busy = true;
        this.status = '';
        try {
          const form = this.$el;
          const response = await fetch('/api/session', {
            method: 'POST',
            headers: {'Content-Type': 'application/json'},
            body: JSON.stringify({email: form.email.value, password: form.password.value}),
          });
          const data = await response.json().catch(() => ({}));
          if (!response.ok) throw new Error(data.error || 'Sign-in failed.');
          window.location.assign('/overview');
        } catch (error) {
          this.status = error.message === 'Failed to fetch' ? 'The private service is unavailable. Try again.' : error.message;
          this.busy = false;
        }
      },
    }));
  });
})();
