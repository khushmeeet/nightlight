#!/usr/bin/env bash
# Makes the game sounds in client/src/lib/sounds from three free (CC0)
# sound packs. Download and unzip them, then pass their folders:
#
#   scripts/sounds.sh CASINO INTERFACE WOOD
#
#   CASINO     Kenney's Casino Audio, opengameart.org/content/54-casino-sound-effects-cards-dice-chips
#   INTERFACE  Kenney's Interface Sounds, opengameart.org/content/interface-sounds
#   WOOD       "Wood and metal sound effects volume 2",
#              opengameart.org/content/wood-and-metal-sound-effects-volume-2
#
# Each clip is cut to start on its first sound (so it can be timed to the
# motion it goes with) and its trailing silence dropped. It is softened:
# the top end rolled off, where the recordings are bright and clicky, and
# the first few milliseconds of its attack eased in. Then it is brought to
# the same average loudness as the others, its peaks kept well down, and
# written as mono MP3, which every browser decodes. Gains between sounds
# are set in client/src/lib/sound.svelte.ts, not here.
# Needs ffmpeg with libmp3lame.
set -euo pipefail

if [ $# -ne 3 ]; then
	sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
	exit 1
fi
casino=$(find "$1" -name 'card-place-1.ogg' -exec dirname {} \; | head -1)
ui=$(find "$2" -name 'glass_001.ogg' -exec dirname {} \; | head -1)
wood=$(find "$3" -name 'wood1.aif' -not -path '*__MACOSX*' -exec dirname {} \; | head -1)
out=$(cd "$(dirname "$0")/../client/src/lib/sounds" && pwd)

# make NAME SOURCE [START END]: one clip, optionally cut from START to END
# seconds of its source first.
make() {
	local name=$1 src=$2 cut=""
	if [ $# -eq 4 ]; then cut="atrim=$3:$4,asetpts=PTS-STARTPTS,"; fi
	local trim="${cut}silenceremove=start_periods=1:start_threshold=-42dB,areverse,silenceremove=start_periods=1:start_threshold=-54dB,areverse"
	local soften="highpass=f=70,treble=g=-5:f=3200,lowpass=f=7000,afade=t=in:d=0.004"
	local levels mean peak gain
	levels=$(ffmpeg -hide_banner -nostats -i "$src" -af "$trim,$soften,volumedetect" -f null - 2>&1)
	mean=$(echo "$levels" | sed -n 's/.*mean_volume: \(-\{0,1\}[0-9.]*\) dB.*/\1/p')
	peak=$(echo "$levels" | sed -n 's/.*max_volume: \(-\{0,1\}[0-9.]*\) dB.*/\1/p')
	# Average loudness of -21 dB, but no peak above -3 dB.
	gain=$(awk -v m="$mean" -v p="$peak" 'BEGIN { g = -21 - m; if (p + g > -3) g = -3 - p; printf "%.2f", g }')
	ffmpeg -hide_banner -loglevel error -y -i "$src" \
		-af "$trim,$soften,volume=${gain}dB" \
		-ac 1 -ar 44100 -c:a libmp3lame -b:a 80k "$out/$name.mp3"
	echo "$name.mp3  (${gain} dB)"
}

# Cards
for i in 1 2 3 4; do make "card-place-$i" "$casino/card-place-$i.ogg"; done
make card-flick-1 "$casino/card-slide-1.ogg"
make card-flick-2 "$casino/card-slide-5.ogg"
make card-flick-3 "$casino/card-slide-6.ogg"
make card-slide-1 "$casino/card-slide-2.ogg"
make card-slide-2 "$casino/card-slide-3.ogg"
make card-slide-3 "$casino/card-slide-8.ogg"
for i in 1 2 3 4; do make "card-sweep-$i" "$casino/card-shove-$i.ogg"; done
# The shuffle is seven bursts; each clip is two of them.
make card-shuffle-1 "$casino/card-shuffle.ogg" 0.05 0.78
make card-shuffle-2 "$casino/card-shuffle.ogg" 0.88 1.62
make card-shuffle-3 "$casino/card-shuffle.ogg" 2.25 3.06

# Chips
for i in 1 2 3; do make "chip-lay-$i" "$casino/chip-lay-$i.ogg"; done
for i in 1 2 3 4 5 6; do make "chips-stack-$i" "$casino/chips-stack-$i.ogg"; done
for i in 1 2 3 4 5 6; do make "chips-handle-$i" "$casino/chips-handle-$i.ogg"; done

# Dice
for i in 1 2 3 4; do make "die-$i" "$casino/die-throw-$i.ogg"; done

# Wood: a short knock (pieces, tokens), a ringing clack (tiles), a
# clatter (pieces taken, tiles washed), a double knock and a light tap.
make wood-knock-1 "$wood/wood16.aif"
make wood-knock-2 "$wood/wood17.aif"
make wood-knock-3 "$wood/wood6.aif"
make wood-clack-1 "$wood/wood5.aif"
make wood-clack-2 "$wood/wood7.aif"
make wood-clack-3 "$wood/wood14.aif"
make wood-clatter-1 "$wood/wood3.aif"
make wood-clatter-2 "$wood/wood4.aif"
make wood-clatter-3 "$wood/wood8.aif"
make wood-double "$wood/wood2.aif"
make wood-tap "$wood/wood15.aif"

# Chimes
make chime-turn "$ui/glass_001.ogg"
make chime-ask "$ui/question_003.ogg"
make chime-win "$ui/confirmation_002.ogg"
make chime-lose "$ui/question_002.ogg"
make chime-draw "$ui/question_004.ogg"
make tick "$ui/pluck_002.ogg"
