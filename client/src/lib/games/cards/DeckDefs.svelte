<!--
	The classic deck's shared drawings: suit pips, court figures and the
	card backs. Put it once on a page that shows cards; the cards refer to
	its symbols by id.
-->
<script lang="ts">
	import '@fontsource/bodoni-moda/latin-800.css';
	import defs from './deck-defs.svg?raw';
</script>

<svg width="0" height="0" aria-hidden="true" class="absolute">
	<!-- eslint-disable-next-line svelte/no-at-html-tags -- our own drawing, bundled with the app -->
	{@html defs}
</svg>
