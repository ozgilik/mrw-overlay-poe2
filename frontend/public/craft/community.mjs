// The shared crafts: a list to search by item class, affix, name or author,
// the player's saved ones and own ones, and what can be done with a craft
// once it is open (save, try its base, report, take it off again).
//
// The page gives what only it knows (ui): the app's service, the data of the
// classes, prices, and how to start a craft.
import { t, num } from './i18n.mjs';
import { tierTag } from './forgemark.mjs';
import { isCrafted } from './engine.mjs';
import { rolledWithRange, forgeLabel, modClasses } from './modline.mjs';
import { readItem, readDoc, olderPatch, patchOf } from './sharedoc.mjs';

const $ = id => document.getElementById(id);
const pageSize = 24, maxMods = 3000;

// The modifiers of a class that a search text names: every word is in the
// line or the modifier's name. Rolls are left out of the line ("#% to Fire").
export function modsNamed(rows, text) {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.join('').length < 2) return [];
  const plain = row => `${row.text.replace(/\([^()]*\)/g, '#')} ${row.name}`.toLowerCase();
  return [...new Set(rows.filter(row => { const line = plain(row); return words.every(w => line.includes(w)); }).map(row => row.source_id))].slice(0, maxMods);
}

export function createCommunity(ui) {
  const { element, server } = ui, dialog = $('community');
  let only = '', page = 0, list = [], ended = false, asked = 0, typing = 0;

  const query = async () => {
    const cls = ui.classes().find(c => c.id === $('com-class').value), text = $('com-text').value.trim().slice(0, 60);
    const pages = cls ? cls.variants.map(v => v.page) : [];
    const rows = cls && text ? (await Promise.all(pages.map(p => ui.load(p)))).flatMap(data => data.mods) : [];
    return { text, mods: modsNamed(rows, text), pages, only, page, game: ui.gameNow() };
  };

  function say(text, error = false) { $('com-status').textContent = text; $('com-status').classList.toggle('error', error); $('com-status').hidden = !text; }

  // search asks for the first page again, more for the next one. An answer
  // that a later question overtook is dropped.
  async function ask(next = false) {
    const mine = ++asked;
    page = next ? page + 1 : 0;
    if (!next) { list = []; ended = false; $('com-list').replaceChildren(); }
    $('com-more').hidden = true; say(t('com.loading'));
    try {
      const found = await server('search', await query());
      if (mine !== asked) return;
      // The classes of the page, for the names of their modifiers.
      const data = new Map(await Promise.all([...new Set(found.map(l => l.page))].map(async p => [p, ui.knows(p) ? await ui.load(p) : { mods: [] }])));
      if (mine !== asked) return;
      list = [...list, ...found]; ended = found.length < pageSize;
      $('com-list').append(...found.map(l => card(l, data.get(l.page))));
      say(list.length ? '' : t(only === 'saved' ? 'com.emptySaved' : only === 'own' ? 'com.emptyOwn' : 'com.empty'));
      $('com-more').hidden = ended;
    } catch (error) {
      if (mine !== asked) return;
      if (next) page--;
      say(t('com.failed', error.message), true);
      $('com-more').hidden = !next;
    }
  }

  function card(listing, data) {
    const button = element('button', undefined, 'com-card'); button.type = 'button';
    const item = readItem(listing.item, data, { page: listing.page, base: listing.base, ilvl: listing.ilvl });
    const head = element('span', undefined, 'com-name');
    head.append(element('strong', listing.name));
    if (listing.own) head.append(element('em', t('com.own'), 'lib-tag share'));
    if (listing.hidden) head.append(element('em', t('com.hidden'), 'lib-tag lock'));
    const mods = element('span', undefined, 'com-mods');
    if (item.enchant) mods.append(element('span', rolledWithRange(item.enchant), 'com-enchant'));
    for (const mod of [...item.mods].sort((a, b) => (a.affix === 'Suffix') - (b.affix === 'Suffix'))) {
      const line = element('span', undefined, `item-mod ${modClasses(mod)}`);
      line.append(element('span', mod.missing ? t('view.missing') : mod.forgemark ? forgeLabel(mod) : mod.unrevealed ? t('mod.unrevealed') : rolledWithRange(mod), 'mod-value'),
        element('span', mod.missing ? '' : isCrafted(mod) ? 'C' : tierTag(mod), 'mod-tier'));
      mods.append(line);
    }
    const foot = element('span', undefined, 'com-foot'), older = olderPatch(listing.game, ui.gameNow());
    const game = element('span', listing.game || '?', `com-game${older ? ' older' : ''}`);
    game.title = older ? t('view.older', patchOf(listing.game), patchOf(ui.gameNow())) : listing.game ? t('view.game', listing.game) : t('view.gameUnknown');
    foot.append(element('span', [t('lib.steps', listing.steps), ui.costOf({ steps: [{ use: listing.use }], baseCost: listing.base_cost ?? null }).short].join(' · ')),
      game, element('span', `${listing.saved ? '★' : '☆'} ${num(listing.saves, 0)}`, `com-saves${listing.saved ? ' on' : ''}`));
    button.append(head, element('small', [listing.author, listing.base, item.corrupted ? 'Corrupted' : '', item.sanctified ? 'Sanctified' : ''].filter(Boolean).join(' · ')), mods, foot);
    button.onclick = () => void open(listing, button);
    return button;
  }

  async function open(listing, button) {
    button.disabled = true;
    try {
      const { listing: fresh, document: text } = await server('open', listing.id);
      if (!ui.knows(fresh.page)) throw new Error(t('com.unknownClass'));
      const doc = JSON.parse(text);
      ui.show(readDoc(doc, await ui.load(doc.page)), { name: fresh.name, description: fresh.description, author: fresh.author, foot: actions(fresh, doc) });
    } catch (error) { say(t('com.failed', error.message), true); }
    button.disabled = false;
  }

  // The buttons under an open craft.
  function actions(listing, doc) {
    const foot = element('div', undefined, 'reader-actions'), note = element('p');
    const act = (label, run, className = '') => {
      const button = element('button', label, className); button.type = 'button';
      button.onclick = async () => {
        button.disabled = true;
        try { await run(button); note.textContent = ''; } catch (error) { note.textContent = t('com.failed', error.message); note.className = 'error'; }
        button.disabled = false;
      };
      return button;
    };
    const saveText = () => `${listing.saved ? '★' : '☆'} ${t(listing.saved ? 'read.saved' : 'read.save')} · ${num(listing.saves, 0)}`;
    const save = act(saveText(), async button => {
      listing.saves = await server('save', listing.id, !listing.saved);
      listing.saved = !listing.saved; button.textContent = saveText(); changed = true;
    });
    const tryIt = act(t('read.try'), async () => { ui.close(); dialog.close(); await ui.start(doc); });
    foot.append(note, save, tryIt);
    if (listing.own) {
      // Asked twice, like deleting a saved craft.
      const remove = act(t('read.remove'), async button => {
        if (!button.dataset.armed) {
          button.dataset.armed = '1'; button.textContent = t('lib.confirmDelete');
          setTimeout(() => { delete button.dataset.armed; button.textContent = t('read.remove'); }, 3000);
          return;
        }
        await server('remove', listing.id);
        ui.removed(listing.id); changed = true; ui.close();
      });
      foot.append(remove);
    } else {
      const reason = element('select'); reason.hidden = true; reason.setAttribute('aria-label', t('read.report'));
      reason.append(new Option(t('read.reason'), ''), ...['spam', 'offensive', 'broken', 'other'].map(r => new Option(t(`read.reason.${r}`), r)));
      const report = element('button', t('read.report')); report.type = 'button';
      report.onclick = () => { reason.hidden = false; report.hidden = true; reason.focus(); };
      reason.onchange = async () => {
        if (!reason.value) return;
        reason.disabled = true;
        try { await server('report', listing.id, reason.value); note.textContent = t('read.reported'); note.className = ''; reason.hidden = true; }
        catch (error) { note.textContent = t('com.failed', error.message); note.className = 'error'; reason.disabled = false; }
      };
      foot.append(reason, report);
    }
    return foot;
  }

  // Something changed while a craft was open: the list is asked for again.
  let changed = false;
  function reader() { if (changed && dialog.open) { changed = false; void ask(); } }

  function renderBar() {
    const chosen = $('com-class').value;
    $('com-class').replaceChildren(new Option(t('com.all'), ''), ...ui.classes().map(c => new Option(c.itemClass, c.id)));
    $('com-class').value = chosen;
    for (const tab of dialog.querySelectorAll('[data-only]')) tab.setAttribute('aria-pressed', String(tab.dataset.only === only));
    $('com-hint').hidden = Boolean($('com-class').value);
  }
  $('com-class').onchange = () => { renderBar(); void ask(); };
  $('com-text').oninput = () => { clearTimeout(typing); typing = setTimeout(() => void ask(), 350); };
  for (const tab of dialog.querySelectorAll('[data-only]')) tab.onclick = () => { only = tab.dataset.only; renderBar(); void ask(); };
  $('com-more').onclick = () => void ask(true);
  $('com-close').onclick = () => dialog.close();
  dialog.addEventListener('close', () => { asked++; clearTimeout(typing); });

  return {
    open() { renderBar(); if (!dialog.open) dialog.showModal(); void ask(); $('com-text').focus(); },
    // An opened craft was closed again.
    reader,
    // Prices or the language changed.
    refresh() { if (dialog.open) { renderBar(); void ask(); } },
  };
}
