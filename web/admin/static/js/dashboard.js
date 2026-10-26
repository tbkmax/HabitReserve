(() => {
  'use strict';
  const pathView = location.pathname === '/' ? 'overview' : location.pathname.slice(1);
  const view = ['overview', 'users', 'announcements', 'policies', 'jobs', 'audit'].includes(pathView) ? pathView : 'overview';
  let csrf = '';
  let sessionExpires = 0;
  let page = 1;
  let totalPages = 1;
  let search = '';
  let sortField = 'created';
  let sortDirection = 'desc';
  let activeTarget = null;
  let dialogTrigger = null;
  let detailTarget = null;
  let detailTrigger = null;
  let jobsPage = 1;
  let jobsTotalPages = 1;
  let auditPage = 1;
  let auditTotalPages = 1;

  function dialogState(id) {
    const element = document.getElementById(id);
    const state = globalThis.Alpine?.$data?.(element);
    return typeof state?.show === 'function' ? state : null;
  }
  function showDialog(id) {
    const state = dialogState(id);
    if (state) state.show();
    else document.getElementById(id).hidden = false;
  }
  function hideDialog(id) {
    const state = dialogState(id);
    if (state) state.hide();
    else document.getElementById(id).hidden = true;
  }
  function dialogOpen(id) {
    const state = dialogState(id);
    return state ? state.visible : !document.getElementById(id).hidden;
  }

  document.querySelectorAll('[data-page]').forEach(item => item.hidden = item.dataset.page !== view);
  document.querySelectorAll('[data-view]').forEach(item => { if (item.dataset.view === view) { item.classList.add('active'); item.setAttribute('aria-current', 'page'); } });
  document.title = `HabitReserve — ${view[0].toUpperCase() + view.slice(1)}`;

  const jsonFetch = async (url, options = {}) => {
    const headers = {...(options.headers || {})};
    if (options.body) headers['Content-Type'] = 'application/json';
    if (options.method && options.method !== 'GET') headers['X-Admin-CSRF'] = csrf;
    const response = await fetch(url, {...options, headers});
    if (response.status === 401) { if (document.querySelector('#deleteForm:not([hidden])') && document.querySelector('#deleteReason').value) alert('Your session expired. Copy any unsaved reason before signing in again.'); location.assign('/login'); throw new Error('Session expired'); }
    const data = response.status === 204 ? null : await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(data.error || 'Request failed.');
    return data;
  };

  async function loadSession() {
    const data = await jsonFetch('/api/session');
    csrf = data.csrf_token;
    sessionExpires = new Date(data.expires_at).getTime();
    const email = data.administrator.email;
    document.getElementById('operatorEmail').textContent = email;
    document.getElementById('operatorRole').textContent = data.administrator.role;
    document.getElementById('operatorInitial').textContent = email.slice(0, 1).toUpperCase();
    const viewCapabilities = {overview: 'overview.read', users: 'users.read', announcements: 'announcements.read', policies: 'policy.read', jobs: 'jobs.read', audit: 'audit.read'};
    document.querySelectorAll('[data-view]').forEach(item => { item.hidden = !data.permissions[viewCapabilities[item.dataset.view]]; });
    if (!data.permissions[viewCapabilities[view]]) { location.assign('/overview'); throw new Error('Permission denied'); }
    document.body.dataset.canDeleteUsers = data.permissions['users.delete'] ? 'true' : 'false';
    document.body.dataset.canSuspendUsers = data.permissions['users.suspend'] ? 'true' : 'false';
    document.body.dataset.canRestoreUsers = data.permissions['users.restore'] ? 'true' : 'false';
    document.body.dataset.canManageSelfDeletion = data.permissions['users.self_deletion.manage'] ? 'true' : 'false';
    document.body.dataset.canManageAnnouncements = data.permissions['announcements.manage'] ? 'true' : 'false';
    document.body.dataset.canManagePolicy = data.permissions['policy.manage'] ? 'true' : 'false';
    document.body.dataset.canManageWhitelist = data.permissions['whitelist.manage'] ? 'true' : 'false';
    updateSessionClock();
  }

  function updateSessionClock() {
    const remaining = Math.max(0, sessionExpires - Date.now());
    const minutes = Math.ceil(remaining / 60000);
    document.getElementById('sessionChip').textContent = remaining ? `Session · ${minutes}m` : 'Session expired';
    document.getElementById('sessionWarning').hidden = remaining > 5 * 60000 || remaining === 0;
  }

  const formatDate = value => new Intl.DateTimeFormat(undefined, {dateStyle: 'medium'}).format(new Date(value));
  const formatDateTime = value => value ? new Intl.DateTimeFormat(undefined, {dateStyle: 'medium', timeStyle: 'short'}).format(new Date(value)) : '—';
  const formatDuration = seconds => {
    const sign = seconds < 0 ? '−' : '';
    const totalMinutes = Math.floor(Math.abs(seconds) / 60);
    return `${sign}${Math.floor(totalMinutes / 60)}h ${totalMinutes % 60}m`;
  };
  const formatDurationMs = milliseconds => formatDuration(Math.floor(milliseconds / 1000));

  async function loadOverview() {
    const status = document.getElementById('overviewStatus');
    status.textContent = 'Loading overview…';
    try {
      const data = await jsonFetch('/api/overview');
      const values = {overviewUsers: data.total_users, overviewActive: data.active_users, overviewInactive: data.inactive_users,
        overviewFailedJobs: data.failed_job_count, overviewWork: formatDurationMs(data.completed_work_milliseconds),
        overviewPlay: formatDurationMs(data.completed_play_milliseconds), overviewMessages: data.message_count,
        overviewAnnouncements: data.announcement_count};
      Object.entries(values).forEach(([id, value]) => { document.getElementById(id).textContent = value; });
      document.getElementById('overviewActiveLabel').textContent = `Activity within ${data.inactivity_days} days`;
      document.getElementById('overviewInactiveLabel').textContent = `No activity for ${data.inactivity_days} days`;
      status.textContent = `Last refreshed ${formatDateTime(data.refreshed_at)}.`;
    } catch (error) { status.textContent = `${error.message} Use Refresh to retry.`; }
  }

  async function loadUsers() {
    const status = document.getElementById('userStatus');
    const rows = document.getElementById('userRows');
    status.hidden = false;
    status.textContent = 'Loading account records…';
    rows.replaceChildren();
    try {
      const data = await jsonFetch(`/api/users?page=${page}&page_size=20&search=${encodeURIComponent(search)}&sort=${sortField}&direction=${sortDirection}`);
      totalPages = Math.max(1, data.total_pages);
      document.getElementById('userCount').textContent = `${data.total_users} account${data.total_users === 1 ? '' : 's'}`;
      document.getElementById('pageLabel').textContent = `Page ${data.page} of ${totalPages}`;
      document.getElementById('previousPage').disabled = data.page <= 1;
      document.getElementById('nextPage').disabled = data.page >= totalPages;
      if (!data.users.length) { status.textContent = search ? 'No accounts match this search.' : 'No accounts yet.'; return; }
      status.hidden = true;
      for (const user of data.users) {
        const row = document.createElement('tr');
        const id = document.createElement('td'); id.className = 'user-id'; id.textContent = `#${user.id}`;
        const identity = document.createElement('td');
        const block = document.createElement('div'); block.className = 'user-identity';
        const avatar = document.createElement('span'); avatar.className = 'table-avatar'; avatar.textContent = user.username.slice(0, 1).toUpperCase();
        const labels = document.createElement('span'); const name = document.createElement('strong'); name.textContent = user.username; const email = document.createElement('small'); email.textContent = user.email; labels.append(name, email); block.append(avatar, labels); identity.append(block);
        const created = document.createElement('td'); created.textContent = formatDate(user.created_at);
        const activity = document.createElement('td'); activity.textContent = formatDate(user.last_activity);
        const state = document.createElement('td'); const badge = document.createElement('span'); const statusLabels = {active: 'Active', protected: 'Protected', auto_delete_off: 'Auto-delete off'}; badge.className = `status-badge status-${user.status}`; badge.textContent = statusLabels[user.status] || user.status; state.append(badge);
        const moderation = document.createElement('td'); const moderationBadge = document.createElement('span'); const moderationLabels = {active: 'Active', suspended: 'Suspended', deletion_pending: 'Deletion pending'}; moderationBadge.className = `status-badge status-${user.moderation_status || 'active'}`; moderationBadge.textContent = moderationLabels[user.moderation_status] || 'Active'; moderation.append(moderationBadge);
        const work = document.createElement('td'); work.textContent = formatDuration(user.work_seconds);
        const play = document.createElement('td'); play.textContent = formatDuration(user.play_seconds);
        const actions = document.createElement('td'); const button = document.createElement('button'); button.className = 'row-action'; button.type = 'button'; button.textContent = 'Details'; button.addEventListener('click', () => openDetail(user, button)); actions.append(button);
        row.append(id, identity, created, activity, state, moderation, work, play, actions); rows.append(row);
      }
    } catch (error) { status.hidden = false; status.textContent = `${error.message} Use Search to retry.`; }
  }

  async function openDetail(user, trigger) {
    detailTarget = user;
    detailTrigger = trigger;
    const backdrop = document.getElementById('detailBackdrop');
    const description = document.getElementById('detailDescription');
    const grid = document.getElementById('detailGrid');
    const deleteButton = document.getElementById('detailDelete');
    const suspendButton = document.getElementById('detailSuspend');
    const restoreButton = document.getElementById('detailRestore');
    document.getElementById('detailTitle').textContent = user.username;
    description.textContent = 'Loading account…';
    grid.hidden = true;
    deleteButton.hidden = true;
    suspendButton.hidden = true; restoreButton.hidden = true;
    document.getElementById('statusControls').hidden = true;
    document.getElementById('selfDeletionControls').hidden = true;
    document.getElementById('selfDeletionReason').value = '';
    document.getElementById('selfDeletionMessage').textContent = '';
    document.getElementById('statusReason').value = '';
    document.getElementById('statusMessage').textContent = '';
    showDialog('detailBackdrop');
    document.body.classList.add('dialog-open');
    if (!dialogState('detailBackdrop')) document.getElementById('detailClose').focus();
    try {
      const detail = await jsonFetch(`/api/users/${user.id}`);
      if (detailTarget?.id !== user.id || !dialogOpen('detailBackdrop')) return;
      const fields = [['Legacy email (unverified)', detail.user.email || 'None'], ['Account ID', `#${detail.user.id}`],
        ['Created', formatDateTime(detail.user.created_at)], ['Last activity', formatDateTime(detail.user.last_activity)],
        ['Cleanup status', detail.user.status.replaceAll('_', ' ')], ['Account status', (detail.user.moderation_status || 'active').replaceAll('_', ' ')],
        ['Deletion due', formatDateTime(detail.user.deletion_due_at)],
        ['Self-deletion', detail.user.can_self_delete ? 'Allowed' : 'Disabled'], ['Timer', detail.timer_mode],
        ['Completed work', formatDuration(detail.user.work_seconds)], ['Completed play', formatDuration(detail.user.play_seconds)],
        ['Profile visibility', detail.visibility], ['Country', detail.country_code || '—'],
        ['Whitelist', detail.whitelisted ? detail.whitelist_reason : 'No'], ['Bio', detail.bio || '—']];
      grid.replaceChildren();
      fields.forEach(([label, value]) => { const cell = document.createElement('div'); const term = document.createElement('dt'); const result = document.createElement('dd'); term.textContent = label; result.textContent = value; cell.append(term, result); grid.append(cell); });
      grid.hidden = false;
      description.textContent = 'Account and profile summary. A pending deletion can be cancelled by restoring access before its due date.';
      const state = detail.user.moderation_status || 'active';
      suspendButton.hidden = detail.user.is_demo || state !== 'active' || document.body.dataset.canSuspendUsers !== 'true';
      restoreButton.hidden = detail.user.is_demo || state === 'active' || document.body.dataset.canRestoreUsers !== 'true' || (state === 'deletion_pending' && document.body.dataset.canDeleteUsers !== 'true');
      document.getElementById('statusControls').hidden = suspendButton.hidden && restoreButton.hidden;
      document.getElementById('selfDeletionControls').hidden = detail.user.is_demo || document.body.dataset.canManageSelfDeletion !== 'true';
      document.getElementById('selfDeletionToggle').textContent = detail.user.can_self_delete ? 'Revoke self-deletion' : 'Allow self-deletion';
      detailTarget = detail.user;
      deleteButton.hidden = detail.user.is_demo || state === 'deletion_pending' || document.body.dataset.canDeleteUsers !== 'true';
      return true;
    } catch (error) { description.textContent = `${error.message} Close and reopen this account to retry.`; return false; }
  }

  function closeDetail() {
    hideDialog('detailBackdrop');
    document.body.classList.remove('dialog-open');
    detailTarget = null;
    if (detailTrigger) detailTrigger.focus();
  }

  async function loadJobs() {
    const status = document.getElementById('jobsStatus');
    const rows = document.getElementById('jobRows');
    status.textContent = 'Loading jobs…'; rows.replaceChildren();
    try {
      const state = document.getElementById('jobState').value;
      const data = await jsonFetch(`/api/jobs?page=${jobsPage}&page_size=20&state=${encodeURIComponent(state)}`);
      jobsTotalPages = Math.max(1, data.total_pages);
      document.getElementById('jobsPageLabel').textContent = `Page ${data.page} of ${jobsTotalPages}`;
      document.getElementById('jobsPrevious').disabled = data.page <= 1;
      document.getElementById('jobsNext').disabled = data.page >= jobsTotalPages;
      if (!data.jobs.length) { status.textContent = 'No recorded jobs match this filter.'; return; }
      status.textContent = `${data.total} recorded job${data.total === 1 ? '' : 's'}.`;
      data.jobs.forEach(job => { const row = document.createElement('tr');
        [job.job_type.replaceAll('_', ' '), job.state, `${job.progress}%`, formatDateTime(job.created_at),
          formatDateTime(job.started_at), formatDateTime(job.finished_at), job.retry_count, job.error_summary || '—']
          .forEach(value => { const cell = document.createElement('td'); cell.textContent = value; row.append(cell); }); rows.append(row); });
    } catch (error) { status.textContent = `${error.message} Use Refresh to retry.`; }
  }

  async function loadAudit() {
    const status = document.getElementById('auditStatus');
    const rows = document.getElementById('auditRows');
    status.textContent = 'Loading audit log…'; rows.replaceChildren();
    try {
      const params = new URLSearchParams(new FormData(document.getElementById('auditFilters')));
      params.set('page', auditPage); params.set('page_size', '20');
      const data = await jsonFetch(`/api/audit?${params}`);
      auditTotalPages = Math.max(1, data.total_pages);
      document.getElementById('auditPageLabel').textContent = `Page ${data.page} of ${auditTotalPages}`;
      document.getElementById('auditPrevious').disabled = data.page <= 1;
      document.getElementById('auditNext').disabled = data.page >= auditTotalPages;
      if (!data.events.length) { status.textContent = 'No audit events match these filters.'; return; }
      status.textContent = `${data.total} matching audit event${data.total === 1 ? '' : 's'}.`;
      data.events.forEach(event => { const row = document.createElement('tr');
        [formatDateTime(event.created_at), event.actor_label, event.action,
          `${event.target_type} ${event.target_label || event.target_id || ''}`.trim(), event.result,
          event.request_id, event.reason || '—'].forEach(value => { const cell = document.createElement('td'); cell.textContent = value; row.append(cell); }); rows.append(row); });
    } catch (error) { status.textContent = `${error.message} Apply filters to retry.`; }
  }

  async function openDelete(user, trigger) {
    activeTarget = user;
    dialogTrigger = trigger;
    const backdrop = document.getElementById('deleteBackdrop');
    const form = document.getElementById('deleteForm');
    const grid = document.getElementById('impactGrid');
    const policy = document.getElementById('deletionPolicy');
    document.getElementById('deleteTitle').textContent = `Delete ${user.username}?`;
    document.getElementById('deleteDescription').textContent = 'Loading the authoritative impact preview…';
    document.getElementById('requiredUsername').textContent = user.username;
    document.getElementById('deleteStatus').textContent = '';
    form.reset(); form.hidden = true; grid.hidden = true; policy.hidden = true; showDialog('deleteBackdrop'); document.body.classList.add('dialog-open');
    if (!dialogState('deleteBackdrop')) document.getElementById('deleteClose').focus();
    try {
      const preview = await jsonFetch(`/api/users/${user.id}/deletion-preview`);
      document.getElementById('deleteDescription').textContent = `Access stops immediately. Permanent cleanup begins after ${preview.grace_days || 7} days. Restore the account before then to cancel.`;
      grid.replaceChildren();
      [['HabitReserve sessions', preview.session_count], ['Friendships', preview.friendship_count], ['Direct messages', preview.message_count], ['Stored objects', preview.stored_object_count || 0]].forEach(([label, value]) => { const item = document.createElement('div'); const count = document.createElement('strong'); count.textContent = value; const text = document.createElement('span'); text.textContent = label; item.append(count, text); grid.append(item); });
      grid.hidden = false;
      policy.textContent = preview.deletion_enabled ? 'Delayed deletion is enabled by deployment policy. Accounts with stored objects remain queued until object cleanup is available.' : 'Deletion is locked by deployment policy. Set ADMIN_ENABLE_PERMANENT_DELETE=true only after backup and restore verification.';
      policy.className = `policy-block${preview.deletion_enabled ? ' enabled' : ''}`; policy.hidden = false;
      form.hidden = false;
      document.getElementById('confirmDelete').disabled = !preview.deletion_enabled || !!preview.deletion_due_at;
    } catch (error) { document.getElementById('deleteDescription').textContent = error.message; }
  }

  function closeDelete() {
    hideDialog('deleteBackdrop'); document.body.classList.remove('dialog-open'); activeTarget = null;
    if (dialogTrigger) dialogTrigger.focus();
  }

  const announcementForm = document.getElementById('announcementForm');
  const announcementBody = document.getElementById('announcementBody');
  const announcementDelivery = document.getElementById('announcementDelivery');
  function dateValue(value) { return value ? new Date(value).toISOString() : null; }
  function updateAnnouncementEditor() {
    document.getElementById('announcementPreview').textContent = announcementBody.value.trim() || 'Your message preview appears here.';
    const publishing = announcementDelivery.value === 'published';
    document.getElementById('publishConfirmationLabel').hidden = !publishing;
    document.getElementById('publishConfirmation').hidden = !publishing;
    const publishAt = document.getElementById('announcementPublishAt');
    publishAt.required = announcementDelivery.value === 'scheduled';
    publishAt.disabled = announcementDelivery.value !== 'scheduled';
  }
  async function loadAnnouncements() {
    const list = document.getElementById('announcementList'); list.textContent = 'Loading announcements…';
    try {
      const data = await jsonFetch('/api/announcements'); list.replaceChildren();
      if (!data.announcements.length) { list.textContent = 'No announcements yet.'; return; }
      data.announcements.forEach(item => {
        const article=document.createElement('article');article.className='announcement-item';
        const meta=document.createElement('div');meta.className='announcement-meta';meta.textContent=`${item.status} · ${formatDate(item.publish_at || item.created_at)} · ${item.audience}`;
        const body=document.createElement('p');body.textContent=item.body;article.append(meta,body);
        if (!['cancelled','expired'].includes(item.status) && document.body.dataset.canManageAnnouncements === 'true') { if(item.status==='draft'){const publish=document.createElement('button');publish.type='button';publish.className='button button-primary';publish.textContent='Publish';publish.addEventListener('click',async()=>{const confirmation=prompt('Type PUBLISH TO ALL to publish this draft.');if(confirmation===null)return;try{await jsonFetch(`/api/announcements/${item.id}/publish`,{method:'POST',body:JSON.stringify({confirmation})});await loadAnnouncements();}catch(error){document.getElementById('announcementStatusMessage').textContent=error.message;}});article.append(publish);} const cancel=document.createElement('button');cancel.type='button';cancel.className='button';cancel.textContent='Cancel';cancel.addEventListener('click',async()=>{if(!confirm('Cancel this announcement? Published messages will no longer be visible.'))return;try{await jsonFetch(`/api/announcements/${item.id}`,{method:'DELETE'});await loadAnnouncements();}catch(error){document.getElementById('announcementStatusMessage').textContent=error.message;}});article.append(cancel); }
        list.append(article);
      });
    } catch(error) { list.textContent=error.message; }
  }
  async function loadCleanupPolicy() {
    const form=document.getElementById('cleanupPolicyForm'); if(!form)return;
    try { const policy=await jsonFetch('/api/account-cleanup/policy'); document.getElementById('cleanupEnabled').checked=policy.enabled; document.getElementById('cleanupDays').value=policy.inactivity_days; const preview=await jsonFetch('/api/account-cleanup/preview'); const execution=policy.execution_enabled?'Deletion execution is enabled by deployment configuration.':'Deletion execution is locked by deployment configuration.'; document.getElementById('cleanupPreview').textContent=`${preview.eligible} account${preview.eligible===1?'':'s'} currently meet the inactivity threshold. ${execution}`; const data=await jsonFetch('/api/account-cleanup/whitelist'); const list=document.getElementById('whitelistList'); list.replaceChildren(); document.getElementById('whitelistStatus').hidden=!!data.entries.length; data.entries.forEach(item=>{const row=document.createElement('article');row.className='announcement-item whitelist-row';const label=document.createElement('span');label.textContent=`#${item.user_id} · ${item.username} · ${item.reason}${item.protected?' · Protected demo':''}`;row.append(label);if(!item.protected&&document.body.dataset.canManageWhitelist==='true'){const remove=document.createElement('button');remove.type='button';remove.className='button';remove.textContent='Remove';remove.addEventListener('click',async()=>{if(!confirm(`Remove ${item.username} from the auto-delete whitelist?`))return;remove.disabled=true;try{await jsonFetch(`/api/account-cleanup/whitelist/${item.user_id}`,{method:'DELETE'});await loadCleanupPolicy();}catch(error){remove.disabled=false;document.getElementById('cleanupPolicyStatus').textContent=error.message;}});row.append(remove);}list.append(row);});
      form.addEventListener('submit',async event=>{event.preventDefault();const status=document.getElementById('cleanupPolicyStatus');try{await jsonFetch('/api/account-cleanup/policy',{method:'PUT',body:JSON.stringify({enabled:document.getElementById('cleanupEnabled').checked,inactivity_days:Number(document.getElementById('cleanupDays').value)})});status.className='form-status success';status.textContent='Policy saved.';}catch(error){status.textContent=error.message;}});
      if(document.body.dataset.canManagePolicy!=='true'){form.querySelectorAll('input,button').forEach(control=>control.disabled=true);document.getElementById('cleanupPolicyStatus').textContent='Your role has read-only policy access.';}
      const whitelistForm=document.getElementById('whitelistForm'); whitelistForm.querySelectorAll('input,button').forEach(control=>control.disabled=document.body.dataset.canManageWhitelist!=='true'); if(!whitelistForm.dataset.bound){whitelistForm.addEventListener('submit',async event=>{event.preventDefault();const button=whitelistForm.querySelector('button');const status=document.getElementById('whitelistStatus');button.disabled=true;try{await jsonFetch('/api/account-cleanup/whitelist',{method:'POST',body:JSON.stringify({user_id:Number(document.getElementById('whitelistUserID').value),reason:document.getElementById('whitelistReason').value})});whitelistForm.reset();await loadCleanupPolicy();}catch(error){status.hidden=false;status.textContent=error.message;}finally{button.disabled=document.body.dataset.canManageWhitelist!=='true';}});whitelistForm.dataset.bound='true';}
    } catch(error){document.getElementById('cleanupPolicyStatus').textContent=error.message;}
  }
  announcementBody.addEventListener('input',updateAnnouncementEditor); announcementDelivery.addEventListener('change',updateAnnouncementEditor);
  document.getElementById('refreshAnnouncements').addEventListener('click',loadAnnouncements);
  announcementForm.addEventListener('submit',async event=>{
    event.preventDefault();const form=event.currentTarget;const button=document.getElementById('saveAnnouncement');const status=document.getElementById('announcementStatusMessage');button.disabled=true;status.textContent='';
    try { await jsonFetch('/api/announcements',{method:'POST',body:JSON.stringify({body:announcementBody.value,status:announcementDelivery.value,publish_at:announcementDelivery.value==='scheduled'?dateValue(form.publish_at.value):null,expires_at:dateValue(form.expires_at.value),confirmation:form.confirmation.value})}); status.className='form-status success';status.textContent='Announcement saved.';form.reset();updateAnnouncementEditor();await loadAnnouncements(); }
    catch(error){status.className='form-status';status.textContent=error.message;}finally{button.disabled=document.body.dataset.canManageAnnouncements!=='true';}
  });

  document.getElementById('logoutButton').addEventListener('click', async () => { try { await jsonFetch('/api/session', {method: 'DELETE'}); } finally { location.assign('/login'); } });
  document.getElementById('userSearchForm').addEventListener('submit', event => { event.preventDefault(); search = event.currentTarget.search.value.trim(); page = 1; loadUsers(); });
  document.querySelectorAll('.table-sort').forEach(button => button.addEventListener('click', () => { if (sortField === button.dataset.sort) sortDirection = sortDirection === 'asc' ? 'desc' : 'asc'; else { sortField = button.dataset.sort; sortDirection = button.dataset.sort === 'status' ? 'asc' : 'desc'; } page = 1; loadUsers(); }));
  document.getElementById('previousPage').addEventListener('click', () => { if (page > 1) { page--; loadUsers(); } });
  document.getElementById('nextPage').addEventListener('click', () => { if (page < totalPages) { page++; loadUsers(); } });
  document.getElementById('refreshOverview').addEventListener('click', loadOverview);
  document.getElementById('jobState').addEventListener('change', () => { jobsPage = 1; loadJobs(); });
  document.getElementById('refreshJobs').addEventListener('click', loadJobs);
  document.getElementById('jobsPrevious').addEventListener('click', () => { if (jobsPage > 1) { jobsPage--; loadJobs(); } });
  document.getElementById('jobsNext').addEventListener('click', () => { if (jobsPage < jobsTotalPages) { jobsPage++; loadJobs(); } });
  document.getElementById('auditFilters').addEventListener('submit', event => { event.preventDefault(); auditPage = 1; loadAudit(); });
  document.getElementById('auditPrevious').addEventListener('click', () => { if (auditPage > 1) { auditPage--; loadAudit(); } });
  document.getElementById('auditNext').addEventListener('click', () => { if (auditPage < auditTotalPages) { auditPage++; loadAudit(); } });
  document.getElementById('detailClose').addEventListener('click', closeDetail);
  document.getElementById('detailDone').addEventListener('click', closeDetail);
  document.getElementById('detailBackdrop').addEventListener('click', event => { if (event.target === event.currentTarget) closeDetail(); });
  document.getElementById('detailDelete').addEventListener('click', () => {
    const user = detailTarget, trigger = detailTrigger;
    closeDetail();
    if (user) openDelete(user, trigger);
  });
  async function changeStatus(action) {
    if (!detailTarget) return;
    const reason = document.getElementById('statusReason').value.trim();
    const message = document.getElementById('statusMessage');
    if (reason.length < 8 || reason.length > 500) { message.textContent = 'Enter a reason of 8 to 500 characters.'; return; }
    const target = detailTarget, trigger = detailTrigger;
    const effect = action === 'suspend' ? 'Stop the active timer and block account access' : 'Restore account access and cancel any pending deletion';
    if (!confirm(`${effect} for ${target.username}?`)) return;
    const button = document.getElementById(action === 'suspend' ? 'detailSuspend' : 'detailRestore');
    button.disabled = true; message.textContent = '';
    try {
      await jsonFetch(`/api/users/${target.id}/${action}`, {method: 'POST', body: JSON.stringify({reason})});
      closeDetail(); await loadUsers();
      if (await openDetail(target, trigger)) document.getElementById('detailDescription').textContent = `${action === 'suspend' ? 'Suspension' : 'Restore'} saved. Account details refreshed from the server.`;
    } catch (error) { message.textContent = error.message; }
    finally { button.disabled = false; }
  }
  document.getElementById('detailSuspend').addEventListener('click', () => changeStatus('suspend'));
  document.getElementById('detailRestore').addEventListener('click', () => changeStatus('restore'));
  document.getElementById('selfDeletionToggle').addEventListener('click', async () => {
    if (!detailTarget) return;
    const reason = document.getElementById('selfDeletionReason').value.trim();
    const message = document.getElementById('selfDeletionMessage');
    if (reason.length < 8 || reason.length > 500) { message.textContent = 'Enter a reason of 8 to 500 characters.'; return; }
    const target = detailTarget;
    const allowed = !target.can_self_delete;
    const effect = allowed ? 'allow' : 'revoke';
    if (!confirm(`${effect === 'allow' ? 'Allow' : 'Revoke'} self-deletion for ${target.username}?`)) return;
    const button = document.getElementById('selfDeletionToggle');
    button.disabled = true; message.textContent = '';
    try {
      await jsonFetch(`/api/users/${target.id}/self-deletion`, {method: 'PUT', body: JSON.stringify({allowed, reason})});
      await loadUsers();
      if (await openDetail(target, detailTrigger)) document.getElementById('selfDeletionMessage').textContent = `Self-deletion ${allowed ? 'allowed' : 'revoked'}. Account details refreshed.`;
    } catch (error) { message.textContent = error.message; }
    finally { button.disabled = false; }
  });
  document.getElementById('deleteClose').addEventListener('click', closeDelete);
  document.getElementById('deleteCancel').addEventListener('click', closeDelete);
  document.getElementById('deleteBackdrop').addEventListener('click', event => { if (event.target === event.currentTarget) closeDelete(); });
  document.getElementById('deleteForm').addEventListener('submit', async event => {
    event.preventDefault(); if (!activeTarget) return;
    const button = document.getElementById('confirmDelete'); const status = document.getElementById('deleteStatus');
    button.disabled = true; button.textContent = 'Scheduling…'; status.textContent = '';
    try {
      const data = await jsonFetch(`/api/users/${activeTarget.id}`, {method: 'DELETE', body: JSON.stringify({username: event.currentTarget.username.value, reason: event.currentTarget.reason.value, password: event.currentTarget.password.value})});
      status.className = 'form-status success'; status.textContent = `Deletion scheduled with a ${data.grace_days}-day grace period. Request ${data.request_id}.`;
      setTimeout(() => { closeDelete(); loadUsers(); }, 900);
    } catch (error) { status.className = 'form-status'; status.textContent = error.message; button.disabled = false; }
    finally { button.textContent = 'Schedule deletion'; }
  });
  document.addEventListener('keydown', event => {
    const deleting = dialogOpen('deleteBackdrop');
    const detailing = dialogOpen('detailBackdrop');
    if (!deleting && !detailing) return;
    const dialog = document.querySelector(`#${deleting ? 'deleteBackdrop' : 'detailBackdrop'} .dialog`);
    if (event.key === 'Escape') { event.preventDefault(); deleting ? closeDelete() : closeDetail(); return; }
    if (event.key === 'Tab') { const focusable = [...dialog.querySelectorAll('button:not([disabled]),input:not([disabled]),textarea:not([disabled])')].filter(node => !node.closest('[hidden]')); if (!focusable.length) return; const first = focusable[0], last = focusable[focusable.length - 1]; if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); } else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); } }
  });

  loadSession().then(() => { if (view === 'overview') loadOverview(); if (view === 'users') loadUsers(); if (view === 'jobs') loadJobs(); if (view === 'audit') loadAudit(); if(view==='policies')loadCleanupPolicy(); if(view==='announcements'){const allowed=document.body.dataset.canManageAnnouncements==='true';announcementForm.querySelectorAll('textarea,input,select,button').forEach(control=>control.disabled=!allowed);if(!allowed)document.getElementById('announcementStatusMessage').textContent='Your role has read-only announcement access.';loadAnnouncements();updateAnnouncementEditor();} setInterval(updateSessionClock, 30000); }).catch(() => {});
})();
