<script lang="ts">
  import { app } from '../controller.svelte';

  const lead = $derived(app.appName.split('-', 1)[0]);
</script>

<h1 class="brand">{lead}<span>{app.appName.slice(lead.length)}</span></h1>
