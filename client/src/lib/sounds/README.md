# Game sounds

Short recordings the tables play (see `../sound.svelte.ts`), cut from three
free sound packs by `scripts/sounds.sh`. All three are public domain (CC0):
no credit is required, but here it is.

- Cards, chips and dice: **Casino Audio** by Kenney (kenney.nl),
  opengameart.org/content/54-casino-sound-effects-cards-dice-chips
- Chimes and the score tick: **Interface Sounds** by Kenney (kenney.nl),
  opengameart.org/content/interface-sounds
- Wooden knocks, clacks and clatters: **Wood and metal sound effects
  volume 2**, opengameart.org/content/wood-and-metal-sound-effects-volume-2

A sound with several takes is numbered (`card-place-1.mp3`,
`card-place-2.mp3`…); each play picks one. To change which recording a sound
uses, change `scripts/sounds.sh` and run it again; to change how loud it is,
or when it plays, change `sound.svelte.ts`.
