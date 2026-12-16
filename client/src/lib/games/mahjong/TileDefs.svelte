<!--
	The Mahjong tiles' faces: one symbol per kind of tile, "mj-m1" to
	"mj-dR". Put it once on a page that shows tiles; Tile refers to the
	symbols by id.
-->
<script lang="ts">
	import '@fontsource/bodoni-moda/latin-800.css';
	import defs from './tile-defs.svg?raw';
</script>

<svg width="0" height="0" aria-hidden="true" class="absolute">
	<defs>
		<!-- eslint-disable-next-line svelte/no-at-html-tags -- our own drawing, bundled with the app -->
		{@html defs}
	</defs>
</svg>
