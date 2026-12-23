import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile, readdir } from 'node:fs/promises';
import { createItem, setRarity } from '../public/craft/engine.mjs';
import { omenDefinitions, omenEffects } from '../public/craft/omens.mjs';
import { applySpecial, startReveal, revealChoice, boneRows } from '../public/craft/special.mjs';
import { desecrateOdds, revealOdds } from '../public/craft/odds.mjs';

const folder = new URL('../public/craft/data/', import.meta.url);
const json = async name => JSON.parse(await readFile(new URL(name, folder)));
const rules = await json('currency-rules.source.json'), special = (await json('special-currencies.json')).rules;
const omens = omenDefinitions(rules);
const pages = await Promise.all((await readdir(folder)).filter(f => f.endsWith('.mods.json')).map(json));
const median = list => { const s = [...list].sort((a, b) => a - b), n = s.length; return n % 2 ? s[(n - 1) / 2] : (s[n / 2 - 1] + s[n / 2]) / 2; };
const lords = { Ulaman: 'ulaman_mod', Amanamu: 'amanamu_mod', Kurgal: 'kurgal_mod' };
const dagger = () => ({ ...setRarity(createItem(), 'Rare'), ilvl: 82 });
const doubled = 'game:AbyssModDaggerUlamanPrefixDaggerChanceToDoubleProjectiles';

// No source knows a desecrated modifier's weight. It weighs what a normal
// modifier without an equivalent weighs: the median of the page's normal rows
// on its side. (Jewel pages weigh every row the same.)
test('a desecrated modifier weighs the median of its page and side', () => {
  let seen = 0;
  for (const page of pages) {
    const normal = side => page.mods.filter(m => m.pool === 'normal' && m.affix === side).map(m => m.weight);
    for (const row of page.mods.filter(m => m.pool === 'desecrated' && ['Prefix', 'Suffix'].includes(m.affix))) {
      const weights = normal(row.affix);
      if (weights.every(w => w === 1)) { assert.equal(row.weight, 1, page.page); continue; }
      assert.equal(row.weight, Math.trunc(median(weights)), `${page.page}: ${row.text}`);
      assert.deepEqual(row.weightNote, { kind: 'estimated', basis: 'median' }, `${page.page}: ${row.text}`);
      seen++;
    }
  }
  assert.ok(seen > 600);
});

test('every modifier named after a lord carries a lord tag', () => {
  for (const page of pages) for (const row of page.mods.filter(m => m.pool === 'desecrated')) {
    if (!Object.keys(lords).some(name => row.name.includes(name))) continue;
    assert.ok(row.tags.some(tag => Object.values(lords).includes(tag)), `${page.page}: ${row.text}`);
  }
});

test("Sovereign on a dagger offers the dagger's own Ulaman prefixes", async () => {
  const data = await json('Daggers.mods.json'), bone = special['preserved-jawbone'];
  const effects = omenEffects(omens, ['omen-of-sinistral-necromancy', 'omen-of-the-sovereign'], 'preserved-jawbone', bone, data);
  const rows = boneRows(dagger(), data, bone, effects);
  assert.deepEqual(rows.map(m => m.families[0]).sort(), ['AmbushDamage', 'DaggerChanceToDoubleProjectiles', 'LightningResistancePenetration']);
  const next = startReveal(applySpecial(dagger(), data, bone, () => 0, effects), data, {}, () => 0);
  assert.equal(next.reveal.choices.length, 3);
  assert.ok(next.reveal.choices.every(m => m.name === "Ulaman's" && m.tags.includes('ulaman_mod')));
  // Three rows, three options: each is always among them.
  assert.ok(Math.abs(desecrateOdds(dagger(), data, bone, effects).get(doubled) - 1) < 1e-9);
});

test('without a lord omen a dagger reveal still reaches a desecrated prefix', async () => {
  const data = await json('Daggers.mods.json'), bone = special['preserved-jawbone'];
  const effects = omenEffects(omens, ['omen-of-sinistral-necromancy'], 'preserved-jawbone', bone, data);
  const rows = boneRows(dagger(), data, bone, effects);
  const weight = list => list.reduce((sum, m) => sum + m.weight, 0);
  const share = weight(rows.filter(m => m.pool === 'desecrated')) / weight(rows);
  assert.ok(share > 0.1 && share < 0.2, String(share));
  const p = desecrateOdds(dagger(), data, bone, effects).get(doubled);
  assert.ok(p > 0.04 && p < 0.06, String(p));
});

// Seen on the trade site (1.0): gloves with Kolr's Hunt whose one Desecrated
// modifier is "of the Hunt", a helmet with Vorana's Carnage and "of the Berserker".
test("a bone draws a socketed rune's modifiers too", async () => {
  const data = await json('Gloves_str.mods.json'), bone = special['ancient-rib'];
  const plain = { ...setRarity(createItem(), 'Rare'), ilvl: 82 };
  const socketed = { ...plain, runes: ['kolrs-hunt'], runePools: ['marksman'] };
  const from = item => new Set(boneRows(item, data, bone).map(m => m.pool));
  assert.deepEqual([...from(plain)].sort(), ['desecrated', 'normal']);
  assert.deepEqual([...from(socketed)].sort(), ['desecrated', 'marksman', 'normal']);
  // An omen that names a lord still leaves only that lord's modifiers.
  const bow = await json('Bows.mods.json'), jawbone = special['preserved-jawbone'];
  const lord = omenEffects(omens, ['omen-of-the-sovereign'], 'preserved-jawbone', jawbone, bow);
  const armed = { ...plain, runes: ['thruds-might'], runePools: ['destruction'] };
  assert.ok(boneRows(armed, bow, jawbone).some(m => m.pool === 'destruction'));
  const named = boneRows(armed, bow, jawbone, lord);
  assert.ok(named.length && named.every(m => m.pool === 'desecrated' && m.tags.includes('ulaman_mod')));

  const hunt = data.mods.find(m => m.pool === 'marksman' && /additional Projectile/.test(m.text) && m.required_ilvl === 75);
  assert.equal(desecrateOdds(plain, data, bone, { side: null, tags: [], quantity: 1 }).get(hunt.source_id), undefined);
  assert.ok(desecrateOdds(socketed, data, bone, { side: null, tags: [], quantity: 1 }).get(hunt.source_id) > 0);
  // The rune can also go in after the bone: the options come at the reveal.
  const suffix = { side: 'Suffix', tags: [], quantity: 1 };
  const waiting = applySpecial(plain, data, bone, () => 0, suffix);
  assert.equal(revealOdds(waiting, data).get(hunt.source_id), undefined);
  const late = { ...waiting, runes: ['kolrs-hunt'], runePools: ['marksman'] };
  const chance = revealOdds(late, data).get(hunt.source_id);
  let seed = 7, hits = 0;
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647, tries = 20000;
  for (let i = 0; i < tries; i++) hits += startReveal(late, data, {}, random).reveal.choices.some(m => m.source_id === hunt.source_id);
  assert.ok(Math.abs(hits / tries - chance) < 0.005, `${hits / tries} against ${chance}`);
  const opened = startReveal(late, data, {}, random);
  opened.reveal.choices[0] = { ...hunt, values: [60] };
  const kept = revealChoice(opened, 0).mods[0];
  assert.equal(kept.desecrated, true);
  assert.equal(kept.pool, 'marksman');
});
