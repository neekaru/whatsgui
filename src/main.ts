import { mount } from "svelte";
import App from "./App.svelte";
import "./styles/app.css";

const target = document.getElementById("app");
if (!target) throw new Error("Elemen #app tidak ditemukan");

if (location.pathname === "/" || location.pathname === "/index.html") {
  mount(App, { target });
} else {
  const theme = localStorage.getItem("workspace-theme");
  if (theme === "dark" || theme === "light") document.documentElement.dataset.theme = theme;
  document.title = "404 — Halaman tidak ditemukan";
  target.innerHTML = `
    <main class="empty not-found">
      <strong>404</strong>
      <h1>Halaman tidak ditemukan</h1>
      <p>Periksa koneksi internet Anda, lalu muat ulang halaman.</p>
      <button class="btn btn-primary" type="button">Refresh</button>
    </main>`;
  target.querySelector("button")!.onclick = () => location.reload();
}
