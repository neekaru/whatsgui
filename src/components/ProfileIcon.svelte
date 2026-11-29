<script lang="ts">
  import { resolveProfileIcon } from "../lib/profileIcons";

  interface Props {
    icon?: string;
    size?: number;
    strokeWidth?: number;
    class?: string;
  }

  let { icon = "", size = 14, strokeWidth = 1.9, class: className = "" }: Props = $props();

  const option = $derived(resolveProfileIcon(icon));
  const IconComp = $derived(option.component);
</script>

<IconComp {size} {strokeWidth} class={className} aria-hidden="true" />
