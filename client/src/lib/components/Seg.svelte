<!-- A segmented control: one choice from a few, as radio buttons. -->
<script lang="ts">
	type Option = { value: string; label: string; disabled?: boolean };
	let {
		options,
		value = $bindable(),
		label,
		onchange
	}: {
		options: Option[];
		value: string;
		label: string;
		onchange?: (value: string) => void;
	} = $props();

	let group: HTMLDivElement;

	function pick(v: string) {
		value = v;
		onchange?.(v);
	}

	// Arrow keys move between choices, as in a native radio group.
	function onkeydown(e: KeyboardEvent) {
		const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
		if (!step) return;
		e.preventDefault();
		const enabled = options.filter((o) => !o.disabled);
		const i = enabled.findIndex((o) => o.value === value);
		const next = enabled[(i + step + enabled.length) % enabled.length];
		pick(next.value);
		group.querySelector<HTMLButtonElement>(`[data-value="${CSS.escape(next.value)}"]`)?.focus();
	}
</script>

<div
	bind:this={group}
	role="radiogroup"
	aria-label={label}
	tabindex="-1"
	{onkeydown}
	class="flex flex-wrap gap-[3px] self-start rounded-[9px] border border-line bg-sand p-[3px] shadow-[inset_0_1px_1px_rgba(97,45,0,0.06)]"
>
	{#each options as o (o.value)}
		{@const on = o.value === value}
		<button
			type="button"
			role="radio"
			aria-checked={on}
			tabindex={on ? 0 : -1}
			data-value={o.value}
			disabled={o.disabled}
			onclick={() => pick(o.value)}
			class={[
				'inline-flex min-h-7 cursor-pointer items-center gap-1.5 rounded-[7px] border px-2.5 text-[12.5px] leading-none font-semibold transition-colors duration-150 disabled:cursor-default disabled:opacity-50',
				on
					? 'border-line-strong bg-white text-ink shadow-[0_1px_2px_rgba(97,45,0,0.12)]'
					: 'border-transparent bg-transparent text-ink-soft hover:text-ink'
			]}>{o.label}</button
		>
	{/each}
</div>
