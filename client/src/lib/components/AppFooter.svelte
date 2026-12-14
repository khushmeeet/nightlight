<script lang="ts">
	import { resolve } from '$app/paths';
</script>

<footer class="border-t border-line-foot">
	<div class="mx-auto flex max-w-[1072px] gap-4 px-4 pt-3 pb-5 text-xs">
		<a href={resolve('/welcome')} class="text-muted no-underline hover:text-ink">About</a>
		<a href={resolve('/privacy')} class="text-muted no-underline hover:text-ink">Privacy</a>
		<a href="mailto:hello@nightlight.games" class="text-muted no-underline hover:text-ink">Contact</a>
	</div>
</footer>
