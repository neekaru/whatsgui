import type { Component } from "svelte";
import {
  Briefcase,
  Building,
  Coffee,
  Crown,
  Flame,
  Gamepad2,
  Gem,
  Globe,
  Heart,
  House,
  MessageCircle,
  Phone,
  Rocket,
  ShieldCheck,
  ShoppingBag,
  Sparkles,
  Star,
  Store,
  User,
  Users,
} from "@lucide/svelte";

export interface ProfileIconOption {
  id: string;
  label: string;
  component: Component<{
    size?: number | string;
    strokeWidth?: number | string;
    class?: string;
    "aria-hidden"?: boolean | "true" | "false";
  }>;
}

const DEFAULT_PROFILE_ICON: ProfileIconOption = {
  id: "message",
  label: "Chat",
  component: MessageCircle,
};

export const PROFILE_ICONS: ProfileIconOption[] = [
  DEFAULT_PROFILE_ICON,
  { id: "user", label: "Pribadi", component: User },
  { id: "users", label: "Tim", component: Users },
  { id: "briefcase", label: "Kerja", component: Briefcase },
  { id: "store", label: "Toko", component: Store },
  { id: "shopping-bag", label: "Order", component: ShoppingBag },
  { id: "building", label: "Kantor", component: Building },
  { id: "house", label: "Rumah", component: House },
  { id: "phone", label: "Kontak", component: Phone },
  { id: "heart", label: "Keluarga", component: Heart },
  { id: "star", label: "Favorit", component: Star },
  { id: "sparkles", label: "Utama", component: Sparkles },
  { id: "crown", label: "VIP", component: Crown },
  { id: "gem", label: "Bisnis", component: Gem },
  { id: "shield", label: "Privat", component: ShieldCheck },
  { id: "gamepad", label: "Game", component: Gamepad2 },
  { id: "globe", label: "Publik", component: Globe },
  { id: "coffee", label: "Santai", component: Coffee },
  { id: "rocket", label: "Proyek", component: Rocket },
  { id: "flame", label: "Prioritas", component: Flame },
];

export function resolveProfileIcon(id?: string): ProfileIconOption {
  const clean = (id ?? "").trim().toLowerCase();
  return PROFILE_ICONS.find((item) => item.id === clean) ?? DEFAULT_PROFILE_ICON;
}
