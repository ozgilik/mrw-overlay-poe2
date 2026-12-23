import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile, writeFile } from 'node:fs/promises';
import { createItem, rolledText, setCraftRules, mergeRules, supported, currencyReason, applyCurrency } from '../public/craft/engine.mjs';
import { applicable, specialReason, applySpecial, startReveal, revealChoice, rerollReveal, unrevealedIndex } from '../public/craft/special.mjs';
import { withBloodmarks, forgeReason, markable, applyMark, forgemarks, reforge, tierTag } from '../public/craft/forgemark.mjs';
import { catalystRules } from '../public/craft/catalyst.mjs';
import { corrupt, sanctify } from '../public/craft/corrupt.mjs';
import { recordMod, recordMarks } from '../public/craft/steps.mjs';
import { buildDoc, readDoc, groupSteps, changesOver, usedOver, textReason, cleanText, validGame, patchOf, olderPatch, limits } from '../public/craft/sharedoc.mjs';
import { modsNamed } from '../public/craft/community.mjs';
import { setLang } from '../public/craft/i18n.mjs';
setLang('en');

const samplesURL = new URL('../../internal/publiccraft/testdata/samples.json', import.meta.url);
const json = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url)));
const craftRules = await json('craft-rules.json');
setCraftRules(craftRules);
const rules = { ...(await json('currency-rules.source.json')), ...catalystRules() };
const specials = mergeRules((await json('special-currencies.json')).rules, craftRules.specials);
const page = async name => withBloodmarks(await json(`${name}.mods.json`), craftRules.bloodmarks);
const seeded = seed => () => {
  seed = (seed + 0x6D2B79F5) | 0;
  let x = Math.imul(seed ^ (seed >>> 15), 1 | seed);
  x = (x + Math.imul(x ^ (x >>> 7), 61 | x)) ^ x;
  return ((x ^ (x >>> 14)) >>> 0) / 2 ** 32;
};

// The page's own snapshot (app.mjs), for an item outside the page.
const snapshot = s => ({ base: s.base, baseName: 'Test Base', quality: s.quality || 0, catalyst: s.catalyst ? `${s.catalyst.id}:${s.catalyst.quality}` : '',
  rarity: s.rarity, ilvl: s.ilvl, runes: (s.runes || []).join(','), sockets: s.sockets || 0, runeStats: '', ...recordMarks(s), mods: s.mods.map(recordMod) });

// walk crafts an item from empty with whatever can be used, as the page
// records it, and keeps the real items beside the steps.
function walk(data, random, { ilvl = 82, length = 14 } = {}) {
  let item = { ...createItem(data.page), ilvl, sockets: 1, runes: [''] };
  const history = [], items = [item];
  const step = (next, usages, op) => {
    history.unshift({ time: 'x', label: 'x', ...(op ? { op } : {}), usages: usages.map(([id, quantity = 1]) => ({ id, name: id, quantity, unit_ex: 1 })), before: snapshot(item), after: snapshot(next) });
    item = next; items.push(item);
  };
  const orbs = Object.entries(rules).filter(([id]) => supported(id) && id !== 'vaal-orb');
  const extra = Object.entries(specials).filter(([, r]) => applicable(r, data));
  for (let i = 0; i < length; i++) {
    const moves = [];
    if (item.reveal) moves.push(() => item.reveal.echo && !item.reveal.rerolled && random() < .5 ? step(rerollReveal(item, data, random), [], 'reveal-reroll') : step(revealChoice(item, 0), [], 'reveal-pick'));
    else {
      for (const [id, rule] of orbs) if (!currencyReason(item, data, id, rule)) moves.push(() => step(applyCurrency(item, data, id, rule, random), [[id]]));
      for (const [id, rule] of extra) {
        if (rule.operation === 'forge') { if (!forgeReason(item, data, rule)) moves.push(() => step(applyMark(item, data, rule, markable(item, data, rule)[0]), [[id]])); }
        else if (!specialReason(item, data, rule)) moves.push(() => step(applySpecial(item, data, rule, random), [[id]]));
      }
      if (unrevealedIndex(item) >= 0) moves.push(...Array(8).fill(() => step(startReveal(item, data, { echo: true }, random), [['omen-of-abyssal-echoes']], 'reveal')));
      if (forgemarks(item).length) moves.push(...Array(8).fill(() => step(reforge(item, data, random), [], 'reforge')));
      if (item.sockets && !item.runes[0]) moves.push(() => step({ ...item, runes: ['astrids-creativity'], craftedLimit: 2 }, [['astrids-creativity']], 'rune'));
    }
    if (!moves.length) break;
    try { moves[Math.floor(random() * moves.length)](); } catch { /* nothing left to roll */ }
  }
  if (item.reveal) step(revealChoice(item, 0), [], 'reveal-pick');
  if (item.mods.length && random() < .6) {
    const done = corrupt(item, data, { classId: 'wand', quality: 0, sockets: 1, maxSockets: 2 }, random);
    step(done.item, [['vaal-orb']], `vaal-${done.outcome}`);
  } else if (item.rarity === 'Rare' && item.mods.some(m => !m.fractured && !m.unrevealed)) {
    step(sanctify(item, random), [['divine'], ['omen-of-sanctification']]);
  }
  return { item, history, items };
}
const build = (craft, extra = {}) => JSON.parse(JSON.stringify(buildDoc({ ...craft, baseCost: extra.baseCost ?? null },
  { baseName: 'Test Base', attempt: 2, game: '1.0.0c', built: '2026-12-23T09:15:01Z', notes: extra.notes || {} })));

const seen = mod => [mod.affix, mod.name, mod.forgemark ? '' : rolledText(mod), String(tierTag(mod)), mod.pool,
  ...['desecrated', 'fractured', 'crafted', 'forged', 'unrevealed'].map(k => Boolean(mod[k])), mod.forgemark?.mark || '', mod.forgemark?.was ? rolledText(mod.forgemark.was) : ''].join('|');

const crafts = [];
{
  const random = seeded(11);
  for (const name of ['Wands', 'Body_Armours_int', 'Bows', 'Rings', 'Belts']) {
    const data = await page(name);
    for (let i = 0; i < 30; i++) crafts.push({ data, craft: walk(data, random, { ilvl: i % 3 ? 82 : 35 }) });
  }
}

test('a shared craft shows the reader every item the author had', () => {
  let steps = 0;
  for (const { data, craft } of crafts) {
    if (!craft.history.length) continue;
    const view = readDoc(build(craft), data);
    assert.equal(view.states.length, craft.items.length);
    craft.items.forEach((item, i) => {
      const state = view.states[i];
      assert.deepEqual(state.mods.map(seen), item.mods.map(seen));
      assert.equal(state.rarity, item.rarity);
      assert.equal(state.ilvl, item.ilvl);
      assert.deepEqual([Boolean(state.corrupted), Boolean(state.sanctified), state.sockets, state.catalyst?.quality || 0],
        [Boolean(item.corrupted), Boolean(item.sanctified), item.sockets || 0, item.catalyst?.quality || 0]);
      assert.equal(state.enchant ? seen(state.enchant) : '', item.enchant ? seen(item.enchant) : '');
      assert.deepEqual((state.reveal?.choices || []).map(seen), (item.reveal?.choices || []).map(seen));
      steps++;
    });
  }
  assert.ok(steps > 1000, `${steps} steps compared`);
});

// Every place a document can have something in, as "steps[].item.mods[].id".
function paths(value, at = '', out = new Set()) {
  if (Array.isArray(value)) value.forEach(v => paths(v, `${at}[]`, out));
  else if (value && typeof value === 'object') for (const [k, v] of Object.entries(value)) { out.add(`${at}.${k}`); paths(v, `${at}.${k}`, out); }
  return out;
}
const kinds = doc => new Set([...paths(doc), ...doc.steps.filter(s => s.op).map(s => `op ${s.op}`)]);

// The Go side reads the samples (internal/publiccraft). They hold one of each
// thing the page can write; when it learns to write another, this fails until
// they are written again: UPDATE_SAMPLES=1 node --test scripts/craft-share-doc.test.mjs
test('the samples the Go side is tested with hold all a craft can', async () => {
  const docs = crafts.filter(c => c.craft.history.length).map(({ craft }, i) => build(craft, i % 2 ? { baseCost: 2.5, notes: { 1: 'Any prefix will do' } } : {}));
  if (process.env.UPDATE_SAMPLES) {
    const picked = [], have = new Set();
    for (const doc of docs) {
      const more = [...kinds(doc)].filter(k => !have.has(k));
      if (more.length) { picked.push(doc); more.forEach(k => have.add(k)); }
    }
    await writeFile(samplesURL, JSON.stringify(picked) + '\n');
  }
  const have = new Set(JSON.parse(await readFile(samplesURL)).flatMap(doc => [...kinds(doc)]));
  assert.deepEqual([...new Set(docs.flatMap(doc => [...kinds(doc)]))].filter(k => !have.has(k)), []);
});

test('nothing of the author\'s language, prices or clock is in it', () => {
  const { craft } = crafts.find(c => c.craft.history.length > 5);
  const text = JSON.stringify(build(craft));
  for (const word of ['label', 'time', 'unit_ex', 'name', 'price', 'before']) assert.ok(!text.includes(`"${word}"`), word);
});

test('a modifier the reader\'s game version lacks keeps its place', () => {
  const { data, craft } = crafts.find(c => c.craft.item.mods.length > 2 && c.craft.item.mods.every(m => !m.unrevealed));
  const doc = build(craft), last = doc.steps.at(-1).item;
  last.mods[1].id = 'RemovedByPatch1';
  const state = readDoc(doc, data).states.at(-1);
  assert.equal(state.mods.length, last.mods.length);
  assert.deepEqual([state.mods[1].missing, state.mods[1].affix, state.mods[1].tier], [true, last.mods[1].side, last.mods[1].tier ?? '?']);
  assert.ok(!state.mods[0].missing);
});

test('the same currency in a row is one line, a note stands alone', () => {
  const use = (id, extra = {}) => ({ op: '', use: [{ id, n: 1 }], note: '', ...extra });
  const steps = [use('transmute'), use('chaos'), use('chaos'), use('chaos', { note: 'got it' }), use('chaos'),
    { op: 'reveal-pick', use: [], note: '' }, { op: 'reveal-pick', use: [], note: '' }, use('chaos', { use: [{ id: 'chaos', n: 1 }, { id: 'omen-of-whittling', n: 1 }] })];
  assert.deepEqual(groupSteps(steps).map(g => [g.first, g.last]), [[1, 1], [2, 3], [4, 4], [5, 5], [6, 6], [7, 7], [8, 8]]);
  assert.deepEqual(usedOver(steps), [{ id: 'transmute', n: 1 }, { id: 'chaos', n: 5 }, { id: 'omen-of-whittling', n: 1 }]);
});

test('a group shows what its steps changed together', () => {
  const { data, craft } = crafts.find(c => c.craft.items.length > 6);
  const view = readDoc(build(craft), data), n = view.steps.length;
  const all = changesOver(view, 1, n);
  assert.equal(all.added.length, view.states[n].mods.length);
  assert.deepEqual(all.removed, []);
});

test('a search text finds the modifiers it names, whatever their rolls', async () => {
  const rows = (await page('Wands')).mods, texts = ids => [...new Set(rows.filter(m => ids.includes(m.source_id)).map(m => m.text.replace(/\([^()]*\)/g, '#')))];
  assert.ok(texts(modsNamed(rows, 'level spell')).every(line => /Level/i.test(line) && /Spell/i.test(line)));
  assert.ok(modsNamed(rows, 'LEVEL spell skills').length > 0);
  assert.deepEqual(modsNamed(rows, 'nothing like this'), []);
  // One letter would name nearly all of them.
  assert.deepEqual(modsNamed(rows, 'a'), []);
  assert.deepEqual(modsNamed(rows, '  '), []);
});

test('a craft is old when its patch is, whatever the hotfix', () => {
  for (const [game, now, old] of [['1.0.0', '1.1.0', true], ['0.5.5h', '1.0.0', true], ['1.9.0c', '1.10.0', true], ['1.0.0', '1.0.0c', false], ['1.0.0c', '1.0.0', false],
    ['1.1.0', '1.0.0c', false], ['', '1.0.0', false], ['1.0.0', '', false]]) assert.equal(olderPatch(game, now), old, `${game} on ${now}`);
  assert.equal(patchOf('1.0.0c'), '1.0.0');
  for (const bad of ['1.0', 'latest', '1.0.0cd', undefined, null, 1]) assert.equal(validGame(bad), false);
});

test('texts are kept short, on one line and without addresses', () => {
  assert.equal(cleanText('  one\ntwo\u2028three  '), 'one two three');
  assert.equal(textReason('a'.repeat(41), limits.name), 'long');
  assert.equal(textReason('ş'.repeat(40), limits.name), '');
  for (const text of ['https://x.y', 'see WWW.example', 'discord.gg/abc', 'my-shop.store']) assert.equal(textReason(text, 200), 'link', text);
  for (const text of ['Annul, then Exalt.Good odds', 'T1.5 is fine', '2.5 div base', '']) assert.equal(textReason(text, 200), '', text);
});
