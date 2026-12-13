# Turoran packet profile 20250716

TuroranRO runs Hercules with `PACKETVER 20250716` (main client, renewal). goro
keeps the upstream 2008-09-10 profile and adds this one next to it. 20250716
is the default for this fork. A `data/clientinfo.xml` `<packet_version>` or a
config `[packet] client_date` is used when present. `--packet-client-date
20080910` (or the same value in the config) still selects the classic
profile.

```ini
[packet]
client_date = 20250716
```

## What the profile changes

- **Length table.** `network/packet_lengths_20250716.go` is generated from
  Hercules `common/packets_len.h`
  (`scripts/packets/gen-lengths-20250716.sh <hercules>/src`). Hercules
  statically asserts that every fixed packet struct matches this table.
  Turoran plugin packets (`0x0EE8`–`0x0EFF`) are added from
  `turoranCustomLengths` in `network/packet_profile.go`. `0x0EF1` (features)
  goes to every client after every map load, and `0x0EF5` (MVP minimap) to
  every client on MVP maps, so both must be known even though goro ignores them.
- **Framing.** Each connection starts with a fresh framer. In this profile the
  bare 4-byte account ID that the char server writes before its first packet
  is skipped explicitly instead of by resync.
- **Login.** `0x0AC4` accept (64-byte header, 160-byte server rows) and
  `0x083E`/`0x0B02` refusals. A 24-character password sends client type 0,
  because Hercules reads the password with no NUL straight into that byte.
- **Char server.** `0x006B` and `0x0B72` lists with 175-byte `CHARACTER_INFO`
  (64-bit EXP and HP/SP), `0x0B6F` make-char accept, `0x0AC5` zone server.
- **Map.** `0x02EB`/`0x0A18` accept enter, `0x09FF`/`0x09FE`/`0x09FD` unit
  entries (account ID, 32-bit shield, robe, level), `0x0ACB` 64-bit parameters
  and `0x0ACC` 64-bit EXP notifications.

Outgoing packets already used the unshuffled 2018+ opcodes (`0x0436` enter,
`0x035F` walk, `0x0360` tick, `0x0361` direction, `0x0368` name, `0x0437`
action), which match Hercules `packets_shuffle_main.h` for this date.

## Items, skills and chat (milestone 2)

- **32-bit item IDs.** Item and card IDs are `uint32` across `network`,
  `session`, `game`, `ui`, `world` and `client`. The 2008 parsers still read
  2-byte IDs and the 2008 builders still write them.
- **Inventory.** `0x0B08`/`0x0B0B` bracket each list. `0x0B09` (34-byte
  `NORMALITEM_INFO`) and `0x0B39` (83-byte `EQUIPITEM_INFO` with options and
  forge data) are routed by their inventory type byte: 0 inventory, 1 cart,
  2 storage. `0x0B41` pickup, `0x0ADD` and 19-byte `0x009D` floor items,
  `0x0999`/`0x099A` equip acks (result 0 is success here), `0x01C8` use ack.
- **Skills.** `0x0B32` list and `0x0B31`/`0x0B33` updates (15-byte
  `SKILLDATA`, no name on the wire), `0x0B1A` cast.
- **Hotkeys.** `0x0B20` tab 0 fills the 27-slot skill bar.
- **Client packets.** `network/testdata/hercules_cz_handlers_20250716.txt`
  is the Hercules opcode-to-handler map for this date
  (`scripts/packets/gen-handlers-20250716.sh`). A test checks that every
  date-aware builder lands on the intended handler with the Hercules length.
  That moved storage to `0x0364`/`0x0365` (`0x00F3` is global chat here),
  wear to `0x0998`, ground skills to `0x0366`, and the ground-skill talkbox
  to 31 bytes.

## Warpra (`0x0EF4` / `0x0EFE` / `0x0EFF`)

Turoran `turoran_warpra` destination list, warp and 50,000,000-zeny unlock.
`0x0EFE` is variable-length and may arrive in MORE-flag chunks; `0x0EFF` is
8 bytes. `0x0EF4` is client-to-server only (list / warp / buy) and is not in
the ZC length table. Catalog contents come from the live server; tests use
golden fixtures of the Hercules struct layout.

## Skill unlearn (`0x0EE5` / `0x0EE6`, `0x0EF1` bit 1)

The server plugin `turoran_skill_unlearn` (off unless `skill_unlearn: true`) announces
itself with bit 1 of the `0x0EF1` features packet after every map load. Only then does the
client send `0x0EE5` (len 4, `skill_id.W`): take one level out of a learned skill and get
the point back. The reply `0x0EE6` (len 8: `skill_id.W result.B level.B blocker.W`) is sent
only to that request. Results: 0 ok, 1 off, 2 not learned, 3 not allowed, 4 another skill
needs it (`blocker`, and `level` it needs), 5 busy. The skill window sends it on a
Shift + left click with nothing staged.

## Not yet in this profile

PIN, Bank, Refine UI, Enchant UI, RoDEX, attendance, achievements, grade
enchant, search store, equip switch, autofeed, costume/shadow slots, 4th-job
traits, extra hotkey tabs, guild storage, roulette, NPC market, barter, clan,
item reform, Laphine, styling shop, and Eden group are implemented.

MVP minimap (`0x0EF5`), quest notify (`0x0446`), skill delete (`0x0441`),
map property R2 (`0x099B`), equip-switch info (`0x0A9B`), notify time
(`0x007F`), and feature flags (`0x0EF1`) are implemented.

Hat effects (`0x0A3B`) and personal information (`0x097B`) are implemented.
Builders that do not take a client date (party, guild, trade,
vending, legacy mail) are not checked against the 20250716 handler map yet.
