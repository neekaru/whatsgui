import type { State } from "./mygo";

export const widgetColors = $state<Record<string, string>>({});
const storageKey = (id: string) => `workspace-widget-color:${id}`;

export function loadWidgetColors({ tabs, activeId }: State) {
  // Keep the previous global choice on the active profile only.
  const legacy = localStorage.getItem("workspace-widget-color");
  for (const { id } of tabs) {
    const stored = localStorage.getItem(storageKey(id));
    const color = stored ?? (id === activeId ? legacy : null);
    if (color && /^#[\da-f]{6}$/i.test(color)) {
      widgetColors[id] = color.toLowerCase();
      if (!stored) localStorage.setItem(storageKey(id), color);
    }
  }
  if (legacy) localStorage.removeItem("workspace-widget-color");
}

export function setWidgetColor(id: string, color: string) {
  if (color) {
    widgetColors[id] = color;
    localStorage.setItem(storageKey(id), color);
  } else {
    delete widgetColors[id];
    localStorage.removeItem(storageKey(id));
  }
}

// Choose the higher-contrast foreground using relative sRGB luminance.
export function useDarkInk(color: string) {
  const linear = (offset: number) => {
    const n = parseInt(color.slice(offset, offset + 2), 16) / 255;
    return n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * linear(1) + 0.7152 * linear(3) + 0.0722 * linear(5) > 0.179;
}
