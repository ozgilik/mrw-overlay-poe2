-- Bridge between the app and Path of Building running without a window, in a
-- child process. Runs with the working directory set to PoB's src folder. One
-- request in, one JSON answer out, through the global __bridge(line).
-- On stderr: "bridge: " lines are ours (the app logs them), "pob: " lines are
-- PoB's own prints (dropped).

local stderr = io.stderr
print = function(...)
	local parts = {}
	for i = 1, select("#", ...) do parts[#parts + 1] = tostring(select(i, ...)) end
	stderr:write("pob: ", table.concat(parts, "\t"), "\n")
end

local json = require("dkjson")
local state = { ready = false }

local function plain(s)
	s = tostring(s or "")
	s = s:gsub("%^x%x%x%x%x%x%x", ""):gsub("%^%d", "")
	return s
end

local function num(v)
	if type(v) ~= "number" then return nil end
	if v ~= v then return nil end
	if v == math.huge then return 1e300 end
	if v == -math.huge then return -1e300 end
	return v
end

local function skillFlags(actor)
	local ms = actor and actor.mainSkill
	local ae = ms and ms.activeEffect
	return ae and ae.statSet and ae.statSet.skillFlags or {}
end

local function wanted(sd, flags)
	return sd.stat and (not sd.flag or flags[sd.flag]) and not sd.childStat and sd.stat ~= "SkillDPS"
end

-- The stats PoB shows in its side panel for this build.
local function currentStats(list, actor, output)
	local out = {}
	if not (list and actor and output) then return out end
	local flags = skillFlags(actor)
	for _, sd in ipairs(list) do
		if wanted(sd, flags) then
			local v = output[sd.stat]
			local okCond = true
			if sd.condFunc then
				local ok, res = pcall(sd.condFunc, v or 0, output)
				okCond = ok and res
			end
			if type(v) == "number" and okCond then
				out[#out + 1] = { stat = sd.stat, label = sd.label, value = num(v), fmt = sd.fmt,
					pc = (sd.pc or sd.mod) and true or false, lower = sd.lowerIsBetter and true or false }
			end
		end
	end
	return out
end

-- Same rules as buildMode:CompareStatList, returned as data instead of tooltip lines.
local function compareList(list, actor, base, new)
	local rows = {}
	if not (list and actor and base and new) then return rows end
	local flags = skillFlags(actor)
	for _, sd in ipairs(list) do
		if wanted(sd, flags) then
			local v1, v2 = new[sd.stat] or 0, base[sd.stat] or 0
			if type(v1) == "number" and type(v2) == "number" then
				local diff = v1 - v2
				if sd.stat == "FullDPS" and not new[sd.stat] then diff = 0 end
				local show = diff > 0.001 or diff < -0.001
				if show and sd.condFunc then
					local ok1, c1 = pcall(sd.condFunc, v1, new)
					local ok2, c2 = pcall(sd.condFunc, v2, base)
					show = (ok1 and c1) or (ok2 and c2)
				end
				if show then
					local good = (sd.lowerIsBetter and diff < 0) or (not sd.lowerIsBetter and diff > 0)
					local pct
					if sd.compPercent and v1 ~= 0 and v2 ~= 0 then pct = v1 / v2 * 100 - 100 end
					rows[#rows + 1] = { stat = sd.stat, label = sd.label, before = num(v2), after = num(v1), diff = num(diff),
						good = good, pct = num(pct), fmt = sd.fmt, pc = (sd.pc or sd.mod) and true or false }
				end
			end
		end
	end
	return rows
end

-- env: the calculation whose main skill says which stats apply (the build's own by default).
local function compareOutputs(base, new, env)
	env = env or build.calcsTab.mainEnv
	local res = { player = compareList(build.displayStats, env.player, base, new) }
	if env.player.mainSkill and env.player.mainSkill.minion and base.Minion and new.Minion then
		res.minion = compareList(build.minionDisplayStats, env.minion, base.Minion, new.Minion)
	end
	return res
end

-- What the item gives before its modifiers, as PoB works it out: its defences,
-- or a weapon's damage a second. A number PoB does not have is left out.
local function itemProps(item)
	local out = {}
	local function add(label, v, fmt)
		if type(v) == "number" and v == v and v > 0 then out[#out + 1] = { label = label, value = v, fmt = fmt } end
	end
	local a = item.armourData
	if a then
		add("Armour", a.Armour, "d")
		add("Evasion Rating", a.Evasion, "d")
		add("Energy Shield", a.EnergyShield, "d")
		add("Runic Ward", a.Ward, "d")
		add("Block chance", a.BlockChance, "d%")
	end
	local w = item.weaponData and item.weaponData[1]
	if w then
		add("Physical DPS", w.PhysicalDPS, ".1f")
		add("Elemental DPS", w.ElementalDPS, ".1f")
		add("Chaos DPS", w.ChaosDPS, ".1f")
		add("Total DPS", w.TotalDPS, ".1f")
		add("Critical Hit Chance", w.CritChance, ".2f%")
		add("Attacks per Second", w.AttackRate, ".2f")
	end
	add("Spirit", item.spiritValue, "d")
	return out
end

local function itemInfo(item)
	local lines = {}
	local function add(list, kind)
		for _, ml in ipairs(list or {}) do
			-- PoB keeps a rolled line as a template plus its roll; show the rolled value
			local text = itemLib.formatModLine(ml, false, true)
			if text then
				lines[#lines + 1] = { kind = kind, text = plain(text), unsupported = ml.extra ~= nil,
					crafted = ml.crafted and true or nil, fractured = ml.fractured and true or nil, desecrated = ml.desecrated and true or nil }
			end
		end
	end
	add(item.enchantModLines, "enchant")
	add(item.runeModLines, "rune")
	add(item.implicitModLines, "implicit")
	add(item.explicitModLines, "explicit")
	local r = item.requirements or {}
	local out = build.calcsTab.mainOutput or {}
	local req = {
		level = r.level, str = r.strMod or r.str, dex = r.dexMod or r.dex, int = r.intMod or r.int,
		have = { level = build.characterLevel, str = num(out.Str), dex = num(out.Dex), int = num(out.Int) },
	}
	return { name = plain(item.name), title = item.title and plain(item.title) or nil, base = item.baseName, rarity = item.rarity,
		type = item.type, subType = item.base and item.base.subType or nil, quality = item.quality, corrupted = item.corrupted and true or nil,
		lines = lines, req = req, props = itemProps(item) }
end

-- Every equipment slot, empty ones and the second weapon set included.
local function gear()
	local out, tab = {}, build.itemsTab
	local env = build.calcsTab.mainEnv
	local activeSet = env and env.weaponSet or (tab.activeItemSet and tab.activeItemSet.weaponSet) or 1
	for _, slot in ipairs(tab.orderedSlots or {}) do
		local it = tab.items[slot.selItemId]
		local n = slot.slotName
		local main = n:match("^Weapon [12]$") or n:match("^Weapon [12] Swap$") or n:match("^Weapon [12] Set %d$") or n == "Helmet" or n == "Body Armour" or n == "Gloves" or n == "Boots"
			or n == "Amulet" or n == "Ring 1" or n == "Ring 2" or n == "Belt"
		if it or (main and (not slot.weaponSet or slot.weaponSet == activeSet)) then
			out[#out + 1] = { slot = slot.label or n, name = it and plain(it.name) or nil, rarity = it and it.rarity or nil,
				weaponSet = slot.weaponSet, activeSet = slot.weaponSet and slot.weaponSet == activeSet or nil, inactive = slot.inactive or nil,
				key = n, item = it and itemInfo(it) or nil }
		end
	end
	local count = 0
	for _ in pairs(tab.items) do count = count + 1 end
	return out, count
end

-- Skill groups as PoB read them; gems PoB did not recognise have no gemId.
local function skills()
	local out = {}
	for i, g in ipairs(build.skillsTab.socketGroupList or {}) do
		local gems = {}
		for _, gem in ipairs(g.gemList or {}) do
			local gd = gem.gemData
			local ge = gem.grantedEffect or (gd and gd.grantedEffect)
			gems[#gems + 1] = { name = plain(gem.nameSpec), level = gem.level, quality = gem.quality, enabled = gem.enabled ~= false,
				known = (gem.gemId or gem.skillId or ge) ~= nil, support = (ge and ge.support) and true or false }
		end
		local actives = {}
		for _, sk in ipairs(g.displaySkillList or {}) do
			local ge = sk.activeEffect and sk.activeEffect.grantedEffect
			actives[#actives + 1] = ge and ge.name or "?"
		end
		local from = g.sourceItem and plain(g.sourceItem.name) or (g.sourceNode and plain(g.sourceNode.dn)) or g.source
		out[#out + 1] = { label = g.label ~= "" and plain(g.label) or nil, slot = g.slot, enabled = g.enabled and true or false, from = from,
			fullDPS = g.includeInFullDPS and true or false, gems = gems, actives = actives, mainActive = g.mainActiveSkill or 1 }
	end
	return out
end

local function summary(t0, extra)
	local env, out = build.calcsTab.mainEnv, build.calcsTab.mainOutput
	if not (env and out) then error("PoB did not calculate this build", 0) end
	local ms = env.player and env.player.mainSkill
	local skillName = ms and ms.activeEffect and ms.activeEffect.grantedEffect and ms.activeEffect.grantedEffect.name
	local check = {}
	for _, name in ipairs(state.check or {}) do check[name] = num(out[name]) end
	local g, itemCount = gear()
	local res = {
		ms = math.floor((os.clock() - t0) * 1000),
		class = build.spec.curClassName, ascendancy = build.spec.curAscendClassName,
		level = build.characterLevel, treeVersion = build.spec.treeVersion, mainSkill = skillName,
		mainGroup = build.mainSocketGroup, groups = skills(),
		stats = currentStats(build.displayStats, env.player, out),
		minionStats = (ms and ms.minion and out.Minion) and currentStats(build.minionDisplayStats, env.minion, out.Minion) or nil,
		gear = g, itemCount = itemCount, check = check,
	}
	for k, v in pairs(extra or {}) do res[k] = v end
	return res
end

local ops = {}

function ops.init()
	local t0 = os.clock()
	local realRead = io.read
	io.read = function() return nil end -- HeadlessWrapper waits for a key on a start-up error
	dofile("HeadlessWrapper.lua")
	io.read = realRead
	if __mainObject__ and __mainObject__.promptMsg then
		error("PoB could not start: " .. plain(__mainObject__.promptMsg))
	end
	state.ready = true
	local m = __mainObject__ or {}
	return { ready = true, ms = math.floor((os.clock() - t0) * 1000), version = m.versionNumber, branch = m.versionBranch }
end

-- Campaign rewards as PoB had them until 0.26: options of its Configuration
-- tab, under these names. The ones with a line were on unless the player had
-- turned them off; the others hold the player's choice, if one was made.
local oldRewards = {
	{ "questAct 1ClearfellBeira", "+10% to Cold Resistance" },
	{ "questAct 1FreythornKing In The Mists", "+30 to Spirit" },
	{ "questAct 1Ogham ManorCandlemass", "+20 to maximum Life" },
	{ "questAct 2Valley of the TitansMedallion" },
	{ "questAct 2Spires of DesharSisters of Garukhan Shrine", "+10% to Lightning Resistance" },
	{ "questAct 3Azak BogIgnagduk", "+30 to Spirit" },
	{ "questAct 3Venom CryptsVenom Draught" },
	{ "questAct 3Jiquani's MachinariumBlackjaw", "+10% to Fire Resistance" },
	{ "questAct 4Eye of HinekoraSilent Hall", "5% increased Maximum Mana" },
	{ "questAct 4Eye of HinekoraTribal Medicine" },
	{ "questAct 4Halls Of The DeadTawhoa's Test" },
	{ "questAct 4Halls Of The DeadTasalio's Test" },
	{ "questAct 4Halls Of The DeadNgamahu's Test" },
	{ "questAct 4Abandoned PrisonGoddess of Justice" },
	{ "questInterlude 2Khari CrossingMolten Shrine", "5% increased maximum Life" },
	{ "questInterlude 2QimahSeven Pillars" },
	{ "questInterlude 3Kriar VillageLythara", "+40 to Spirit" },
}

-- Since 0.27 the rewards are nodes of the passive tree, and PoB does not carry
-- the old options over: a code made before then would lose its 100 Spirit,
-- Life, Mana and resistances. Such a code gets them back as a group of custom
-- modifiers, the lines it had. Codes made since list a fourth charm slot.
local function keepOldRewards(xml)
	if xml:find('name="Charm 4"', 1, true) then return end
	for _, node in pairs(build.spec.allocNodes) do
		if node.isQuestReward then return end
	end
	local tab = build.configTab
	for _, set in pairs(tab.configSets) do
		local lines = {}
		for _, reward in ipairs(oldRewards) do
			local key, line = reward[1], reward[2]
			local chosen = set.input[key]
			if line then
				if chosen ~= false then lines[#lines + 1] = line end
			elseif type(chosen) == "string" and chosen ~= "None" then
				lines[#lines + 1] = chosen
			end
			set.input[key] = nil
		end
		if #lines > 0 then
			table.insert(set.customModsList, { title = "Quest rewards", enabled = true, text = table.concat(lines, "\n") })
		end
	end
	tab:BuildModList()
	build.modFlag, build.buildFlag = true, true
end

function ops.load(req)
	local t0 = os.clock()
	state.check = req.check or {}
	loadBuildFromXML(req.xml, "Imported build")
	keepOldRewards(req.xml)
	runCallback("OnFrame")
	state.loaded = true
	return summary(t0)
end

-- Pick the main skill, as the drop-downs in PoB's side panel do.
-- The build as it stands, for a window opened later.
function ops.summary()
	if not state.loaded then error("Load a build first", 0) end
	return summary(os.clock())
end

function ops.main(req)
	if not state.loaded then error("Load a build first", 0) end
	local t0 = os.clock()
	local list = build.skillsTab.socketGroupList or {}
	local g = list[tonumber(req.group) or 0]
	if not g then error("No such skill group", 0) end
	build.mainSocketGroup = tonumber(req.group)
	g.mainActiveSkill = tonumber(req.active) or g.mainActiveSkill or 1
	build.modFlag, build.buildFlag = true, true
	runCallback("OnFrame")
	return summary(t0)
end

-- The skill group a weapon set's numbers are worked out for: the build's main
-- one when that set may use it, else the first enabled group it may.
local function groupForSet(set)
	local list = build.skillsTab.socketGroupList or {}
	local main = list[build.mainSocketGroup or 1]
	if main and main["set" .. set] ~= false then return build.mainSocketGroup end
	for i, g in ipairs(list) do
		if g.enabled and g["set" .. set] ~= false and #(g.gemList or {}) > 0 then return i end
	end
end

-- Runs fn as if that weapon set were picked in PoB's Items tab (its I / II
-- buttons), then puts the build back as it was.
local function inWeaponSet(set, fn)
	local itemSet = build.itemsTab.activeItemSet
	local was, using = itemSet.weaponSet, {}
	for i, g in ipairs(build.skillsTab.socketGroupList or {}) do using[i] = g.usingSkillSet end
	itemSet.weaponSet = set
	local ok, res = pcall(fn)
	itemSet.weaponSet = was
	for i, g in ipairs(build.skillsTab.socketGroupList or {}) do g.usingSkillSet = using[i] end
	if not ok then error(res, 0) end
	return res
end

-- A weapon set the build holds weapons in.
local function setHasWeapons(tab, set)
	for _, name in ipairs({ "Weapon 1", "Weapon 2" }) do
		local slot = tab.slots[weaponSetSlotName(name, set)]
		if slot and tab.items[slot.selItemId] then return true end
	end
	return false
end

function ops.compare(req)
	if not state.loaded then error("Load a build first", 0) end
	local t0 = os.clock()
	local tab = build.itemsTab
	tab.displayItem = nil
	tab:CreateDisplayItemFromRaw(req.item, true) -- what Ctrl+V does in PoB's Items tab
	local item = tab.displayItem
	if not item then error("PoB did not recognise this item (unknown base type)", 0) end
	local calcFunc, calcBase = build.calcsTab:GetMiscCalculator()
	local slots = {}
	if item.base.flask or item.base.charm then
		local out = calcFunc(item.base.flask and { toggleFlask = item } or { toggleCharm = item })
		slots[1] = { slot = item.base.flask and "Flask" or "Charm", label = item.base.flask and "Flask (active)" or "Charm (active)",
			diff = compareOutputs(calcBase, out) }
	else
		tab:UpdateSockets()
		local weaponSet = build.calcsTab.mainEnv and build.calcsTab.mainEnv.weaponSet or tab.activeItemSet.weaponSet
		local setCount = tab:GetWeaponSetCount()
		local sets = {}
		-- Another weapon set's own numbers, and its calculation for which stats apply.
		local function otherSet(set)
			if not sets[set] then
				local group = groupForSet(set)
				sets[set] = inWeaponSet(set, function()
					local calcs = build.calcsTab.calcs
					local env = calcs.initEnv(build, "CALCULATOR", { weaponSet = set, mainSocketGroup = group })
					env.triggerSourceCache = {}
					calcs.perform(env)
					return { group = group, env = env, base = calcFunc({ weaponSet = set, mainSocketGroup = group }) }
				end)
			end
			return sets[set]
		end
		for slotName, slot in pairs(tab.slots) do
			local shown = slot.weaponSet or not slot.shown or slot.shown()
			-- Weapons are also tried in the build's other weapon sets that hold
			-- any, worked out as if that set were in hand.
			local other = slot.weaponSet and slot.weaponSet ~= weaponSet
			local usable = not other or (slot.weaponSet <= setCount and setHasWeapons(tab, slot.weaponSet))
			if usable and shown and not slot.inactive and tab:IsItemValidForSlot(item, slotName) then
				local sel = tab.items[slot.selItemId]
				local diff
				if other then
					local set, o = slot.weaponSet, otherSet(slot.weaponSet)
					local out = inWeaponSet(set, function()
						return calcFunc({ weaponSet = set, mainSocketGroup = o.group, repSlotName = slot.slotName, repItem = item })
					end)
					diff = compareOutputs(o.base, out, o.env)
				else
					diff = compareOutputs(calcBase, calcFunc({ repSlotName = slot.slotName, repItem = item }))
				end
				slots[#slots + 1] = { slot = slot.slotName, label = slot.label or slot.slotName, otherSet = other or nil,
					set = slot.weaponSet or 0, replacing = sel and { name = plain(sel.name), rarity = sel.rarity } or nil,
					diff = diff }
			end
		end
		-- the weapon set in hand first, then the others, each in PoB's slot order
		local function rank(s) return s.otherSet and s.set or 0 end
		table.sort(slots, function(a, b)
			if rank(a) ~= rank(b) then return rank(a) < rank(b) end
			return (tab.slotOrder[a.slot] or 999) < (tab.slotOrder[b.slot] or 999)
		end)
		for _, s in ipairs(slots) do s.set = nil end
	end
	tab:SetDisplayItem(nil)
	return { ms = math.floor((os.clock() - t0) * 1000), item = itemInfo(item), slots = slots }
end

-- Put a pasted item into a slot of the build, as equipping it in PoB's Items tab does.
function ops.equip(req)
	if not state.loaded then error("Load a build first", 0) end
	local t0 = os.clock()
	local tab = build.itemsTab
	local slot = tab.slots[req.slot or ""]
	if not slot then error("No such slot", 0) end
	tab.displayItem = nil
	tab:CreateDisplayItemFromRaw(req.item, true)
	local item = tab.displayItem
	if not item then error("PoB did not recognise this item (unknown base type)", 0) end
	tab:SetDisplayItem(nil)
	if not tab:IsItemValidForSlot(item, req.slot) then error("This item does not fit that slot", 0) end
	tab:AddItem(item, true)
	slot:SetSelItemId(item.id)
	build.modFlag, build.buildFlag = true, true
	runCallback("OnFrame")
	return summary(t0, { equipped = { slot = slot.label or req.slot, name = plain(item.name) } })
end

-- Add skill groups typed by the player, through PoB's own "paste skill group".
-- req.groups = { { { name = "Dart Traps", level = 15 }, { name = "Chain II" } }, ... }
function ops.addgroups(req)
	if not state.loaded then error("Load a build first", 0) end
	local t0 = os.clock()
	local st = build.skillsTab
	local added, newGroups = 0, {}
	for _, grp in ipairs(req.groups or {}) do
		local lines = { "Label: " }
		for _, gem in ipairs(grp) do
			local name = tostring(gem.name or ""):gsub("[^%a ':]", ""):gsub("^%s+", ""):gsub("%s+$", "")
			if name ~= "" then
				lines[#lines + 1] = string.format("%s %d/0  1", name, math.max(1, math.min(40, math.floor(tonumber(gem.level) or 1))))
			end
		end
		local before = #st.socketGroupList
		if #lines > 1 then st:PasteSocketGroup(table.concat(lines, "\n")) end
		if #st.socketGroupList > before then
			added = added + 1
			newGroups[#newGroups + 1] = st.socketGroupList[#st.socketGroupList]
		end
	end
	build.modFlag, build.buildFlag = true, true
	runCallback("OnFrame")
	local unknown = {}
	for _, g in ipairs(newGroups) do
		for _, gem in ipairs(g.gemList or {}) do
			if not (gem.gemId or gem.skillId or gem.grantedEffect) then unknown[#unknown + 1] = plain(gem.nameSpec) end
		end
	end
	return summary(t0, { addedGroups = added, unknownGems = unknown })
end

-- The build as PoB would save it, for a new code.
function ops.export()
	if not state.loaded then error("Load a build first", 0) end
	return { xml = build:SaveDB("code") }
end

-- Errors that are the player's (an item PoB does not know) are only answered;
-- any other is logged with its trace.
local expected = {
	["PoB did not recognise this item (unknown base type)"] = true, ["This item does not fit that slot"] = true,
	["Load a build first"] = true, ["No such slot"] = true, ["No such skill group"] = true,
}

function __bridge(line)
	local ok, res = xpcall(function()
		local req = json.decode(line)
		if type(req) ~= "table" or not ops[req.op] then error("unknown request") end
		if req.op ~= "init" and not state.ready then error("PoB is not ready") end
		return ops[req.op](req)
	end, debug.traceback)
	if not ok then
		local msg = plain(res):match("^[^\n]*"):gsub("^[%w_%.%-/]+:%d+: ", "")
		if not expected[msg] then
			for l in plain(res):gmatch("[^\n]+") do stderr:write("bridge: ", l, "\n") end
		end
		return json.encode({ error = msg })
	end
	return json.encode(res)
end
