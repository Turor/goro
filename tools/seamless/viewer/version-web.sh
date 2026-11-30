#!/bin/bash
# rename the Godot web export files to sv-<stamp>.* so browsers that cached the old build fetch the new one
set -e
D=$1; S=sv-$(date +%Y%m%d%H%M)
cd $D
for f in index.js index.wasm index.pck index.audio.worklet.js index.png; do [ -f $f ] && mv $f ${S}${f#index}; done
sed -i "s/\"executable\":\"index\"/\"executable\":\"$S\"/; s/index\.pck/$S.pck/g; s/index\.wasm/$S.wasm/g; s/index\.js/$S.js/g; s/index\.png/$S.png/g" index.html
grep -c "index\." index.html || true
echo $S
