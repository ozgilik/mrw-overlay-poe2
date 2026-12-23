import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createItem, setRarity, manualAdd, rolledText, count, setCraftRules, mergeRules, isCrafted, supported, currencyReason, applyCurrency } from '../public/craft/engine.mjs';
import { applicable, specialReason, applySpecial, startReveal, revealChoice, rerollReveal, unrevealedIndex } from '../public/craft/special.mjs';
import { withBloodmarks, forgeReason, markable, applyMark, forgemarks, reforge, tierTag } from '../public/craft/forgemark.mjs';
import { corrupt, sanctify } from '../public/craft/corrupt.mjs';
import { recordMod, recordMarks, restoreMod } from '../public/craft/steps.mjs';
import { newShare, parseShare, attemptOf, nextAttempt, isBlank, changeKind, orbSockets } from '../public/craft/share.mjs';
import { qualityOrb } from '../public/craft/infuser.mjs';
import { entryFor, sameCraft, addEntry, parseLibrary } from '../public/craft/library.mjs';
import { baseCostOf, withBase } from '../public/craft/ledger.mjs';
import { setLang } from '../public/craft/i18n.mjs';
setLang('en');

const json = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url)));
const craftRules = await json('craft-rules.json');
setCraftRules(craftRules);
const rules = await json('currency-rules.source.json');
const specials = mergeRules((await json('special-currencies.json')).rules, craftRules.specials);
const page = async name => withBloodmarks(await json(`${name}.mods.json`), craftRules.bloodmarks);
const seeded = seed => () => {
  seed = (seed + 0x6D2B79F5) | 0;
  let x = Math.imul(seed ^ (seed >>> 15), 1 | seed);
  x = (x + Math.imul(x ^ (x >>> 7), 61 | x)) ^ x;
  return ((x ^ (x >>> 14)) >>> 0) / 2 ** 32;
};

// What a player sees of a modifier, whichever way it was made.
const seen = mod => JSON.stringify([mod.affix, mod.name, rolledText(mod), String(tierTag(mod)), mod.pool, mod.values,
  Boolean(isCrafted(mod)), ...['desecrated', 'fractured', 'crafted', 'forged', 'unrevealed'].map(k => Boolean(mod[k])),
  mod.forgemark && [mod.forgemark.mark, mod.forgemark.minimum, mod.forgemark.vial, mod.forgemark.was && rolledText(mod.forgemark.was)]]);
// The record as it is after being written out and read again.
const written = value => JSON.parse(JSON.stringify(value));

test('a recorded step shows the item again, whatever currency made it', async () => {
  const random = seeded(7), met = new Set();
  const same = (item, data) => {
    for (const mod of item.mods) {
      assert.equal(seen(restoreMod(written(recordMod(mod)), data)), seen(mod));
      if (isCrafted(mod)) met.add('crafted');
      for (const k of ['desecrated', 'fractured', 'forged', 'unrevealed', 'forgemark']) if (mod[k]) met.add(k);
      if (mod.forgemark?.was) met.add('was');
    }
    const marks = written(recordMarks(item));
    assert.deepEqual([Boolean(marks.corrupted), Boolean(marks.sanctified)], [Boolean(item.corrupted), Boolean(item.sanctified)]);
    if (item.enchant) { assert.equal(seen(restoreMod(marks.enchant, data)), seen(item.enchant)); met.add('enchant'); }
    if (item.reveal) {
      assert.deepEqual(marks.reveal.choices.map(m => seen(restoreMod(m, data))), item.reveal.choices.map(seen));
      met.add('reveal');
    }
  };
  for (const name of ['Wands', 'Body_Armours_int', 'Bows', 'Rings', 'Quivers']) {
    const data = await page(name);
    const orbs = Object.entries(rules).filter(([id]) => supported(id) && id !== 'vaal-orb');
    const extra = Object.entries(specials).filter(([, r]) => applicable(r, data));
    for (let run = 0; run < 60; run++) {
      // The Sanguar currencies (a Forgemark that raises a tier) need a low level.
      let item = { ...createItem(name), ilvl: run % 3 ? 82 : 35 };
      for (let step = 0; step < 14; step++) {
        const moves = [];
        if (item.reveal) moves.push(() => item.reveal.echo && !item.reveal.rerolled && random() < .5 ? rerollReveal(item, data, random) : revealChoice(item, 0));
        else {
          for (const [id, rule] of orbs) if (!currencyReason(item, data, id, rule)) moves.push(() => applyCurrency(item, data, id, rule, random));
          for (const [, rule] of extra) {
            if (rule.operation === 'forge') {
              if (!forgeReason(item, data, rule)) moves.push(() => applyMark(item, data, rule, markable(item, data, rule)[0]));
            } else if (!specialReason(item, data, rule)) moves.push(() => applySpecial(item, data, rule, random));
          }
          if (unrevealedIndex(item) >= 0) moves.push(...Array(6).fill(() => startReveal(item, data, { echo: true }, random)));
          if (forgemarks(item).length) moves.push(...Array(6).fill(() => reforge(item, data, random)));
        }
        if (!moves.length) break;
        let next;
        try { next = moves[Math.floor(random() * moves.length)](); } catch { continue; } // nothing left to roll
        item = next;
        same(item, data);
      }
      if (item.reveal || !item.mods.length) continue;
      const mods = item.mods.length;
      if (run % 2) same(corrupt(item, data, { classId: 'wand', quality: 20 }, random).item, data);
      else if (item.rarity === 'Rare' && item.mods.some(m => !m.fractured && !m.unrevealed)) same(sanctify(item, random), data);
      assert.equal(item.mods.length, mods);
    }
  }
  // The walk went through every kind of modifier there is a mark for.
  assert.deepEqual([...met].sort(), ['crafted', 'desecrated', 'enchant', 'forged', 'forgemark', 'fractured', 'reveal', 'unrevealed', 'was']);
});

test('a skill level Sanctify raised is in the record', async () => {
  const data = await page('Wands');
  const row = data.mods.find(m => !m.ranges.length && /^\+\d+ to Level of all .*Skills$/.test(m.text) && m.pool === 'normal');
  const item = sanctify(manualAdd(setRarity({ ...createItem('Wands'), ilvl: 82 }, 'Rare'), row), () => .999);
  assert.notEqual(item.mods[0].text, row.text);
  assert.equal(restoreMod(written(recordMod(item.mods[0])), data).text, item.mods[0].text);
});

test('a modifier another game version has is not made up', async () => {
  const data = await page('Rings');
  assert.equal(restoreMod({ source_id: 'gone', pool: 'normal', affix: 'Prefix', tier: 1, values: [3] }, data), null);
});

test('a shareable craft takes currency and the picking of its base, nothing by hand', async () => {
  const data = await page('Rings'), blank = createItem('Rings');
  const row = data.mods.find(m => m.pool === 'normal' && m.affix === 'Prefix');
  const edited = manualAdd(setRarity(blank, 'Magic'), row);
  // Before the first step the empty base is still being picked.
  assert.equal(changeKind({ ...blank, ilvl: 82 }, { steps: 0, paid: false }), 'setup');
  assert.equal(changeKind({ ...blank, ilvl: 82 }, { steps: 1, paid: false }), '');
  // By hand: a rarity, a modifier, whether or not a step was made.
  for (const steps of [0, 3]) {
    assert.equal(changeKind(setRarity(blank, 'Rare'), { steps, paid: false }), '');
    assert.equal(changeKind(edited, { steps, paid: false }), '');
  }
  assert.equal(changeKind(edited, { steps: 0, paid: true }), 'step');
  assert.equal(changeKind(edited, { steps: 4, paid: false, op: 'reveal-pick' }), 'step');
  for (const extra of [{ corrupted: true }, { sanctified: true }, { enchant: {} }, { catalyst: { id: 'x', quality: 20 } }, { reveal: {} }]) assert.ok(!isBlank({ ...blank, ...extra }));
});

test('an Artificer\'s Orb fills the sockets of the class, not the one past them', () => {
  assert.equal(orbSockets('wand', 2), 1);
  assert.equal(orbSockets('body', 3), 2);
  assert.equal(orbSockets('staff', 3), 2);
  assert.equal(orbSockets('sceptre', 2), 0);
  assert.equal(orbSockets('ring', 0), 0);
});

test('every class with plain quality has the currency that raises it', async () => {
  const { classes } = await json('classes.json');
  const named = {};
  for (const cls of classes) named[cls.id] = qualityOrb(await json(`${cls.variants[0].page}.mods.json`));
  assert.equal(named.wand, "Arcanist's Etcher");
  assert.equal(named.sceptre, "Arcanist's Etcher");
  assert.equal(named.gloves, "Armourer's Scrap");
  assert.equal(named.bow, "Blacksmith's Whetstone");
  // Jewellery takes catalysts; quivers and jewels no quality currency.
  assert.deepEqual(Object.keys(named).filter(id => !named[id]).sort(), ['amulet', 'belt', 'jewel', 'quiver', 'ring']);
});

test('attempts are counted on each base', () => {
  const first = newShare();
  assert.equal(attemptOf(first, 'Rings|Ruby Ring'), 1);
  const second = nextAttempt(first, 'Rings|Ruby Ring'), third = nextAttempt(second, 'Rings|Ruby Ring');
  assert.equal(attemptOf(third, 'Rings|Ruby Ring'), 3);
  assert.equal(attemptOf(third, 'Rings|Topaz Ring'), 1);
  assert.equal(new Set([first.id, second.id, third.id]).size, 3);
  assert.equal(attemptOf(first, 'Rings|Ruby Ring'), 1); // the one given up keeps its number
});

test('a shareable craft has one saved copy, its last step', () => {
  const share = nextAttempt(newShare(), 'Rings|Ruby Ring');
  const at = steps => ({ item: createItem('Rings'), history: Array.from({ length: steps }, (_, i) => ({ label: `step ${i}` })), sessionStart: '', share });
  let list = addEntry([], entryFor(at(5), { name: 'mine' }));
  list = addEntry(list, entryFor(at(9), { name: 'mine' }));
  assert.equal(list.length, 1);
  assert.equal(list[0].steps, 9);
  const read = parseLibrary(JSON.stringify(list))[0];
  assert.deepEqual(parseShare(read.state.share), share);
  // An ordinary craft carries no share, and gets an id of its own.
  const plain = entryFor({ ...at(2), share: null }, { name: 'x' });
  assert.ok(!('share' in plain.state));
  assert.notEqual(plain.id, share.id);
});

test('the base is added to the cost at the current Divine price', () => {
  // 1,200 Exalted of currency and a base of 2.5 Divine at 300 Exalted each.
  assert.deepEqual(withBase(1200, 2.5, 300), { total: 1950, base: 750 });
  assert.deepEqual(withBase(1200, null, 300), { total: 1200, base: 0 });
  assert.deepEqual(withBase(1200, 0, 300), { total: 1200, base: 0 });
  // No Divine price: the base is not guessed into the total.
  assert.deepEqual(withBase(1200, 2.5, null), { total: 1200, base: null });
  for (const bad of [-1, NaN, Infinity, '3', undefined]) assert.equal(baseCostOf(bad), null);
});

test('a saved craft keeps what its base cost', () => {
  const craft = { item: createItem('Rings'), history: [{ label: 'a' }], sessionStart: '', baseCost: 2.5 };
  const entry = entryFor(craft, { name: 'x' });
  assert.equal(parseLibrary(JSON.stringify([entry]))[0].state.baseCost, 2.5);
  assert.ok(sameCraft(entry, craft));
  assert.ok(!sameCraft(entry, { ...craft, baseCost: 3 }));
  // Crafts saved before the field have none.
  const old = entryFor({ ...craft, baseCost: null }, { name: 'y' });
  assert.ok(!('baseCost' in old.state));
  assert.ok(sameCraft(old, { ...craft, baseCost: null }));
});

test('what is no shareable craft reads as an ordinary one', () => {
  for (const value of [undefined, null, {}, { id: 3 }, { id: '' }]) assert.equal(parseShare(value), null);
  const empty = { name: '', description: '', notes: {} };
  assert.deepEqual(parseShare({ id: 'a', tries: { x: 2, y: -1, z: 'no' } }), { id: 'a', tries: { x: 2 }, text: empty });
  assert.deepEqual(parseShare({ id: 'a', text: { name: 'Wand', description: 4, notes: { 3: 'here', x: 'no', 4: '' } } }).text, { name: 'Wand', description: '', notes: { 3: 'here' } });
});

test('a craft remembers where it was shared, the next attempt is another one', () => {
  const share = { ...newShare(), published: '2kjpwjbbwpea' };
  assert.equal(parseShare(JSON.parse(JSON.stringify(share))).published, '2kjpwjbbwpea');
  assert.equal(parseShare({ id: 'a', published: '../x' }).published, undefined);
  assert.equal(nextAttempt(share, 'x').published, undefined);
  // The game's version at its last step goes with it too.
  assert.equal(parseShare({ id: 'a', game: '1.0.0c' }).game, '1.0.0c');
  assert.ok(!('game' in parseShare({ id: 'a', game: 'latest' })));
});

test('what the author wrote stays with the craft, the notes only with its attempt', () => {
  const share = newShare();
  Object.assign(share.text, { name: 'Wand', description: 'Cheap', notes: { 2: 'any prefix' } });
  assert.deepEqual(nextAttempt(share, 'x').text, { name: 'Wand', description: 'Cheap', notes: {} });
  assert.deepEqual(share.text.notes, { 2: 'any prefix' });
  // A note written after the last save makes the saved copy an older one.
  const craft = { item: createItem('Rings'), history: [{ label: 'a' }], sessionStart: '', share };
  const entry = entryFor(craft, { name: 'x' });
  assert.ok(sameCraft(entry, craft));
  share.text.notes[1] = 'new';
  assert.ok(!sameCraft(entry, craft));
});
