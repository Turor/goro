#!/usr/bin/env node
'use strict';
// The combined layout + height file a drafted state makes on a published index: exactly what both
// editors' Download writes, built with the editors' own code (viewer/editor/sync.js).
//
//   node draft_to_yaml.js <data/index.json> <draft.json | -> > seamless-edits.yaml
//
// draft.json is what GET /api/seamless/draft returns ({rev, draft}) or a bare draft.
const fs = require('fs'), vm = require('vm'), path = require('path');
const [idxPath, draftPath] = process.argv.slice(2);
if (!idxPath || !draftPath) { console.error('usage: draft_to_yaml.js <index.json> <draft.json|->'); process.exit(2); }
const ctx = vm.createContext({});
vm.runInContext(fs.readFileSync(path.join(__dirname, '..', 'viewer', 'editor', 'sync.js'), 'utf8'), ctx);
const idx = JSON.parse(fs.readFileSync(idxPath, 'utf8'));
let raw = JSON.parse(fs.readFileSync(draftPath === '-' ? 0 : draftPath, 'utf8'));
if (raw && raw.draft) raw = raw.draft;
ctx.__idx = idx; ctx.__raw = raw;
const out = vm.runInContext('(() => { const d = dSanitize(__raw); const c = dCount(d, __idx); return { text: dExportText(d, __idx, "draft"), c }; })()', ctx);
process.stderr.write('drafted edits: ' + out.c.moved + ' moved, ' + out.c.height + ' heights\n');
process.stdout.write(out.text);
