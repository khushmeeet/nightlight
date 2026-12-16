<!--
	The Nightlight mark and wordmark. With `compact`, the wordmark is only
	read aloud on narrow screens, leaving the header room for its links.
-->
<script lang="ts">
	let { compact = false }: { compact?: boolean } = $props();
	const id = `nl-mark-${Math.random().toString(36).slice(2, 8)}`;
</script>

<svg width="20" height="21" viewBox="0 0 20 21" aria-hidden="true">
	<defs>
		<linearGradient {id} x1="0" y1="0" x2="0" y2="1">
			<stop offset="0" stop-color="#2f8a5a" />
			<stop offset="1" stop-color="#1f6a44" />
		</linearGradient>
	</defs>
	<rect x=".5" y="1.5" width="19" height="19" rx="5" fill="#154a30" />
	<rect x=".5" y=".5" width="19" height="19" rx="5" fill="url(#{id})" stroke="#1a5c3a" />
	<circle cx="10" cy="10" r="3.6" fill="#fff" />
	<circle cx="10" cy="3.9" r="1.3" fill="#fff" />
	<circle cx="10" cy="16.1" r="1.3" fill="#fff" />
	<circle cx="3.9" cy="10" r="1.3" fill="#fff" />
	<circle cx="16.1" cy="10" r="1.3" fill="#fff" />
</svg>
<span class={['text-[13px] font-bold tracking-[0.14em] uppercase', compact && 'max-[25rem]:sr-only']}>Nightlight</span>
