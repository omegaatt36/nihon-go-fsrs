<script lang="ts">
  // A radio group drawn as tappable segments: one tap per setting instead of a
  // select's open-scroll-pick, and every option visible at once. Native radios
  // underneath keep keyboard and screen-reader behaviour for free.
  let {
    legend,
    options,
    value = $bindable(),
    stacked = false,
    disabled = false,
    onchange,
  }: {
    legend: string;
    options: [string, string][];
    value: string;
    stacked?: boolean;
    disabled?: boolean;
    onchange?: () => void;
  } = $props();

  const name = $props.id();
</script>

<fieldset class="choice" {disabled}>
  <legend>{legend}</legend>
  <div class="seg" class:stacked>
    {#each options as [key, label]}
      <label class:on={value === key}>
        <input type="radio" {name} value={key} checked={value === key} onchange={() => { value = key; onchange?.(); }} />
        <span>{label}</span>
      </label>
    {/each}
  </div>
</fieldset>
