<template>
	<div
		v-if="showWarning"
		class="alert alert-danger my-4"
		role="alert"
		data-testid="charger-recovery-warning"
	>
		<h5 class="alert-heading">⚠️ Charger Connection Timeout</h5>
		<p class="mb-3">
			The OCPP charger <strong>{{ chargerId }}</strong> did not connect within the expected
			timeout period. This may prevent evcc from starting properly.
		</p>
		<p class="mb-3">
			<strong>Recommendation:</strong> If the charger continues to have connection issues, you can
			wipe all charger definitions and reboot the system. This will allow evcc to start cleanly
			without waiting for charger connections.
		</p>
		<div class="d-flex gap-2">
			<button
				class="btn btn-danger btn-sm"
				:disabled="isWiping"
				@click="confirmWipeChargers"
			>
				<span v-if="isWiping">
					<span class="spinner-border spinner-border-sm me-2" role="status"></span>
					Wiping...
				</span>
				<span v-else>Wipe Chargers &amp; Reboot</span>
			</button>
			<button class="btn btn-outline-secondary btn-sm" @click="dismiss">Dismiss</button>
		</div>
		<p class="small mb-0 mt-3">
			<strong>Note:</strong> Wiping will remove all charger configurations from the database and
			comment them out in your evcc.yaml file. A backup will be created automatically.
		</p>
	</div>
</template>

<script lang="ts">
import { defineComponent } from "vue";
import api from "@/api";

export default defineComponent({
	name: "ChargerRecoveryWarning",
	props: {
		chargerId: { type: String, default: "" },
		visible: { type: Boolean, default: false },
	},
	data() {
		return {
			showWarning: this.visible,
			isWiping: false,
		};
	},
	watch: {
		visible(newVal) {
			this.showWarning = newVal;
		},
	},
	methods: {
		async confirmWipeChargers() {
			const confirmed = confirm(
				"⚠️ WARNING ⚠️\n\n" +
					"This will:\n" +
					"1. Delete ALL charger definitions from the database\n" +
					"2. Comment out the chargers section in evcc.yaml\n" +
					"3. Create a backup of your current configuration\n" +
					"4. REBOOT the system\n\n" +
					"Are you absolutely sure you want to continue?"
			);

			if (!confirmed) {
				return;
			}

			this.isWiping = true;

			try {
				const response = await fetch("/api/recovery/wipe-chargers", {
					method: "POST",
					headers: {
						"Content-Type": "application/json",
					},
				});

				if (!response.ok) {
					const error = await response.json();
					throw new Error(error.error || "Failed to wipe chargers");
				}

				const result = await response.json();
				alert(
					`✓ Success!\n\n${result.message}\n\n` +
						`Deleted ${result.deleted} charger(s) from database.\n` +
						`System will reboot now...`
				);

				// System will reboot, no need to reset state
			} catch (error: any) {
				alert(`✗ Error\n\nFailed to wipe chargers: ${error.message}`);
				this.isWiping = false;
			}
		},
		dismiss() {
			this.showWarning = false;
		},
	},
});
</script>
