# Sounds

Recordings the boards play as moves land (`../sound.svelte.ts` says which and when). All are CC0, public domain: no credit is required, but here it is.

Each file is named after the sound it plays, with a number for each take: `card-place-2.mp3` is the second recording of a card laid down. A sound plays one of its takes at random.

| Sound | Takes, from the original files |
| --- | --- |
| `shuffle` | `shuffle.wav` from [Playing Card Sounds](https://opengameart.org/content/playing-card-sounds) by Brian MacIntosh |
| `card-slide` | `card-slide-1` to `8` from [Casino Audio](https://kenney.nl/assets/casino-audio) by Kenney |
| `card-place` | `card-place-1` to `4`, Casino Audio |
| `card-sweep` | `card-shove-1` to `4`, Casino Audio |
| `dice` | `dice-throw-1` to `3`, Casino Audio |
| `die` | `die-throw-1` to `4`, Casino Audio |
| `chip` | `chip-lay-1` to `3`, Casino Audio |
| `chips` | `chips-stack-1` to `6`, Casino Audio |
| `chips-rake` | `chips-handle-1`, `5` and `6`, Casino Audio |
| `wood` | `impactWood_light_000` to `004` from [Impact Sounds](https://kenney.nl/assets/impact-sounds) by Kenney |
| `wood-hit` | `impactWood_medium_000` to `004`, Impact Sounds |
| `token` | single bounces cut from `die-throw-1` to `4`, Casino Audio: a plastic die hitting the table (see below) |
| `glass` | `impactGlass_light_000` to `004`, Impact Sounds |
| `tile` | `impactGeneric_light_000` to `004`, Impact Sounds |
| `coins` | `handleCoins` and `handleCoins2` from [RPG Audio](https://kenney.nl/assets/rpg-audio) by Kenney |
| `latch` | `metalLatch`, RPG Audio |
| `win` | `confirmation_002` from [Interface Sounds](https://kenney.nl/assets/interface-sounds) by Kenney |

Each was made mono, trimmed of silence at both ends, faded out over its last 15ms, and encoded as MP3 (Safari can't decode Ogg in Web Audio):

```sh
ffmpeg -i in.ogg -ac 1 -ar 44100 \
  -af "silenceremove=start_periods=1:start_threshold=-50dB:start_silence=0.004,areverse,silenceremove=start_periods=1:start_threshold=-60dB:start_silence=0.02,afade=t=in:d=0.015,areverse" \
  -c:a libmp3lame -q:a 4 out.mp3
```

The card clips (`card-place`, `card-slide`, `card-sweep`), `chips-rake` and `shuffle` are cut further, so each starts on the moment it is heard for and is no longer than the motion it goes with: from 8ms before the clip first comes within 20 dB of its loudest (for `card-place`, within 4 dB: the tap as the card lands, after it slides), for 220ms (`card-place`), 180ms (`card-slide`), 280ms (`card-sweep`), 350ms (`chips-rake`) or 420ms (`shuffle`), fading over the last 80 to 150ms. A deal of 13 cards takes about 480ms, so the riffle ends with it.

The `token` takes are one bounce each, 120ms from just before it, faded over the last 60ms, raised to peak at -3 dB, with the silence before it trimmed: `die-throw-1` at 0.158s, `die-throw-2` at 0.221s, `die-throw-3` at 0.077s and `die-throw-4` at 0.126s.

```sh
ffmpeg -ss 0.150 -t 0.12 -i die-throw-1.ogg -ac 1 -ar 44100 -af "afade=t=in:d=0.002,afade=t=out:st=0.06:d=0.06" hit.wav
```

To change a sound, replace its files, keeping the names; to add one, add its files and a line to `levels` in `../sound.svelte.ts`.
