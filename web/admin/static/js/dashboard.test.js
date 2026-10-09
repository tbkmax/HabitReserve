const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'dashboard.js'), 'utf8');

class Element {
  constructor(tag = 'div') {
    this.tag = tag;
    this.children = [];
    this.handlers = new Map();
    this.dataset = {};
    this.hidden = false;
    this.disabled = false;
    this.value = '';
    this.ownText = '';
    this.classList = {add() {}, remove() {}, toggle() { return false; }};
  }
  set textContent(value) { this.ownText = String(value); this.children = []; }
  get textContent() { return this.ownText + this.children.map(child => child.textContent).join(''); }
  set innerHTML(_) { throw new Error('unsafe HTML insertion'); }
  append(...nodes) { this.children.push(...nodes); }
  replaceChildren(...nodes) { this.ownText = ''; this.children = [...nodes]; }
  addEventListener(name, handler) { this.handlers.set(name, handler); }
  setAttribute() {}
  focus() {}
  querySelectorAll() { return []; }
  dispatch(name) { return this.handlers.get(name)?.({currentTarget: this, target: this, preventDefault() {}}); }
}

function boot(view, responses) {
  const elements = new Map();
  const nav = ['overview', 'users', 'announcements', 'policies', 'jobs', 'audit'].map(name => {
    const item = new Element('a'); item.dataset.view = name; return item;
  });
  const get = id => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  const document = {
    body: new Element('body'),
    getElementById: get,
    createElement: tag => new Element(tag),
    querySelectorAll: selector => selector === '[data-view]' ? nav : [],
    addEventListener() {},
  };
  const requests = [];
  const context = {
    document,
    location: {pathname: `/${view}`, assign() {}},
    fetch: async url => {
      requests.push(url);
      const key = url.split('?')[0];
      const payload = responses[key];
      if (payload === undefined) throw new Error(`unexpected request: ${url}`);
      return {ok: true, status: 200, json: async () => payload};
    },
    URLSearchParams,
    FormData: class { constructor() { return []; } },
    Intl, Date, Math, setInterval() {}, setTimeout() {},
  };
  vm.runInNewContext(source, context, {filename: 'dashboard.js'});
  return {get, requests, nav};
}

const session = {
  csrf_token: 'csrf', expires_at: '2026-10-08T12:00:00Z',
  administrator: {email: 'support@example.test', role: 'support'},
  permissions: {'session.read': true, 'overview.read': true, 'users.read': true,
    'users.detail.read': true, 'announcements.read': true, 'policy.read': true,
    'jobs.read': true, 'audit.read': true},
};

const settle = () => new Promise(resolve => setImmediate(resolve));

test('overview displays authoritative settled totals and refresh time', async () => {
  const app = boot('overview', {
    '/api/session': session,
    '/api/overview': {total_users: 4, active_users: 3, inactive_users: 1, inactivity_days: 30,
      completed_work_milliseconds: 7200000, completed_play_milliseconds: 3600000,
      message_count: 12, announcement_count: 2, failed_job_count: 1,
      refreshed_at: '2026-10-07T12:00:00Z'},
  });
  await settle();
  assert.equal(app.get('overviewUsers').textContent, '4');
  assert.equal(app.get('overviewWork').textContent, '2h 0m');
  assert.equal(app.get('overviewFailedJobs').textContent, '1');
  assert.match(app.get('overviewStatus').textContent, /Last refreshed/);
  assert.equal(app.requests.filter(url => url === '/api/overview').length, 1);
});

test('user details render untrusted fields as text and keep deletion unavailable to support', async () => {
  const username = '<img src=x onerror=alert(1)>';
  const bio = '<script>alert(1)</script>';
  const user = {id: 2, username, email: 'person@example.test', created_at: '2026-10-01T12:00:00Z',
    last_activity: '2026-10-07T12:00:00Z', status: 'active', work_seconds: 60,
    play_seconds: 0, is_demo: false};
  const app = boot('users', {
    '/api/session': session,
    '/api/users': {users: [user], page: 1, total_pages: 1, total_users: 1},
    '/api/users/2': {user, bio, country_code: '', visibility: 'public', timer_mode: 'idle',
      whitelisted: false, whitelist_reason: ''},
  });
  await settle();
  const row = app.get('userRows').children[0];
  assert.match(row.textContent, /<img src=x onerror=alert\(1\)>/);
  await row.children[8].children[0].dispatch('click');
  assert.match(app.get('detailGrid').textContent, /<script>alert\(1\)<\/script>/);
  assert.equal(app.get('detailDelete').hidden, true);
});

test('pending deletion is shown and only an owner can cancel it', async () => {
  const user = {id: 2, username: 'Person', email: 'person@example.test', created_at: '2026-10-01T12:00:00Z',
    last_activity: '2026-10-07T12:00:00Z', status: 'active', moderation_status: 'deletion_pending',
    deletion_due_at: '2026-10-15T12:00:00Z', work_seconds: 0, play_seconds: 0, is_demo: false};
  const responses = {
    '/api/users': {users: [user], page: 1, total_pages: 1, total_users: 1},
    '/api/users/2': {user, bio: '', country_code: '', visibility: 'public', timer_mode: 'idle', whitelisted: false, whitelist_reason: ''},
  };
  const moderator = boot('users', {...responses, '/api/session': {...session,
    permissions: {...session.permissions, 'users.restore': true}}});
  await settle();
  assert.match(moderator.get('userRows').textContent, /Deletion pending/);
  await moderator.get('userRows').children[0].children[8].children[0].dispatch('click');
  assert.equal(moderator.get('detailRestore').hidden, true);

  const owner = boot('users', {...responses, '/api/session': {...session,
    permissions: {...session.permissions, 'users.restore': true, 'users.delete': true}}});
  await settle();
  await owner.get('userRows').children[0].children[8].children[0].dispatch('click');
  assert.equal(owner.get('detailRestore').hidden, false);
  assert.equal(owner.get('detailDelete').hidden, true);
  assert.match(owner.get('detailGrid').textContent, /Deletion due/);
});

test('self-deletion permission is visible in details and editable only by owner', async () => {
  const user = {id: 2, username: 'Person', email: 'person@example.test', created_at: '2026-10-01T12:00:00Z',
    last_activity: '2026-10-07T12:00:00Z', status: 'active', moderation_status: 'active',
    work_seconds: 0, play_seconds: 0, is_demo: false, can_self_delete: false};
  const responses = {'/api/users': {users: [user], page: 1, total_pages: 1, total_users: 1},
    '/api/users/2': {user, bio: '', country_code: '', visibility: 'public', timer_mode: 'idle', whitelisted: false, whitelist_reason: ''}};
  const support = boot('users', {...responses, '/api/session': session});
  await settle();
  await support.get('userRows').children[0].children[8].children[0].dispatch('click');
  assert.match(support.get('detailGrid').textContent, /Self-deletionDisabled/);
  assert.equal(support.get('selfDeletionControls').hidden, true);

  const owner = boot('users', {...responses, '/api/session': {...session,
    permissions: {...session.permissions, 'users.self_deletion.manage': true}}});
  await settle();
  await owner.get('userRows').children[0].children[8].children[0].dispatch('click');
  assert.equal(owner.get('selfDeletionControls').hidden, false);
  assert.equal(owner.get('selfDeletionToggle').textContent, 'Allow self-deletion');
});

test('jobs and audit display backend records', async () => {
  const jobs = boot('jobs', {'/api/session': session,
    '/api/jobs': {jobs: [{id: 1, job_type: 'account_cleanup', state: 'failed', progress: 0,
      retry_count: 0, error_summary: 'Inspect server logs', created_at: '2026-10-07T12:00:00Z'}],
      page: 1, total_pages: 1, total: 1}});
  await settle();
  assert.match(jobs.get('jobRows').textContent, /account cleanup/);
  assert.match(jobs.get('jobRows').textContent, /Inspect server logs/);

  const audit = boot('audit', {'/api/session': session,
    '/api/audit': {events: [{id: 3, created_at: '2026-10-07T12:00:00Z', actor_label: 'owner@example.test',
      action: 'user.delete', target_type: 'user', target_label: 'Person', result: 'success',
      request_id: 'request-3', reason: 'Account owner request'}], page: 1, total_pages: 1, total: 1}});
  await settle();
  assert.match(audit.get('auditRows').textContent, /request-3/);
  assert.match(audit.get('auditRows').textContent, /Account owner request/);
});

test('navigation and actions use session capabilities', async () => {
  const app = boot('overview', {'/api/session': {...session,
    permissions: {'overview.read': true, 'users.read': false, 'announcements.read': false,
      'policy.read': false, 'jobs.read': false, 'audit.read': false}},
    '/api/overview': {total_users: 0, active_users: 0, inactive_users: 0,
      inactivity_days: 30, completed_work_milliseconds: 0, completed_play_milliseconds: 0,
      message_count: 0, announcement_count: 0, failed_job_count: 0,
      refreshed_at: '2026-10-07T12:00:00Z'}});
  await settle();
  assert.equal(app.nav[0].hidden, false);
  assert.ok(app.nav.slice(1).every(item => item.hidden));
});
