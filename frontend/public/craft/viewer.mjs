// The step-by-step view of a shared craft: the steps on the left, the item
// after the chosen one on the right. The same window writes a craft up before
// it is shared: the author sees what readers will see, and adds the name, the
// description and a note to any step.
//
// The page gives what only it knows (ui): the names, icons and prices of
// currencies, and the numbers of a base; closed is told when a reader is done.
import { t, num } from './i18n.mjs';
import { isCrafted } from './engine.mjs';
import { tierTag } from './forgemark.mjs';
import { rolledWithRange, forgeLabel, modClasses } from './modline.mjs';
import { groupSteps, changesOver, olderPatch, patchOf, limits } from './sharedoc.mjs';

const $ = id => document.getElementById(id);

export function createViewer(ui) {
  const { element } = ui, dialog = $('viewer');
  // at: the step shown (0 is the empty base); open: the groups unfolded, by
  // their first step.
  let view = null, edit = null, about = {}, groups = [], open = new Set(), at = 0;

  // What a step is called: its currencies, or the part of the game it was.
  function stepName(group) {
    const step = view.steps[group.last - 1], n = view.steps.slice(group.first - 1, group.last).reduce((sum, s) => sum + (s.use[0]?.n || 0), 0);
    const used = step.use.map(u => ui.nameOf(u.id)).join(' + ');
    if (step.op.startsWith('vaal-')) return `${used} · ${t('vaal.o.' + step.op.slice(5))}`;
    if (step.op === 'quality') return t('step.quality', view.states[group.last].quality);
    if (step.op === 'reveal') return t('step.reveal') + (used ? ` · ${used}` : '');
    if (['reveal-pick', 'reveal-reroll', 'reforge'].includes(step.op)) return t(`step.${step.op}`);
    return n > 1 ? `${num(n, 0)} × ${used}` : used || t('step.rune');
  }
  const line = mod => mod.missing ? t('view.missing') : mod.forgemark ? forgeLabel(mod) : mod.unrevealed ? t('mod.unrevealed') : rolledWithRange(mod);
  // A modifier a Fracturing Orb locked: the same line, now Fractured.
  const fracturedNow = (change, state) => Boolean(state.mods[change.index].fractured) && !change.old.fractured;
  // In the list only what came and went (struck through); the card has the
  // rest.
  function changeLines(first, last) {
    const changes = changesOver(view, first, last), after = view.states[last];
    const locked = changes.changed.filter(c => fracturedNow(c, after)), rolls = changes.changed.length - locked.length;
    return [
      ...changes.added.map(i => ['added', line(after.mods[i])]),
      ...(changes.enchant ? [['added', line(after.enchant)]] : []),
      ...changes.removed.map(mod => ['gone', line(mod)]),
      ...locked.map(c => ['fractured', `Fractured · ${line(after.mods[c.index])}`]),
      ...(rolls ? [['', t('step.changed', rolls)]] : []),
    ];
  }

  // The rows of the list: a group is one row until it is unfolded.
  function rows() {
    const out = [];
    for (const group of groups) {
      const single = group.first === group.last;
      out.push({ ...group, group: !single });
      if (!single && open.has(group.first)) for (let i = group.first; i <= group.last; i++) out.push({ first: i, last: i, inside: true });
    }
    return out;
  }
  // Where ‹ and › stop: an unfolded group's steps, else its last one.
  const stops = () => [0, ...rows().filter(r => !(r.group && open.has(r.first))).map(r => r.last)];

  function renderList() {
    const list = $('viewer-list');
    const start = element('li');
    const first = element('button', undefined, 'viewer-row');
    first.append(element('span', '0', 'viewer-n'), element('span', t('view.start'), 'viewer-what'));
    first.setAttribute('aria-pressed', String(at === 0)); first.onclick = () => go(0);
    start.append(first);
    list.replaceChildren(start, ...rows().map(row => {
      const li = element('li', undefined, row.inside ? 'inside' : ''), button = element('button', undefined, 'viewer-row');
      const what = element('span', undefined, 'viewer-what'), step = view.steps[row.last - 1];
      const name = element('span', stepName(row), 'viewer-name');
      const icon = step.use[0] && ui.iconOf(step.use[0].id);
      if (icon) name.prepend(icon);
      what.append(name);
      if (!(row.group && open.has(row.first))) for (const [kind, text] of changeLines(row.first, row.last)) what.append(element('small', text, kind));
      if (step.note) what.append(element('small', step.note, 'viewer-remark'));
      button.append(element('span', row.first === row.last ? String(row.first) : `${row.first}–${row.last}`, 'viewer-n'), what);
      button.setAttribute('aria-pressed', String(at === row.last && !(row.group && open.has(row.first))));
      button.onclick = () => go(row.last);
      li.append(button);
      if (row.group) {
        const fold = element('button', open.has(row.first) ? '▾' : '▸', 'viewer-fold');
        fold.title = t(open.has(row.first) ? 'view.fold' : 'view.unfold'); fold.setAttribute('aria-label', fold.title);
        fold.onclick = () => { if (open.has(row.first)) open.delete(row.first); else open.add(row.first); render(); };
        li.append(fold);
      }
      return li;
    }));
    list.querySelector('[aria-pressed="true"]')?.scrollIntoView({ block: 'nearest' });
  }

  function renderCard() {
    const state = view.states[at], card = $('viewer-card'), row = rows().find(r => r.last === at && !(r.group && open.has(r.first)));
    const changes = at ? changesOver(view, row?.first || at, at) : null;
    card.className = `item-card ${state.rarity}${state.corrupted ? ' corrupted' : ''}${state.sanctified ? ' sanctified' : ''}`;
    const heading = element('div', undefined, 'item-heading');
    heading.append(element('span', state.rarity), element('h2', state.baseName), element('p', ui.classOf(state)));
    const props = element('div', undefined, 'item-props'), runeLines = element('div', undefined, 'item-runes'), mods = element('div', undefined, 'viewer-mods');
    ui.renderProps(state, props, runeLines);
    const flagged = (node, text) => { node.classList.add('stepped'); node.querySelector('.mod-side')?.append(element('span', text, 'mod-flag')); };
    if (state.enchant) {
      const enchant = element('div', undefined, 'item-enchant');
      enchant.append(element('p', line(state.enchant), 'mod-value'));
      if (changes?.enchant) enchant.classList.add('stepped');
      mods.append(enchant);
    }
    let side = '';
    const order = state.mods.map((mod, index) => ({ mod, index })).sort((a, b) => (a.mod.affix === 'Suffix') - (b.mod.affix === 'Suffix'));
    for (const { mod, index } of order) {
      const node = element('div', undefined, `item-mod ${modClasses(mod)}${mod.missing ? ' retired' : ''}`);
      node.append(element('span', mod.affix !== side ? mod.affix : '', 'mod-side'), element('p', line(mod), 'mod-value'),
        element('span', !mod.forgemark && isCrafted(mod) ? 'C' : mod.missing && mod.tier === '?' ? '' : tierTag(mod), 'mod-tier'));
      node.title = mod.name || '';
      side = mod.affix;
      const changed = changes?.changed.find(c => c.index === index);
      if (changes?.added.includes(index)) flagged(node, t('mod.flag.new'));
      else if (changed) flagged(node, fracturedNow(changed, state) ? 'Fractured' : t('mod.flag.changed'));
      mods.append(node);
    }
    for (const mod of changes?.removed || []) {
      const node = element('div', undefined, 'item-gone'), name = element('span', mod.affix, 'mod-side');
      name.append(element('span', t('mod.flag.removed'), 'mod-flag'));
      node.append(name, element('p', line(mod), 'mod-value'), element('span', mod.missing ? '' : isCrafted(mod) ? 'C' : tierTag(mod), 'mod-tier'));
      mods.append(node);
    }
    if (!state.mods.length) mods.append(element('p', t('view.start'), 'empty-item'));
    if (state.reveal) {
      const box = element('div', undefined, 'viewer-choices');
      box.append(element('strong', t(state.reveal.rerolled ? 'step.reveal-reroll' : 'step.reveal')),
        ...state.reveal.choices.map(mod => element('p', `${mod.affix[0]}${mod.missing ? '' : mod.tier} · ${line(mod)}`)));
      mods.append(box);
    }
    card.replaceChildren(heading, props, runeLines, mods);
    if (state.corrupted || state.sanctified) card.append(element('p', state.sanctified ? 'Sanctified' : 'Corrupted', 'item-state'));
    const list = stops(), place = list.indexOf(at);
    $('viewer-prev').disabled = place <= 0; $('viewer-next').disabled = place < 0 || place >= list.length - 1;
    $('viewer-at').textContent = at ? t('view.at', at, view.steps.length) : t('view.start');
    const note = at ? view.steps[at - 1].note : '';
    $('viewer-note').hidden = Boolean(edit) || !note; $('viewer-note').textContent = note;
    $('viewer-note-field').hidden = !edit || !at;
    if (edit && at) $('viewer-note-input').value = note;
  }

  function renderHead() {
    const start = view.states[0];
    $('viewer-title').textContent = edit ? t('share.title') : about.name;
    $('viewer-meta').textContent = [about.author, start.baseName, `Item Level ${start.ilvl}`, start.quality ? `Quality ${start.quality}%` : '',
      start.sockets ? t('view.sockets', start.sockets) : '', t('lib.steps', view.steps.length), view.game ? t('view.game', view.game) : t('view.gameUnknown')].filter(Boolean).join(' · ');
    const now = ui.gameNow(), older = olderPatch(view.game, now);
    $('viewer-older').hidden = !older;
    if (older) $('viewer-older').textContent = t('view.older', patchOf(view.game), patchOf(now));
  }

  function renderCost() {
    const cost = ui.costOf(view);
    $('viewer-total').textContent = cost.total;
    $('viewer-breakdown').replaceChildren(...cost.rows.map(text => element('li', text)));
    $('viewer-cost-hint').textContent = [t('view.costHint'), view.attempt > 1 ? t('view.attempts', view.attempt) : ''].filter(Boolean).join(' ');
  }

  function render() { renderList(); renderCard(); }
  function go(step) { at = step; render(); }
  function move(by) {
    const list = stops(), place = list.indexOf(at);
    // Standing inside a group that was folded again: on to the nearest stop.
    const next = place < 0 ? (by > 0 ? list.find(s => s > at) : list.findLast(s => s < at)) : list[place + by];
    if (next !== undefined) go(next);
  }
  $('viewer-prev').onclick = () => move(-1);
  $('viewer-next').onclick = () => move(1);
  dialog.addEventListener('keydown', event => {
    if (event.target.matches('input, textarea')) return;
    if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') { event.preventDefault(); move(-1); }
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') { event.preventDefault(); move(1); }
  });
  $('viewer-close').onclick = () => dialog.close();
  dialog.addEventListener('close', () => { const wrote = edit; view = null; edit = null; if (wrote) wrote.closed(); else ui.closed?.(); });

  // The author's texts: kept as they are typed, the list follows when a note
  // is done.
  function field(id, max, set) {
    const input = $(id); input.maxLength = max;
    input.oninput = () => { if (edit) { set(input.value); renderReason(); } };
  }
  field('share-name', limits.name, value => edit.set({ name: value }));
  field('share-description', limits.description, value => edit.set({ description: value }));
  field('viewer-note-input', limits.note, value => { view.steps[at - 1].note = value; edit.note(at, value); });
  $('viewer-note-input').onchange = () => { if (edit) { groups = groupSteps(view.steps); renderList(); } };
  $('viewer-note-input').onkeydown = event => { if (event.key === 'Enter') { event.preventDefault(); $('viewer-note-input').blur(); } };
  function renderReason() {
    const reason = edit.reason();
    $('share-reason').textContent = reason.text; $('share-reason').classList.toggle('error', Boolean(reason.error));
    $('share-connect').hidden = !reason.connect;
    $('share-send').disabled = !reason.ready; $('share-send').textContent = reason.label;
  }

  $('share-send').onclick = () => edit?.send();
  $('share-connect').onclick = () => edit?.connect();

  return {
    // show opens a craft for reading. author and texts are the reader's side
    // of it, foot what can be done with it (community.mjs); editing is { set,
    // note, reason, send, connect, closed } when it is being written up (see
    // app.mjs).
    show(craft, { name = '', description = '', author = '', foot = null, editing = null } = {}) {
      view = craft; edit = editing; groups = groupSteps(view.steps); open = new Set();
      at = view.steps.length;
      about = { name, author };
      $('viewer-description').hidden = Boolean(edit) || !description; $('viewer-description').textContent = description;
      $('share-form').hidden = $('share-foot').hidden = !edit;
      $('reader-foot').hidden = !foot; $('reader-foot').replaceChildren(...(foot ? [foot] : []));
      if (edit) { $('share-name').value = name; $('share-description').value = description; renderReason(); }
      renderHead(); renderCost(); render();
      if (!dialog.open) dialog.showModal();
      $(edit && !name ? 'share-name' : 'viewer-next').focus();
      renderList();
    },
    // Prices or the language changed while it is open.
    refresh() { if (view) { renderHead(); renderCost(); render(); if (edit) renderReason(); } },
    // Only the line under the form (an answer came, the account changed).
    say() { if (edit) renderReason(); },
    close() { dialog.close(); },
  };
}
