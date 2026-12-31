<!--
	The Nightlight mark and wordmark. With `compact`, the wordmark is only
	read aloud on narrow screens, leaving the header room for its links.
-->
<script lang="ts">
	let { compact = false }: { compact?: boolean } = $props();
</script>

<svg width="22" height="22" viewBox="0 0 120 120" aria-hidden="true">
	<rect width="120" height="120" rx="27" fill="#211a14" />
	<path d="M60 6v24" stroke="#6b5c4a" stroke-width="5" />
	<path d="M34 60c0-16 11-28 26-28s26 12 26 28z" fill="#f2b84b" />
	<path d="M38 60L18 98h84L82 60z" fill="#ffd77a" opacity=".22" />
	<ellipse cx="60" cy="100" rx="42" ry="10" fill="#ffd77a" opacity=".45" />
	<ellipse cx="60" cy="61" rx="10" ry="4" fill="#fff4cf" />
</svg>
<span class={['text-[13px] font-bold tracking-[0.14em] uppercase', compact && 'max-[25rem]:sr-only']}>Nightlight</span>
