<script lang="ts">
	import { Toggle } from '$lib/components/ui';
	import type { Settings } from '$lib/types';

	interface Props {
		settings: Settings;
		saving: boolean;
		onToggle: () => void;
		onSave: () => void;
	}

	let {
		settings = $bindable(),
		saving,
		onToggle,
		onSave,
	}: Props = $props();

	let savedInterval = $derived(settings.dnsRoute.refreshIntervalHours);
	let localInterval = $state(settings.dnsRoute.refreshIntervalHours || 6);
	let intervalChanged = $derived(localInterval !== savedInterval);

	$effect(() => {
		if (savedInterval > 0) {
			localInterval = savedInterval;
		}
	});

	function handleSave() {
		settings.dnsRoute.refreshIntervalHours = localInterval;
		onSave();
	}
</script>

<div class="setting-row">
	<div class="flex flex-col gap-1">
		<span class="font-medium">Автообновление подписок DNS</span>
		<span class="setting-description">
			Периодически обновлять списки доменов из подписок DNS-маршрутизации
		</span>
	</div>
	<Toggle checked={settings.dnsRoute.autoRefreshEnabled} onchange={() => onToggle()} disabled={saving} />
</div>

{#if settings.dnsRoute.autoRefreshEnabled}
	<div style="padding: 0 0 0.875rem 0;">
		<div class="settings-panel">
			<label for="dnsRefreshInterval">Интервал обновления (часы)</label>
			<div class="inline-form">
				<input
					type="number"
					id="dnsRefreshInterval"
					bind:value={localInterval}
					min="1"
					max="48"
					disabled={saving}
				/>
				{#if intervalChanged}
					<button
						class="btn btn-primary btn-sm"
						onclick={handleSave}
						disabled={saving}
					>
						{saving ? 'Сохранение...' : 'Сохранить'}
					</button>
				{/if}
			</div>
			<p class="form-hint">Рекомендуется от 6 до 24 часов</p>
		</div>
	</div>
{/if}

<style>
	.settings-panel label {
		display: block;
		font-size: 0.875rem;
		font-weight: 500;
		color: var(--text-secondary);
		margin-bottom: 0.5rem;
	}

	.inline-form {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}

	.inline-form input {
		width: 80px;
		padding: 0.5rem 0.75rem;
		background: var(--bg-primary);
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		color: var(--text-primary);
		font-size: 0.875rem;
	}

	.inline-form input:focus {
		outline: none;
		border-color: var(--accent);
	}
</style>
