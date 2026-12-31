<script lang="ts">
  import { onMount, tick } from "svelte";
  import { on } from "svelte/events";
  import WidgetColorPicker from "./components/WidgetColorPicker.svelte";
  import { loadWidgetColors, setWidgetColor, useDarkInk, widgetColors } from "./lib/widgetColors.svelte";
  import { currentWindow } from "mygo-runtime";
  import { Dialog, RadioGroup, Select, Separator, Switch, Tabs } from "bits-ui";
  import {
    Bell,
    Check,
    ChevronDown,
    CircleCheck,
    CodeXml,
    Download,
    Info,
    Mic,
    Minimize2,
    Minus,
    Monitor,
    Moon,
    Palette,
    Pencil,
    Plus,
    Power,
    RefreshCw,
    Settings,
    Square,
    Sun,
    Trash,
    Volume2,
    Wrench,
    X,
  } from "@lucide/svelte";
  import { Workspace, events, type State, type MediaSettings, type DownloadItem, type DownloadPrompt, type UpdateInfo, type UpdateProgress, type FeatureSettings } from "./lib/mygo";
  import { fileKind, joinPath } from "./lib/downloads";
  import { PROFILE_ICONS } from "./lib/profileIcons";
  import ProfileIcon from "./components/ProfileIcon.svelte";
  import NotificationSettings from "./components/NotificationSettings.svelte";
  import VolumeSettings from "./components/VolumeSettings.svelte";
  import UserscriptSettings from "./components/UserscriptSettings.svelte";
  import AboutSettings from "./components/AboutSettings.svelte";
  import DownloadConfirmModal from "./components/DownloadConfirmModal.svelte";
  import DownloadsModal from "./components/DownloadsModal.svelte";
  import DownloadPreviewBar from "./components/DownloadPreviewBar.svelte";

  type Pending = "startup" | "create" | "rename" | "icon" | "remove" | "activate" | "reload" | "cache" | "devices" | "devtools";
  type Form = "none" | "create" | "rename" | "delete";
  type SettingsTab = "appearance" | "devices" | "notifications" | "volume" | "maintenance" | "about";

  let model = $state<State>({ tabs: [], activeId: "", waiting: [] });
  let loading = $state(true);
  let pending = $state<Pending | null>(null);
  let error = $state("");
  let form = $state<Form>("none");
  let name = $state("");
  let formIcon = $state("message");
  let target = $state<string | null>(null);
  let iconPickerOpen = $state(false);
  let userscriptsOpen = $state(false);
  // The profile runs in a child window placed over the shell; a dialog hides
  // it. This still of the page paints behind the dialog so it never shows an
  // empty background.
  let backdrop = $state("");
  // Child-window bookkeeping lives outside the placement effect: every
  // workspaceChanged push re-runs it, and a re-run must neither recapture from
  // the hidden child nor repeat a resize it already sent.
  let childKey = "";
  let hiddenFor = "";
  let captureSeq = 0;
  let maximized = $state(false);
  let settingsOpen = $state(false);
  let settingsTab = $state<SettingsTab>("appearance");
  let theme = $state<"system" | "light" | "dark">("system");
  const widgetColor = $derived(widgetColors[model.activeId] ?? "");
  let devices = $state<MediaSettings | null>(null);
  let audioId = $state("");
  let videoId = $state("");
  let devicesLoading = $state(false);
  let settingsMessage = $state("");
  let deviceRequest = 0;

  let downloads = $state<DownloadItem[]>([]);
  let downloadDir = $state("");
  let downloadsOpen = $state(false);
  let downloadPrompts = $state<DownloadPrompt[]>([]);
  let promptName = $state("");
  let promptDir = $state("");
  let promptBusy = $state(false);
  let downloadPreviewVisible = $state(false);
  let downloadPreviews = $state<Record<string, string>>({});
  let copiedDownloadId = $state("");
  let appVersion = $state("");
  let updateInfo = $state<UpdateInfo | null>(null);
  let updateBannerDismissed = $state(false);
  let updateChecking = $state(false);
  let updateProgress = $state<UpdateProgress | null>(null);
  let updateNotesOpen = $state(false);
  let features = $state<FeatureSettings>({
    undoSend: false,
    sortDownloads: false,
    privacyBlur: false,
    focusMode: false,
    hideMutedStatus: false,
    webRTCShield: false,
    autoCleanupCache: false,
    disableGpu: false,
    processPerSite: false,
    showShortcut: "",
    proxy: "",
    sortChatDownloads: false,
    compactChatList: false,
    unloadIdle: false,
  });
  let cacheBytes = $state(0);
  let diagnosticsCopied = $state(false);
  let onboardOpen = $state(false);
  let deviceOpen = $state(false);
  let devCamOn = $state(false);
  let devScreenOn = $state(false);
  let devMicOn = $state(false);
  let devMicLevel = $state(0);
  let devMsg = $state("");
  let devCamStream: MediaStream | null = null;
  let devMicStream: MediaStream | null = null;
  let devScreenStream: MediaStream | null = null;
  let devAudioCtx: AudioContext | null = null;
  let devVideo = $state<HTMLVideoElement | null>(null);
  let devScreenVideo = $state<HTMLVideoElement | null>(null);
  let devMicTimer: number | undefined;

  function stopDevCam() {
    devCamStream?.getTracks().forEach((track) => track.stop());
    devCamStream = null;
    if (devVideo) devVideo.srcObject = null;
    devCamOn = false;
  }
  function stopDevScreen() {
    devScreenStream?.getTracks().forEach((track) => track.stop());
    devScreenStream = null;
    if (devScreenVideo) devScreenVideo.srcObject = null;
    devScreenOn = false;
  }
  function stopDevMic() {
    window.clearInterval(devMicTimer);
    devMicStream?.getTracks().forEach((track) => track.stop());
    devMicStream = null;
    void devAudioCtx?.close().catch(() => {});
    devAudioCtx = null;
    devMicOn = false;
    devMicLevel = 0;
  }
  function stopAllDev() {
    stopDevCam();
    stopDevScreen();
    stopDevMic();
  }
  async function toggleDevCam() {
    if (devCamOn) return stopDevCam();
    devMsg = "";
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ video: true });
      devCamStream = stream;
      if (devVideo) {
        devVideo.srcObject = stream;
        await devVideo.play().catch(() => {});
      }
      devCamOn = true;
    } catch (e) {
      devMsg = "Kamera gagal: " + (e instanceof Error ? e.message : String(e));
    }
  }
  async function toggleDevMic() {
    if (devMicOn) return stopDevMic();
    devMsg = "";
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      devMicStream = stream;
      const ctx = new AudioContext();
      devAudioCtx = ctx;
      const source = ctx.createMediaStreamSource(stream);
      const analyser = ctx.createAnalyser();
      analyser.fftSize = 512;
      source.connect(analyser);
      const data = new Uint8Array(analyser.frequencyBinCount);
      devMicTimer = window.setInterval(() => {
        analyser.getByteTimeDomainData(data);
        let peak = 0;
        for (const v of data) peak = Math.max(peak, Math.abs(v - 128));
        devMicLevel = Math.min(100, Math.round((peak / 128) * 100));
      }, 100);
      devMicOn = true;
    } catch (e) {
      devMsg = "Mikrofon gagal: " + (e instanceof Error ? e.message : String(e));
    }
  }
  function testDevSpeaker() {
    try {
      const ctx = new AudioContext();
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.frequency.value = 440;
      gain.gain.value = 0.15;
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start();
      osc.stop(ctx.currentTime + 0.6);
      window.setTimeout(() => void ctx.close().catch(() => {}), 900);
      devMsg = "Nada tes diputar (440 Hz).";
    } catch (e) {
      devMsg = "Speaker gagal: " + (e instanceof Error ? e.message : String(e));
    }
  }
  async function toggleDevScreen() {
    if (devScreenOn) return stopDevScreen();
    devMsg = "";
    try {
      const stream = await navigator.mediaDevices.getDisplayMedia({ video: true });
      devScreenStream = stream;
      if (devScreenVideo) {
        devScreenVideo.srcObject = stream;
        await devScreenVideo.play().catch(() => {});
      }
      stream.getVideoTracks()[0]?.addEventListener("ended", stopDevScreen);
      devScreenOn = true;
    } catch (e) {
      devMsg = "Berbagi layar gagal: " + (e instanceof Error ? e.message : String(e));
    }
  }
  function closeDeviceTest() {
    stopAllDev();
    deviceOpen = false;
  }

  function finishOnboarding() {
    try {
      localStorage.setItem("whatsgui-onboarded", "1");
    } catch {
      // storage unavailable: show again next launch
    }
    onboardOpen = false;
  }

  let view = $state<HTMLElement>();
  let tablist = $state<HTMLDivElement | null>(null);
  let nameField = $state<HTMLInputElement>();
  let promptNameField = $state<HTMLInputElement>();
  let createButton = $state<HTMLButtonElement>();

  const busy = $derived(pending !== null);
  const active = $derived(model.tabs.find((tab) => tab.id === model.activeId) ?? null);
  const totalUnread = $derived(model.tabs.reduce((sum, tab) => sum + (tab.unread || 0), 0));
  let exportQuery = $state("");
  let exportHits = $state<{ file: string; chat: string; line: string }[]>([]);
  let exportMsg = $state("");
  let exportBusy = $state(false);
  async function exportActiveChat() {
    exportBusy = true;
    exportMsg = "";
    try {
      await Workspace.exportCurrentChat();
      exportMsg = "Chat aktif diekspor ke folder arsip.";
    } catch (e) {
      exportMsg = e instanceof Error ? e.message : String(e);
    } finally {
      exportBusy = false;
    }
  }
  async function exportAllChats() {
    exportBusy = true;
    exportMsg = "Ekspor massal berjalan di profil aktif (bisa beberapa menit)...";
    try {
      await Workspace.exportAllChats();
      exportMsg = "Ekspor massal berjalan di latar (bisa beberapa menit); cari arsipnya setelah selesai.";
    } catch (e) {
      exportMsg = e instanceof Error ? e.message : String(e);
    } finally {
      exportBusy = false;
    }
  }
  async function searchExportArchive() {
    exportMsg = "";
    try {
      exportHits = (await Workspace.searchExports(exportQuery)) ?? [];
      if (!exportHits.length) exportMsg = "Tidak ada hasil.";
    } catch (e) {
      exportMsg = e instanceof Error ? e.message : String(e);
    }
  }
  const targetTab = $derived(model.tabs.find((tab) => tab.id === target) ?? null);
  const currentPrompt = $derived(downloadPrompts[0] ?? null);
  const activeDownloadCount = $derived(downloads.filter((item) => item.state === "active").length);
  const latestDownload = $derived(downloads[0] ?? null);
  const promptPreviewPath = $derived.by(() => {
    if (!currentPrompt) return "";
    const trimmed = promptName.trim() || currentPrompt.name;
    if (trimmed === currentPrompt.name && promptDir === currentPrompt.dir) {
      return currentPrompt.path;
    }
    return joinPath(promptDir, trimmed);
  });
  const isModalOpen = $derived(settingsOpen || userscriptsOpen || form !== "none" || iconPickerOpen || downloadsOpen || currentPrompt !== null);
  // A stable primitive, so a workspace push that carries a new object but the
  // same tab does not re-run the placement effect.
  const activeTabId = $derived(model.activeId);
  const selectedAudioLabel = $derived.by(() => {
    if (!audioId) return "Default sistem Windows";
    const found = devices?.audio.find((d) => d.id === audioId);
    return found ? (found.label || `Mikrofon (${found.id.slice(0, 8)}…)`) : "Perangkat tersimpan tidak tersedia";
  });
  const selectedVideoLabel = $derived.by(() => {
    if (!videoId) return "Default sistem Windows";
    const found = devices?.video.find((d) => d.id === videoId);
    return found ? (found.label || `Kamera (${found.id.slice(0, 8)}…)`) : "Perangkat tersimpan tidak tersedia";
  });

  const reason = (e: unknown) => (e instanceof Error ? e.message : String(e));

  async function ensureDownloadPreview(item: DownloadItem) {
    if (item.state !== "done" || item.id in downloadPreviews || fileKind(item.name).tone !== "image") return;
    // Reserve the entry before the IPC call so simultaneous progress updates
    // don't decode the same image more than once.
    downloadPreviews[item.id] = "";
    try {
      downloadPreviews[item.id] = await Workspace.downloadPreview(item.id);
    } catch {
      // The file-type tile remains available when the image can't be read.
    }
  }

  function applyDownloads(list: DownloadItem[]) {
    downloads = list;
    for (const item of list.slice(0, 8)) {
      if (item.state === "done") void ensureDownloadPreview(item);
    }
    void Workspace.downloadDirectory()
      .then((dir) => { if (dir) downloadDir = dir; })
      .catch(() => {});
  }

  async function pickPromptFolder() {
    if (promptBusy) return;
    promptBusy = true;
    try {
      const chosen = await Workspace.pickDownloadDirectory(promptDir);
      if (chosen) promptDir = chosen;
    } catch (e) {
      error = reason(e);
    } finally {
      promptBusy = false;
    }
  }

  async function replyDownloadPrompt(accept: boolean) {
    const prompt = currentPrompt;
    if (!prompt || promptBusy) return;
    promptBusy = true;
    error = "";
    try {
      await Workspace.confirmDownload(
        prompt.id,
        accept,
        accept ? promptDir : "",
        accept ? (promptName.trim() || prompt.name) : "",
      );
      downloadPrompts = downloadPrompts.filter((item) => item.id !== prompt.id);
      if (accept) downloadPreviewVisible = true;
    } catch (e) {
      error = reason(e);
      downloadPrompts = downloadPrompts.filter((item) => item.id !== prompt.id);
    } finally {
      promptBusy = false;
    }
  }

  async function openDownloadsModal() {
    downloadsOpen = true;
    error = "";
    try {
      const [list, dir] = await Promise.all([Workspace.downloads(), Workspace.downloadDirectory()]);
      applyDownloads(list);
      if (dir) downloadDir = dir;
    } catch (e) {
      error = reason(e);
    }
  }

  async function changeDefaultDownloadDir() {
    try {
      const dir = await Workspace.chooseDownloadDirectory();
      if (dir) downloadDir = dir;
    } catch (e) {
      error = reason(e);
    }
  }

  async function openDownloadItem(id: string) {
    try {
      await Workspace.openDownload(id);
    } catch (e) {
      error = reason(e);
    }
  }

  async function showDownloadItem(id: string) {
    try {
      await Workspace.showDownload(id);
    } catch (e) {
      error = reason(e);
    }
  }

  async function copyDownloadPath(id: string, path: string) {
    try {
      await navigator.clipboard.writeText(path);
      copiedDownloadId = id;
      setTimeout(() => {
        if (copiedDownloadId === id) copiedDownloadId = "";
      }, 2000);
    } catch (e) {
      error = reason(e);
    }
  }

  async function run<T>(kind: Pending, fn: () => Promise<T>): Promise<T | undefined> {
    pending = kind;
    error = "";
    try {
      return await fn();
    } catch (e) {
      error = reason(e);
      return undefined;
    } finally {
      pending = null;
    }
  }

  function openForm(next: Form, id: string | null = null, value = "", icon = "message") {
    error = "";
    form = next;
    target = id;
    name = value;
    formIcon = icon || "message";
  }

  async function closeForm() {
    form = "none";
    target = null;
    name = "";
    formIcon = "message";
    await tick();
    const buttons = tablist?.querySelectorAll<HTMLButtonElement>('[role="tab"]');
    const index = model.tabs.findIndex((tab) => tab.id === model.activeId);
    (index >= 0 ? buttons?.[index] : createButton)?.focus();
  }

  async function submitForm(e: SubmitEvent) {
    e.preventDefault();
    const value = name.trim();
    if (!value) {
      error = "Nama profil tidak boleh kosong.";
      nameField?.focus();
      return;
    }
    if (form === "create") {
      const iconChoice = formIcon;
      const next = await run("create", async () => {
        const created = await Workspace.create(value);
        if (iconChoice && iconChoice !== "message" && created.activeId) {
          return Workspace.setIcon(created.activeId, iconChoice);
        }
        return created;
      });
      if (next) {
        model = next;
        await closeForm();
      }
    } else if (form === "rename") {
      const id = target;
      if (!id) return;
      const iconChoice = formIcon;
      const prevIcon = targetTab?.icon || "message";
      const next = await run("rename", async () => {
        const renamed = await Workspace.rename(id, value);
        if (iconChoice !== prevIcon) {
          return Workspace.setIcon(id, iconChoice);
        }
        return renamed;
      });
      if (next) {
        model = next;
        await closeForm();
      }
    }
  }

  async function chooseProfileIcon(id: string, icon: string, closeModal = false) {
    if (busy) return;
    const next = await run("icon", () => Workspace.setIcon(id, icon));
    if (next) {
      model = next;
      if (settingsOpen) settingsMessage = "Ikon profil diperbarui.";
      if (closeModal) iconPickerOpen = false;
    }
  }

  async function confirmRemove() {
    const id = target;
    if (!id) return;
    const next = await run("remove", () => Workspace.remove(id));
    if (next) {
      setWidgetColor(id, "");
      model = next;
      await closeForm();
    }
  }

  async function activate(id: string) {
    if (busy || id === model.activeId) return;
    const next = await run("activate", () => Workspace.activate(id));
    if (next) model = next;
  }

  async function reloadProfile() {
    await run("reload", () => Workspace.reload());
  }

  async function checkForUpdates(manual = false) {
    if (updateChecking) return;
    updateChecking = true;
    if (manual) {
      settingsMessage = "";
      error = "";
    }
    try {
      const info = await Workspace.checkForUpdates();
      updateInfo = info;
      if (info.available) {
        updateBannerDismissed = false;
        if (manual) settingsMessage = `Versi baru v${info.latestVersion} tersedia.`;
      } else if (manual) {
        settingsMessage = `Aplikasi sudah menggunakan versi terbaru (v${info.currentVersion}).`;
      }
    } catch (e) {
      if (manual) error = reason(e);
    } finally {
      updateChecking = false;
    }
  }

  async function installAppUpdate() {
    error = "";
    try {
      await Workspace.installUpdate();
    } catch (e) {
      error = reason(e);
    }
  }

  async function setFeature(key: keyof FeatureSettings, value: boolean) {
    const next = { ...features, [key]: value };
    features = next;
    try {
      await Workspace.setFeatures(next);
    } catch (e) {
      features = { ...next, [key]: !value };
      error = reason(e);
    }
  }

  async function setProfileTheme(value: string) {
    if (!active) return;
    try {
      model = await Workspace.setProfileTheme(active.id, value);
    } catch (e) {
      error = reason(e);
    }
  }

  async function setTextFeature(key: "showShortcut" | "proxy", value: string) {
    const previous = features[key];
    const next = { ...features, [key]: value.trim() };
    features = next;
    try {
      await Workspace.setFeatures(next);
    } catch (e) {
      features = { ...next, [key]: previous };
      error = reason(e);
    }
  }

  async function copyDiagnostics() {
    try {
      const text = await Workspace.diagnostics();
      await navigator.clipboard.writeText(text);
      diagnosticsCopied = true;
      setTimeout(() => (diagnosticsCopied = false), 2000);
    } catch (e) {
      error = reason(e);
    }
  }

  function formatCacheBytes(bytes: number) {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }

  function setTheme(value: "system" | "light" | "dark") {
    theme = value;
    document.documentElement.dataset.theme = value;
    localStorage.setItem("workspace-theme", value);
    void Workspace.setTheme(value).catch(() => {});
  }

  function openSettings() {
    settingsOpen = true;
    settingsMessage = "";
    error = "";
  }

  async function loadDevices(id: string) {
    const request = ++deviceRequest;
    devices = null;
    if (!id) return;
    error = "";
    devicesLoading = true;
    try {
      const result = await Workspace.mediaDevices();
      if (request !== deviceRequest) return;
      devices = result;
      audioId = result.audioId;
      videoId = result.videoId;
    } catch (e) {
      if (request === deviceRequest) error = reason(e);
    } finally {
      if (request === deviceRequest) devicesLoading = false;
    }
  }

  async function saveDevices() {
    settingsMessage = "";
    const ok = await run("devices", async () => {
      await Workspace.setMediaDevices(audioId, videoId);
      return true;
    });
    if (ok) settingsMessage = "Perangkat audio & video disimpan untuk panggilan berikutnya.";
  }

  async function clearCache() {
    settingsMessage = "";
    deviceRequest++;
    devicesLoading = false;
    devices = null;
    const ok = await run("cache", async () => {
      await Workspace.clearCache();
      return true;
    });
    if (ok) {
      settingsMessage = "Cache profil aktif berhasil dibersihkan.";
    }
  }

  $effect(() => {
    const id = activeTabId;
    if (settingsOpen && settingsTab === "devices" && id) void loadDevices(id);
    else {
      deviceRequest++;
      devicesLoading = false;
    }
  });

  // Sync download confirmation fields and focus filename when a prompt opens
  $effect(() => {
    const prompt = currentPrompt;
    if (prompt) {
      promptName = prompt.name;
      promptDir = prompt.dir;
      void tick().then(() => {
        promptNameField?.focus();
        promptNameField?.select();
      });
    }
  });

  // Focus and select input field whenever create or rename modal opens
  $effect(() => {
    if (form === "create" || form === "rename") {
      void tick().then(() => {
        nameField?.focus();
        nameField?.select();
      });
    }
  });

  // Manage child HWND position and hide it behind dialogs. The child window
  // paints over the shell, so hiding it leaves the dialog on an empty
  // background; a still of the page, captured first, stands in for it.
  $effect(() => {
    const el = view;
    const activeId = activeTabId;
    const modalActive = isModalOpen;
    const skipCapture = settingsOpen;
    if (!el) return;

    let cancelled = false;
    const apply = (hide: boolean) => {
      const rect = el.getBoundingClientRect();
      const width = hide ? 0 : Math.round(rect.width);
      const height = hide ? 0 : Math.round(rect.height);
      if (!hide && (!width || !height)) return;
      const x = Math.round(rect.left);
      const y = Math.round(rect.top);
      const scale = window.devicePixelRatio;
      const next = `${activeId}|${x}|${y}|${width}|${height}|${scale}|${hide}`;
      if (next === childKey) return;
      childKey = next;
      void Workspace.resize({ x, y, width, height, scale }).catch((e: unknown) => {
        error = reason(e);
      });
    };

    const capture = (needed: string) => {
      const token = ++captureSeq;
      const release = (still: string) => {
        if (cancelled || token !== captureSeq) return;
        if (still) backdrop = still;
        hiddenFor = needed;
        // The image must paint before the child hides, or the dialog shows
        // the empty background for a frame.
        void tick().then(() => {
          if (cancelled || token !== captureSeq) return;
          apply(true);
        });
      };
      const deadline = window.setTimeout(() => release(""), 1500);
      void Workspace.snapshot()
        .then((still) => {
          window.clearTimeout(deadline);
          release(still ?? "");
        })
        .catch(() => {
          window.clearTimeout(deadline);
          release("");
        });
    };

    const report = () => {
      if (!modalActive) {
        hiddenFor = "";
        backdrop = "";
        apply(false);
        return;
      }
      const needed = activeId || "";
      if (!needed) return; // no profile means nothing to hide or show
      // Settings must not wait for WebView2 capture and JPEG encoding before
      // the child window gets out of the way. Other dialogs keep their still.
      if (skipCapture || hiddenFor) {
        hiddenFor = needed;
        apply(true);
        return;
      }
      capture(needed);
    };

    const observer = new ResizeObserver(report);
    observer.observe(el);
    window.addEventListener("resize", report);
    window.visualViewport?.addEventListener("resize", report);

    let ratio: MediaQueryList | undefined;
    const onRatio = () => {
      ratio?.removeEventListener("change", onRatio);
      report();
      watchRatio();
    };
    const watchRatio = () => {
      ratio = window.matchMedia(`(resolution: ${window.devicePixelRatio}dppx)`);
      ratio.addEventListener("change", onRatio);
    };
    watchRatio();
    report();

    return () => {
      cancelled = true;
      observer.disconnect();
      window.removeEventListener("resize", report);
      window.visualViewport?.removeEventListener("resize", report);
      ratio?.removeEventListener("change", onRatio);
    };
  });

  async function syncMaximized() {
    try {
      maximized = await currentWindow.isMaximized();
    } catch {
      maximized = false;
    }
  }

  async function windowAction(action: "minimize" | "maximize" | "close") {
    try {
      if (action === "close") {
        await currentWindow.close();
        return;
      }
      if (action === "minimize") await currentWindow.minimize();
      else await currentWindow.toggleMaximize();
      await syncMaximized();
    } catch (e) {
      error = reason(e);
    }
  }

  function focusTab(index: number) {
    tablist?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[index]?.focus();
  }

  function onTabsWheel(e: WheelEvent) {
    const el = e.currentTarget as HTMLElement;
    if (e.ctrlKey || e.deltaX || el.scrollWidth <= el.clientWidth) return;
    el.scrollLeft += e.deltaY;
    e.preventDefault();
  }

  // Wheel must stay cancellable so vertical wheel scrolls the strip; register
  // it as a Svelte 5 attachment with passive: false.
  function tabsWheel(node: HTMLElement) {
    return on(node, "wheel", onTabsWheel, { passive: false });
  }

  onMount(() => {
    const storedTheme = localStorage.getItem("workspace-theme");
    setTheme(storedTheme === "dark" || storedTheme === "light" ? storedTheme : "system");
    const offState = events.workspaceChanged.on((next) => {
      model = next;
      if (target && !next.tabs.some((tab) => tab.id === target)) {
        form = "none";
        target = null;
        name = "";
        formIcon = "message";
      }
      if (!active) iconPickerOpen = false;
      downloadPrompts = downloadPrompts.filter((prompt) =>
        next.tabs.some((tab) => tab.id === prompt.profileId),
      );
    });
    const offError = events.workerError.on((text) => {
      error = text;
    });
    const offDownloads = events.downloadsChanged.on((list) => {
      applyDownloads(list);
    });
    const offDownloadUpdated = events.downloadUpdated.on((item) => {
      if (!loading) {
        downloadPreviewVisible = true;
      }
      if (item.state === "done") void ensureDownloadPreview(item);
    });
    const offDownloadPrompt = events.downloadPrompted.on((prompt) => {
      if (!downloadPrompts.some((item) => item.id === prompt.id)) {
        downloadPrompts = [...downloadPrompts, prompt];
      }
    });
    const offUpdateAvailable = events.updateAvailable.on((info) => {
      updateInfo = info;
      updateBannerDismissed = false;
    });
    const offUpdateProgress = events.updateProgressChanged.on((prog) => {
      updateProgress = prog;
      if (prog.stage === "error" && prog.error) {
        error = prog.error;
      }
    });

    const onResize = () => void syncMaximized();
    window.addEventListener("resize", onResize);
    void syncMaximized();

    try {
      if (!localStorage.getItem("whatsgui-onboarded")) onboardOpen = true;
    } catch {
      // ignore storage errors
    }

    void (async () => {
      const next = await run("startup", () => Workspace.state());
      if (next) {
        loadWidgetColors(next);
        model = next;
      }
      loading = false;
      try {
        const [list, dir, pendingPrompts, ver, savedFeatures, cacheSize] = await Promise.all([
          Workspace.downloads(),
          Workspace.downloadDirectory(),
          Workspace.pendingDownloads(),
          Workspace.appVersion(),
          Workspace.features(),
          Workspace.cacheSize(),
        ]);
        if (typeof cacheSize === "number") cacheBytes = cacheSize;
        applyDownloads(list);
        if (dir) downloadDir = dir;
        if (pendingPrompts.length) downloadPrompts = pendingPrompts;
        if (ver) appVersion = ver;
        if (savedFeatures) features = savedFeatures;
      } catch {
        // Non-fatal on startup
      }
    })();

    return () => {
      offState();
      offError();
      offDownloads();
      offDownloadUpdated();
      offDownloadPrompt();
      offUpdateAvailable();
      offUpdateProgress();
      window.removeEventListener("resize", onResize);
    };
  });
</script>

<div
  class="app"
  class:widget-tint={!!widgetColor}
  class:dark-ink={widgetColor && useDarkInk(widgetColor)}
  style:--widget-color={widgetColor || undefined}
>
  <!-- Titlebar Tabs and Window Captions -->
  <header class="titlebar">
    <Tabs.Root
      value={model.activeId}
      onValueChange={(id) => {
        if (id) void activate(id);
      }}
      activationMode="automatic"
      class="tabs-root"
    >
      <Tabs.List class="tabs" aria-label="Profil WhatsApp" bind:ref={tablist} {@attach tabsWheel}>
        {#each model.tabs as tab (tab.id)}
          {@const color = widgetColors[tab.id]}
          <Tabs.Trigger
            value={tab.id}
            id={`tab-${tab.id}`}
            class={color ? `tab widget-tint${useDarkInk(color) ? " dark-ink" : ""}` : "tab"}
            style={color ? `--widget-color: ${color}` : undefined}
            title={tab.name}
            aria-label={tab.unread > 0 ? `${tab.name}, ${tab.unread} belum dibaca` : tab.name}
          >
            <ProfileIcon icon={tab.icon} size={13} class="tab-icon" />
            <span class="tab-label">{tab.name}</span>
            {#if tab.unread > 0}
              <span class="tab-count" aria-hidden="true">{tab.unread > 99 ? "99+" : tab.unread}</span>
            {/if}
          </Tabs.Trigger>
        {/each}
      </Tabs.List>
    </Tabs.Root>

    {#if model.tabs.length > 1 && totalUnread > 0}
      <span
        class="tab-count total-unread"
        title={`${totalUnread} belum dibaca lintas akun`}
        aria-label={`${totalUnread} belum dibaca lintas akun`}
      >{totalUnread > 99 ? "99+" : totalUnread}</span>
    {/if}
    {#if (model.waiting?.length ?? 0) > 0}
      <span
        class="tab-count total-unread"
        title={model.waiting.map((item) => `${item.profile}: ${item.chat}`).join("\n")}
        aria-label={`${model.waiting.length} chat menunggu balasan`}
      >⏳ {model.waiting.length}</span>
    {/if}

    <button
      type="button"
      class="tab-add"
      bind:this={createButton}
      onclick={() => openForm("create")}
      disabled={busy}
      aria-label="Tambah Profil Baru"
      title="Tambah Profil Baru"
    >
      <Plus size={13} strokeWidth={2.1} aria-hidden="true" />
    </button>
    <div class="drag-space" aria-hidden="true"></div>
    <div class="captions">
      <button
        type="button"
        class="caption"
        onclick={() => windowAction("minimize")}
        aria-label="Minimalkan jendela"
        title="Minimalkan"
      >
        <Minus size={12} strokeWidth={1.8} aria-hidden="true" />
      </button>
      <button
        type="button"
        class="caption"
        onclick={() => windowAction("maximize")}
        aria-label={maximized ? "Pulihkan jendela" : "Maksimalkan jendela"}
        title={maximized ? "Pulihkan" : "Maksimalkan"}
      >
        {#if maximized}
          <Minimize2 size={11} strokeWidth={1.8} aria-hidden="true" />
        {:else}
          <Square size={10} strokeWidth={1.8} aria-hidden="true" />
        {/if}
      </button>
      <button
        type="button"
        class="caption caption-close"
        onclick={() => windowAction("close")}
        aria-label="Tutup jendela"
        title="Tutup"
      >
        <X size={13} strokeWidth={1.8} aria-hidden="true" />
      </button>
    </div>
  </header>

  <!-- Profile Identity & Icon-Only Action Toolbar -->
  <div class="toolbar" aria-busy={busy}>
    <div class="profile-header">
      {#if active}
        <button
          type="button"
          class="profile-icon-btn"
          disabled={busy}
          onclick={() => {
            error = "";
            iconPickerOpen = true;
          }}
          title={`Ubah ikon profil "${active.name}"`}
          aria-label={`Ubah ikon profil ${active.name}`}
        >
          <ProfileIcon icon={active.icon} size={14} strokeWidth={2} />
        </button>
        <h1 class="profile-title" title={active.name}>{active.name}</h1>
        {#if active.unread > 0}
          <span class="profile-unread-pill">{active.unread} belum dibaca</span>
        {/if}
      {:else}
        <span class="profile-empty-hint">Belum ada profil aktif</span>
      {/if}
    </div>

    <div class="toolbar-actions">
      {#if active}
        <div class="action-cluster">
          <button
            class="toolbar-btn toolbar-btn-icon"
            type="button"
            disabled={busy}
            onclick={reloadProfile}
            title="Muat ulang halaman profil (F5)"
            aria-label="Muat ulang halaman profil"
          >
            <RefreshCw size={14} strokeWidth={1.9} class="t-icon {pending === 'reload' ? 'spin' : ''}" aria-hidden="true" />
          </button>

          <button
            class="toolbar-btn toolbar-btn-icon"
            type="button"
            disabled={busy}
            onclick={() => active && openForm("rename", active.id, active.name, active.icon || "message")}
            title="Ganti nama profil"
            aria-label="Ganti nama profil"
          >
            <Pencil size={14} strokeWidth={1.9} class="t-icon" aria-hidden="true" />
          </button>

          <button
            class="toolbar-btn toolbar-btn-icon toolbar-btn-danger"
            type="button"
            disabled={busy}
            onclick={() => active && openForm("delete", active.id)}
            title="Hapus profil"
            aria-label="Hapus profil"
          >
            <Trash size={14} strokeWidth={1.9} class="t-icon" aria-hidden="true" />
          </button>
        </div>

        <Separator.Root orientation="vertical" class="toolbar-separator" decorative />
      {/if}

      <button
        class="toolbar-btn toolbar-btn-icon"
        type="button"
        disabled={busy}
        aria-label="Lihat daftar unduhan"
        aria-expanded={downloadsOpen}
        onclick={openDownloadsModal}
        title="Daftar unduhan"
      >
        <Download size={14} strokeWidth={1.9} class="t-icon" aria-hidden="true" />
        {#if activeDownloadCount > 0}
          <span class="toolbar-count-pill">{activeDownloadCount}</span>
        {/if}
      </button>

      <button
        class="toolbar-btn toolbar-btn-icon"
        type="button"
        disabled={busy}
        aria-label="Userscript"
        aria-expanded={userscriptsOpen}
        onclick={() => {
          error = "";
          userscriptsOpen = true;
        }}
        title="Userscript"
      >
        <CodeXml size={14} strokeWidth={1.9} class="t-icon" aria-hidden="true" />
      </button>

      <button
        class="toolbar-btn toolbar-btn-icon"
        type="button"
        disabled={busy}
        aria-label="Pengaturan"
        aria-expanded={settingsOpen}
        onclick={openSettings}
        title="Pengaturan"
      >
        <Settings size={14} strokeWidth={1.9} class="t-icon" aria-hidden="true" />
      </button>

      <button
        class="toolbar-btn toolbar-btn-icon toolbar-btn-danger"
        type="button"
        onclick={() => void Workspace.quit()}
        aria-label="Keluar dari aplikasi"
        title="Keluar sepenuhnya dari aplikasi"
      >
        <Power size={14} strokeWidth={1.9} class="t-icon" aria-hidden="true" />
      </button>
    </div>
  </div>

  <!-- Global Error Banner -->
  {#if error}
    <div class="app-alert" role="alert">
      <div class="alert-icon">
        <Info size={14} strokeWidth={2} aria-hidden="true" />
      </div>
      <p class="alert-text">{error}</p>
      <button class="alert-close" type="button" onclick={() => (error = "")} aria-label="Tutup notifikasi error">
        <X size={13} strokeWidth={2} aria-hidden="true" />
      </button>
    </div>
  {/if}

  <!-- App Update Banner -->
  {#if updateInfo?.available && !updateBannerDismissed}
    <div class="update-banner" role="status">
      <p class="update-banner-text">
        {#if updateProgress?.stage === "downloading"}
          Mengunduh pembaruan v{updateInfo.latestVersion}…
          {#if updateProgress.total > 0}
            ({Math.round((updateProgress.downloaded / updateProgress.total) * 100)}%)
          {/if}
        {:else}
          Pembaruan tersedia: <strong>v{updateInfo.latestVersion}</strong> (saat ini v{updateInfo.currentVersion})
        {/if}
      </p>
      <div class="update-banner-actions">
        {#if updateInfo.notes}
          <button class="btn btn-secondary btn-xs" type="button" onclick={() => (updateNotesOpen = true)}>
            Catatan Rilis
          </button>
        {/if}
        <button
          class="btn btn-primary btn-xs"
          type="button"
          disabled={updateProgress?.stage === "downloading" || updateProgress?.stage === "ready"}
          onclick={installAppUpdate}
        >
          {updateInfo.canAutoInstall ? "Pasang & Mulai Ulang" : "Unduh Pembaruan"}
        </button>
        <button class="btn btn-secondary btn-xs" type="button" onclick={() => (updateBannerDismissed = true)}>
          Nanti
        </button>
      </div>
    </div>
  {/if}

  <!-- DEVICE TEST MODAL -->
<Dialog.Root bind:open={deviceOpen} onOpenChange={(open) => { deviceOpen = open; if (!open) { stopAllDev(); devMsg = ""; } }}>
  <Dialog.Portal>
    <Dialog.Overlay class="modal-backdrop" />
    <Dialog.Content class="modal" aria-labelledby="device-title">
      <div class="modal-header">
        <div class="modal-header-info">
          <div>
            <Dialog.Title id="device-title" class="modal-title">Tes Perangkat</Dialog.Title>
            <p class="modal-desc">Pastikan kamera, mikrofon, speaker, dan berbagi layar berfungsi.</p>
          </div>
        </div>
      </div>
      <div style="display:flex; flex-direction:column; gap:12px;">
        <div style="display:flex; gap:8px; flex-wrap:wrap;">
          <button class="btn btn-secondary" type="button" onclick={toggleDevCam}>{devCamOn ? "Matikan Kamera" : "Tes Kamera"}</button>
          <button class="btn btn-secondary" type="button" onclick={toggleDevMic}>{devMicOn ? "Matikan Mikrofon" : "Tes Mikrofon"}</button>
          <button class="btn btn-secondary" type="button" onclick={testDevSpeaker}>Tes Speaker</button>
          <button class="btn btn-secondary" type="button" onclick={toggleDevScreen}>{devScreenOn ? "Stop Berbagi Layar" : "Tes Berbagi Layar"}</button>
        </div>
        {#if devMicOn}
          <div>
            <div style="font-size:12px; margin-bottom:4px;">Level mikrofon: {devMicLevel}%</div>
            <div style="height:8px; background:var(--border); border-radius:4px; overflow:hidden;">
              <div style="height:100%; width:{devMicLevel}%; background:var(--accent);"></div>
            </div>
          </div>
        {/if}
        <video bind:this={devVideo} autoplay playsinline muted style="display:{devCamOn ? 'block' : 'none'}; width:100%; max-height:240px; border-radius:8px; background:#000;"></video>
        <video bind:this={devScreenVideo} autoplay playsinline muted style="display:{devScreenOn ? 'block' : 'none'}; width:100%; max-height:240px; border-radius:8px; background:#000;"></video>
        {#if devMsg}
          <p class="modal-desc">{devMsg}</p>
        {/if}
      </div>
      <div class="modal-footer">
        <div class="modal-footer-btns">
          <Dialog.Close class="btn btn-primary" type="button" onclick={closeDeviceTest}>Tutup</Dialog.Close>
        </div>
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<!-- FIRST-RUN WIZARD MODAL -->
  <Dialog.Root bind:open={onboardOpen}>
    <Dialog.Portal>
      <Dialog.Overlay class="modal-backdrop" />
      <Dialog.Content class="modal modal-sm" aria-labelledby="onboard-title">
        <div class="modal-header">
          <div class="modal-header-info">
            <div>
              <Dialog.Title id="onboard-title" class="modal-title">Selamat Datang di WhatsGUI</Dialog.Title>
              <p class="modal-subtitle">Beberapa hal singkat sebelum mulai.</p>
            </div>
          </div>
          <Dialog.Close class="modal-close-btn" type="button" aria-label="Tutup" title="Tutup (Esc)">
            <X size={14} strokeWidth={2} />
          </Dialog.Close>
        </div>
        <div class="modal-body">
          <ul class="info-alert" style="display:block; margin:0; padding-left:28px;">
            <li>Setiap tab adalah profil WhatsApp dengan sesi WebView2 sendiri.</li>
            <li>Klik ikon tray untuk membuka jendela; tutup jendela = tetap berjalan di tray.</li>
            <li>Atur tema, notifikasi, DND, dan fitur tambahan di Pengaturan.</li>
            <li>Pembaruan aplikasi ada di Pengaturan → Pemeliharaan.</li>
          </ul>
        </div>
        <div class="modal-footer">
          <div class="modal-footer-btns">
            <Dialog.Close class="btn btn-primary" type="button" onclick={finishOnboarding}>
              Mulai
            </Dialog.Close>
          </div>
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>

  <!-- RELEASE NOTES MODAL -->
  <Dialog.Root bind:open={updateNotesOpen}>
    <Dialog.Portal>
      <Dialog.Overlay class="modal-backdrop" />
      <Dialog.Content class="modal modal-lg" aria-labelledby="update-notes-title">
        <div class="modal-header">
          <div class="modal-header-info">
            <div>
              <Dialog.Title id="update-notes-title" class="modal-title">
                Catatan Rilis v{updateInfo?.latestVersion}
              </Dialog.Title>
              <p class="modal-subtitle">Perubahan sejak versi v{updateInfo?.currentVersion}.</p>
            </div>
          </div>
          <Dialog.Close class="modal-close-btn" type="button" aria-label="Tutup catatan rilis" title="Tutup (Esc)">
            <X size={14} strokeWidth={2} />
          </Dialog.Close>
        </div>
        <div class="modal-body">
          <pre class="update-notes-text">{updateInfo?.notes}</pre>
        </div>
        <div class="modal-footer">
          <div class="modal-footer-btns">
            {#if updateInfo?.available}
              <button
                class="btn btn-primary"
                type="button"
                disabled={updateProgress?.stage === "downloading" || updateProgress?.stage === "ready"}
                onclick={() => {
                  updateNotesOpen = false;
                  void installAppUpdate();
                }}
              >
                {updateInfo.canAutoInstall ? "Pasang & Mulai Ulang" : "Unduh Pembaruan"}
              </button>
            {/if}
            <Dialog.Close class="btn btn-secondary" type="button">Tutup</Dialog.Close>
          </div>
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>

  <!-- PROFILE ICON PICKER MODAL -->
  <Dialog.Root bind:open={iconPickerOpen}>
    <Dialog.Portal>
      <Dialog.Overlay class="modal-backdrop" />
      <Dialog.Content class="modal modal-sm" aria-labelledby="icon-picker-title">
        <div class="modal-header">
          <div class="modal-header-info">
            <div>
              <Dialog.Title id="icon-picker-title" class="modal-title">Pilih Ikon Profil</Dialog.Title>
              <p class="modal-subtitle">
                {#if active}
                  Kustomisasi ikon untuk profil <strong>{active.name}</strong>
                {/if}
              </p>
            </div>
          </div>
          <Dialog.Close class="modal-close-btn" type="button" aria-label="Tutup pemilih ikon" title="Tutup (Esc)">
            <X size={14} strokeWidth={2} />
          </Dialog.Close>
        </div>

        <div class="modal-body">
          {#if active}
            <div class="icon-picker-grid" role="listbox" aria-label="Daftar ikon profil">
              {#each PROFILE_ICONS as opt (opt.id)}
                {@const selected = (active.icon || "message") === opt.id}
                <button
                  type="button"
                  class="icon-picker-cell"
                  class:selected
                  disabled={busy}
                  onclick={() => void chooseProfileIcon(active.id, opt.id, true)}
                  title={opt.label}
                  aria-label={opt.label}
                  aria-selected={selected}
                  role="option"
                >
                  <ProfileIcon icon={opt.id} size={18} strokeWidth={1.9} />
                  <span class="icon-picker-label">{opt.label}</span>
                </button>
              {/each}
            </div>
          {/if}
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>

  <!-- USERSCRIPT MODAL (Toolbar Action next to Settings) -->
  <Dialog.Root bind:open={userscriptsOpen}>
    <Dialog.Portal>
      <Dialog.Overlay class="modal-backdrop" />
      <Dialog.Content class="modal modal-lg" aria-labelledby="userscripts-title">
        <div class="modal-header">
          <div class="modal-header-info">
            <div>
              <Dialog.Title id="userscripts-title" class="modal-title">Userscript</Dialog.Title>
              <p class="modal-subtitle">Kelola skrip JavaScript kustom untuk WhatsApp Web.</p>
            </div>
          </div>
          <Dialog.Close class="modal-close-btn" type="button" aria-label="Tutup userscript" title="Tutup (Esc)">
            <X size={14} strokeWidth={2} />
          </Dialog.Close>
        </div>

        <div class="modal-body">
          <UserscriptSettings hasActiveProfile={Boolean(active)} onReloadActive={reloadProfile} />
        </div>

        <div class="modal-footer">
          <div class="modal-footer-btns">
            <Dialog.Close class="btn btn-primary" type="button">
              Selesai
            </Dialog.Close>
          </div>
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>

  <!-- SETTINGS MODAL (Two-column Desktop Settings with Bits UI) -->
  <Dialog.Root bind:open={settingsOpen}>
    <Dialog.Portal>
      <Dialog.Overlay class="modal-backdrop" />
      <Dialog.Content class="modal modal-settings" aria-labelledby="settings-title">
        <div class="modal-header">
          <div class="modal-header-info">
            <div>
              <Dialog.Title id="settings-title" class="modal-title">Pengaturan</Dialog.Title>
              <p class="modal-subtitle">
                {#if active}
                  Profil aktif: <strong>{active.name}</strong>
                {:else}
                  Konfigurasi aplikasi WhatsGUI
                {/if}
              </p>
            </div>
          </div>
          <Dialog.Close class="modal-close-btn" type="button" aria-label="Tutup pengaturan" title="Tutup (Esc)">
            <X size={14} strokeWidth={2} />
          </Dialog.Close>
        </div>

        <Tabs.Root bind:value={settingsTab} orientation="vertical" class="settings-shell">
          <Tabs.List class="settings-nav" aria-label="Kategori Pengaturan">
            <Tabs.Trigger value="appearance" class="settings-nav-item">
              <Palette size={15} strokeWidth={1.9} />
              <span>Tampilan</span>
            </Tabs.Trigger>
            <Tabs.Trigger value="devices" class="settings-nav-item">
              <Mic size={15} strokeWidth={1.9} />
              <span>Audio &amp; Video</span>
            </Tabs.Trigger>
            <Tabs.Trigger value="notifications" class="settings-nav-item">
              <Bell size={15} strokeWidth={1.9} />
              <span>Notifikasi</span>
            </Tabs.Trigger>
            <Tabs.Trigger value="volume" class="settings-nav-item">
              <Volume2 size={15} strokeWidth={1.9} />
              <span>Volume</span>
            </Tabs.Trigger>
            <Tabs.Trigger value="maintenance" class="settings-nav-item">
              <Wrench size={15} strokeWidth={1.9} />
              <span>Pemeliharaan</span>
            </Tabs.Trigger>
            <Tabs.Trigger value="about" class="settings-nav-item">
              <Info size={15} strokeWidth={1.9} />
              <span>Tentang</span>
            </Tabs.Trigger>
          </Tabs.List>

          <div class="settings-content-pane">
            <Tabs.Content value="appearance" class="settings-sections">
              <section class="settings-section">
                <header class="settings-section-head">
                  <div>
                    <h3 class="settings-section-title">Tema Antarmuka</h3>
                    <p class="settings-section-desc">Diterapkan ke jendela aplikasi dan halaman WhatsApp Web.</p>
                  </div>
                </header>

                <RadioGroup.Root
                  value={theme}
                  onValueChange={(val) => {
                    if (val === "system" || val === "light" || val === "dark") setTheme(val);
                  }}
                  class="theme-card-grid"
                  aria-label="Pilih tema aplikasi"
                >
                  <RadioGroup.Item value="system" class="theme-card">
                    <Monitor size={16} strokeWidth={1.8} />
                    <span class="theme-card-label">Sistem</span>
                    <span class="theme-card-sub">Ikuti Windows</span>
                  </RadioGroup.Item>
                  <RadioGroup.Item value="light" class="theme-card">
                    <Sun size={16} strokeWidth={1.8} />
                    <span class="theme-card-label">Terang</span>
                    <span class="theme-card-sub">Mode siang</span>
                  </RadioGroup.Item>
                  <RadioGroup.Item value="dark" class="theme-card">
                    <Moon size={16} strokeWidth={1.8} />
                    <span class="theme-card-label">Gelap</span>
                    <span class="theme-card-sub">Mode malam</span>
                  </RadioGroup.Item>
                </RadioGroup.Root>
              </section>

              {#if active && settingsTab === "appearance"}
                {#key active.id}
                  <section class="settings-section">
                    <header class="settings-section-head">
                      <div>
                        <h3 class="settings-section-title">Tema WhatsApp Profil Aktif</h3>
                        <p class="settings-section-desc">Khusus profil <strong>{active.name}</strong>; "Ikuti tema aplikasi" memakai tema global di atas.</p>
                      </div>
                    </header>
                    <select
                      class="modal-input"
                      aria-label="Tema WhatsApp profil aktif"
                      value={active.theme || ""}
                      onchange={(e) => void setProfileTheme(e.currentTarget.value)}
                    >
                      <option value="">Ikuti tema aplikasi</option>
                      <option value="light">Terang</option>
                      <option value="dark">Gelap</option>
                    </select>
                  </section>
                  <WidgetColorPicker profile={active} />
                {/key}

                <section class="settings-section">
                  <header class="settings-section-head">
                    <div>
                      <h3 class="settings-section-title">Ikon Profil Aktif</h3>
                      <p class="settings-section-desc">Pilih ikon yang tampil di tab dan bilah atas untuk <strong>{active.name}</strong>.</p>
                    </div>
                  </header>

                  <div class="icon-picker-strip" role="listbox" aria-label="Pilih ikon profil aktif">
                    {#each PROFILE_ICONS as opt (opt.id)}
                      {@const selected = (active.icon || "message") === opt.id}
                      <button
                        type="button"
                        class="icon-picker-cell"
                        class:selected
                        disabled={busy}
                        onclick={() => void chooseProfileIcon(active.id, opt.id, false)}
                        title={opt.label}
                        aria-label={opt.label}
                        aria-selected={selected}
                        role="option"
                      >
                        <ProfileIcon icon={opt.id} size={15} strokeWidth={1.9} />
                      </button>
                    {/each}
                  </div>
                </section>
              {/if}
            </Tabs.Content>

            <Tabs.Content value="devices" class="settings-sections">
              {#if !active}
                <div class="info-alert">
                  <p>Pilih profil terlebih dahulu untuk mengonfigurasi perangkat audio dan video.</p>
                </div>
              {:else if devicesLoading && !devices}
                <div class="loading-state">
                  <span class="loading-spinner"></span>
                  <span>Mendeteksi perangkat audio dan video…</span>
                </div>
              {:else}
                <section class="settings-section">
                  <header class="settings-section-head">
                    <div>
                      <h3 class="settings-section-title">Perangkat Panggilan</h3>
                      <p class="settings-section-desc">Jika perangkat dicabut, profil otomatis kembali ke default Windows.</p>
                    </div>
                  </header>

                  <div class="setting-list">
                    <div class="setting-item">
                      <div class="setting-item-info">
                        <span class="setting-item-label">Mikrofon</span>
                        <p class="setting-item-desc">Perangkat input suara untuk telepon &amp; pesan suara.</p>
                      </div>
                      <Select.Root
                        type="single"
                        bind:value={audioId}
                        disabled={busy || devicesLoading || !devices}
                      >
                        <Select.Trigger class="bits-select-trigger device-select" aria-label="Pilih mikrofon">
                          <span class="bits-select-value">{selectedAudioLabel}</span>
                          <ChevronDown size={13} class="bits-select-chevron" />
                        </Select.Trigger>
                        <Select.Portal>
                          <Select.Content class="bits-select-content" sideOffset={4}>
                            <Select.Item class="bits-select-item" value="" label="Default sistem Windows">
                              {#snippet children({ selected })}
                                <span>Default sistem Windows</span>
                                {#if selected}<Check size={13} />{/if}
                              {/snippet}
                            </Select.Item>
                            {#if audioId && !devices?.audio.some((device) => device.id === audioId)}
                              <Select.Item class="bits-select-item" value={audioId} label="Perangkat tersimpan tidak tersedia">
                                {#snippet children({ selected })}
                                  <span>Perangkat tersimpan tidak tersedia</span>
                                  {#if selected}<Check size={13} />{/if}
                                {/snippet}
                              </Select.Item>
                            {/if}
                            {#each devices?.audio ?? [] as device (device.id)}
                              {@const label = device.label || `Mikrofon (${device.id.slice(0, 8)}…)`}
                              <Select.Item class="bits-select-item" value={device.id} {label}>
                                {#snippet children({ selected })}
                                  <span>{label}</span>
                                  {#if selected}<Check size={13} />{/if}
                                {/snippet}
                              </Select.Item>
                            {/each}
                          </Select.Content>
                        </Select.Portal>
                      </Select.Root>
                    </div>

                    <div class="setting-item">
                      <div class="setting-item-info">
                        <span class="setting-item-label">Kamera</span>
                        <p class="setting-item-desc">Perangkat video untuk panggilan video WhatsApp.</p>
                      </div>
                      <Select.Root
                        type="single"
                        bind:value={videoId}
                        disabled={busy || devicesLoading || !devices}
                      >
                        <Select.Trigger class="bits-select-trigger device-select" aria-label="Pilih kamera">
                          <span class="bits-select-value">{selectedVideoLabel}</span>
                          <ChevronDown size={13} class="bits-select-chevron" />
                        </Select.Trigger>
                        <Select.Portal>
                          <Select.Content class="bits-select-content" sideOffset={4}>
                            <Select.Item class="bits-select-item" value="" label="Default sistem Windows">
                              {#snippet children({ selected })}
                                <span>Default sistem Windows</span>
                                {#if selected}<Check size={13} />{/if}
                              {/snippet}
                            </Select.Item>
                            {#if videoId && !devices?.video.some((device) => device.id === videoId)}
                              <Select.Item class="bits-select-item" value={videoId} label="Perangkat tersimpan tidak tersedia">
                                {#snippet children({ selected })}
                                  <span>Perangkat tersimpan tidak tersedia</span>
                                  {#if selected}<Check size={13} />{/if}
                                {/snippet}
                              </Select.Item>
                            {/if}
                            {#each devices?.video ?? [] as device (device.id)}
                              {@const label = device.label || `Kamera (${device.id.slice(0, 8)}…)`}
                              <Select.Item class="bits-select-item" value={device.id} {label}>
                                {#snippet children({ selected })}
                                  <span>{label}</span>
                                  {#if selected}<Check size={13} />{/if}
                                {/snippet}
                              </Select.Item>
                            {/each}
                          </Select.Content>
                        </Select.Portal>
                      </Select.Root>
                    </div>
                  </div>

                  <div class="settings-section-footer">
                    <button
                      class="btn btn-secondary btn-xs"
                      type="button"
                      disabled={busy || devicesLoading || !active}
                      onclick={() => loadDevices(model.activeId)}
                    >
                      <RefreshCw size={12} class={devicesLoading ? "spin" : ""} />
                      <span>{devicesLoading ? "Mendeteksi…" : "Deteksi Ulang"}</span>
                    </button>
                    <button
                      class="btn btn-primary btn-xs"
                      type="button"
                      disabled={busy || devicesLoading || !devices}
                      onclick={saveDevices}
                    >
                      Simpan Perangkat
                    </button>
                  </div>
                </section>
              {/if}
            </Tabs.Content>

            <Tabs.Content value="notifications" class="settings-sections">
              {#if settingsTab === "notifications"}
                {#key activeTabId}
                  <NotificationSettings profile={active} />
                {/key}
              {/if}
            </Tabs.Content>

            <Tabs.Content value="volume" class="settings-sections">
              {#if settingsTab === "volume" && active}
                {#key activeTabId}
                  <VolumeSettings profile={active} />
                {/key}
              {:else if !active}
                <p class="settings-section-desc">Pilih profil untuk mengatur volume.</p>
              {/if}
            </Tabs.Content>

            <Tabs.Content value="maintenance" class="settings-sections">
              <section class="settings-section">
                <header class="settings-section-head">
                  <div>
                    <h3 class="settings-section-title">Fitur Tambahan</h3>
                    <p class="settings-section-desc">Perilaku opsional pada semua profil WhatsApp.</p>
                  </div>
                </header>

                <div class="setting-list">
                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Undo Send</span>
                      <p class="setting-item-desc">Tahan Enter 5 detik sebelum mengirim, dengan tombol Batalkan dan Enter kedua untuk mengirim langsung.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.undoSend}
                      onCheckedChange={(checked) => void setFeature("undoSend", checked)}
                      aria-label="Undo Send"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Kelompokkan Unduhan per Jenis</span>
                      <p class="setting-item-desc">Simpan unduhan baru ke subfolder Dokumen, Gambar, Video, Audio, Arsip, atau Lainnya.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.sortDownloads}
                      onCheckedChange={(checked) => void setFeature("sortDownloads", checked)}
                      aria-label="Kelompokkan unduhan per jenis"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Arsip Chat</span>
                      <p class="setting-item-desc">Ekspor chat aktif atau sampai 100 chat dari profil aktif ke folder arsip (teks), lalu cari isinya.</p>
                    </div>
                    <div style="display:flex; gap:8px; flex-wrap:wrap;">
                      <button class="btn btn-secondary" type="button" disabled={exportBusy} onclick={exportActiveChat}>Ekspor Chat Aktif</button>
                      <button class="btn btn-secondary" type="button" disabled={exportBusy} onclick={exportAllChats}>Ekspor Semua Chat</button>
                    </div>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Cari Arsip Chat</span>
                      <p class="setting-item-desc">Cari kata kunci di semua file ekspor (maksimal 100 hasil).</p>
                      <div style="display:flex; gap:8px; margin-top:6px;">
                        <input type="search" placeholder="Kata kunci..." bind:value={exportQuery} onkeydown={(e) => { if (e.key === "Enter") void searchExportArchive(); }} style="flex:1; padding:4px 8px; border-radius:6px; border:1px solid var(--border); background:transparent; color:inherit;" />
                        <button class="btn btn-secondary" type="button" onclick={searchExportArchive}>Cari</button>
                      </div>
                      {#if exportMsg}<p class="setting-item-desc">{exportMsg}</p>{/if}
                      {#if exportHits.length}
                        <ul style="margin:6px 0 0; padding-left:16px; max-height:160px; overflow:auto; font-size:12px;">
                          {#each exportHits as hit}
                            <li><strong>{hit.chat}</strong>: {hit.line}</li>
                          {/each}
                        </ul>
                      {/if}
                    </div>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Tes Perangkat</span>
                      <p class="setting-item-desc">Uji kamera, mikrofon, speaker, dan berbagi layar di jendela ini.</p>
                    </div>
                    <button class="btn btn-secondary" type="button" onclick={() => { deviceOpen = true; devMsg = ""; }}>Mulai Tes</button>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Daftar Chat Ringkas</span>
                      <p class="setting-item-desc">Persempit kolom daftar chat WhatsApp agar area percakapan lebih lega.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.compactChatList}
                      onCheckedChange={(checked) => void setFeature("compactChatList", checked)}
                      aria-label="Daftar chat ringkas"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Bebaskan RAM Profil Idle</span>
                      <p class="setting-item-desc">Hentikan profil yang tidak dibuka selama 15 menit; profil dimulai lagi saat tabnya dipilih. Notifikasi profil idle berhenti selama dihentikan.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.unloadIdle}
                      onCheckedChange={(checked) => void setFeature("unloadIdle", checked)}
                      aria-label="Bebaskan RAM profil idle"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Folder Unduhan per Chat</span>
                      <p class="setting-item-desc">Simpan unduhan ke subfolder bernama chat yang sedang terbuka (diutamakan daripada pengelompokan per jenis).</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.sortChatDownloads}
                      onCheckedChange={(checked) => void setFeature("sortChatDownloads", checked)}
                      aria-label="Folder unduhan per chat"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Privacy Blur</span>
                      <p class="setting-item-desc">Buramkan daftar chat dan header sampai kursor diarahkan ke sana.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.privacyBlur}
                      onCheckedChange={(checked) => void setFeature("privacyBlur", checked)}
                      aria-label="Privacy Blur"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Focus Mode</span>
                      <p class="setting-item-desc">Samarkan nama dan pratinjau per baris daftar chat (satu baris terbuka saat hover); percakapan yang terbuka tetap terbaca.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.focusMode}
                      onCheckedChange={(checked) => void setFeature("focusMode", checked)}
                      aria-label="Focus Mode"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Sembunyikan Status Bisu</span>
                      <p class="setting-item-desc">Hapus bagian "Muted updates" dari panel Status WhatsApp (eksperimental, bergantung markup WA).</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.hideMutedStatus}
                      onCheckedChange={(checked) => void setFeature("hideMutedStatus", checked)}
                      aria-label="Sembunyikan status bisu"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">WebRTC Shield</span>
                      <p class="setting-item-desc">Samarkan alamat IP host/srflx pada kandidat ICE lokal (eksperimental, bisa mengganggu panggilan).</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.webRTCShield}
                      onCheckedChange={(checked) => void setFeature("webRTCShield", checked)}
                      aria-label="WebRTC Shield"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Matikan Akselerasi GPU</span>
                      <p class="setting-item-desc">Jalankan WebView2 tanpa GPU (--disable-gpu) bila tampilan bermasalah; profil perlu dimulai ulang.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.disableGpu}
                      onCheckedChange={(checked) => void setFeature("disableGpu", checked)}
                      aria-label="Matikan akselerasi GPU"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Satu Proses per Situs</span>
                      <p class="setting-item-desc">Pakai --process-per-site untuk menurunkan pemakaian memori beberapa profil; profil perlu dimulai ulang.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.processPerSite}
                      onCheckedChange={(checked) => void setFeature("processPerSite", checked)}
                      aria-label="Satu proses per situs"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Shortcut Global Tampilkan Jendela</span>
                      <p class="setting-item-desc">Contoh: <code>CmdOrCtrl+Shift+W</code>. Kosongkan untuk menonaktifkan.</p>
                    </div>
                    <input
                      class="modal-input"
                      type="text"
                      aria-label="Shortcut global tampilkan jendela"
                      value={features.showShortcut}
                      placeholder="CmdOrCtrl+Shift+W"
                      onchange={(e) => void setTextFeature("showShortcut", e.currentTarget.value)}
                    />
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Proxy WebView2</span>
                      <p class="setting-item-desc">Kosongkan untuk proxy sistem. Format: <code>host:port</code>, <code>http://host:port</code>, atau <code>socks5://host:port</code>; restart profil agar berlaku.</p>
                    </div>
                    <input
                      class="modal-input"
                      type="text"
                      aria-label="Proxy WebView2"
                      value={features.proxy}
                      placeholder="socks5://127.0.0.1:1080"
                      onchange={(e) => void setTextFeature("proxy", e.currentTarget.value)}
                    />
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Bersihkan Cache Lama Otomatis</span>
                      <p class="setting-item-desc">Hapus berkas cache lebih dari 30 hari saat aplikasi dibuka; data login, cookie, dan IndexedDB tidak disentuh.</p>
                    </div>
                    <Switch.Root
                      class="bits-switch"
                      checked={features.autoCleanupCache}
                      onCheckedChange={(checked) => void setFeature("autoCleanupCache", checked)}
                      aria-label="Bersihkan cache lama otomatis"
                    >
                      <Switch.Thumb class="bits-switch-thumb" />
                    </Switch.Root>
                  </div>
                </div>
              </section>

              <section class="settings-section">
                <header class="settings-section-head">
                  <div>
                    <h3 class="settings-section-title">Pemeliharaan &amp; Diagnostik</h3>
                    <p class="settings-section-desc">Pembaruan aplikasi, pembersihan cache, dan inspektor profil.</p>
                  </div>
                </header>

                <div class="setting-list">
                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Pembaruan Aplikasi (v{appVersion || "0.1.0"})</span>
                      <p class="setting-item-desc">
                        {#if updateInfo?.available}
                          Versi terbaru <strong>v{updateInfo.latestVersion}</strong> tersedia di GitHub Releases.
                        {:else}
                          Periksa rilis terbaru dari GitHub Releases.
                        {/if}
                      </p>
                    </div>
                    <div class="prop-actions-right">
                      {#if updateInfo?.available && updateInfo.notes}
                        <button
                          class="btn btn-secondary btn-xs"
                          type="button"
                          onclick={() => (updateNotesOpen = true)}
                        >
                          Catatan Rilis
                        </button>
                      {/if}
                      <button
                        class="btn btn-secondary btn-xs"
                        type="button"
                        disabled={updateChecking || updateProgress?.stage === "downloading"}
                        onclick={() => void checkForUpdates(true)}
                      >
                        {updateChecking ? "Memeriksa…" : "Periksa"}
                      </button>
                      {#if updateInfo?.available}
                        <button
                          class="btn btn-primary btn-xs"
                          type="button"
                          disabled={updateProgress?.stage === "downloading" || updateProgress?.stage === "ready"}
                          onclick={installAppUpdate}
                        >
                          {updateInfo.canAutoInstall ? "Pasang & Mulai Ulang" : "Unduh"}
                        </button>
                      {/if}
                    </div>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Diagnostik</span>
                      <p class="setting-item-desc">Salin ringkasan versi, OS, profil, toggle fitur, dan pemakaian memori (tanpa isi chat) untuk laporan bug.</p>
                    </div>
                    <button class="btn btn-secondary btn-xs" type="button" onclick={() => void copyDiagnostics()}>
                      {diagnosticsCopied ? "Tersalin" : "Salin Diagnostik"}
                    </button>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Bersihkan Cache Profil</span>
                      <p class="setting-item-desc">Hapus cache media &amp; skrip profil aktif tanpa logout. Ukuran cache: {formatCacheBytes(cacheBytes)}.</p>
                    </div>
                    <button
                      class="btn btn-secondary btn-xs"
                      type="button"
                      disabled={busy || !active}
                      onclick={clearCache}
                    >
                      {pending === "cache" ? "Membersihkan…" : "Bersihkan Cache"}
                    </button>
                  </div>

                  <div class="setting-item">
                    <div class="setting-item-info">
                      <span class="setting-item-label">Alat Pengembang (DevTools)</span>
                      <p class="setting-item-desc">Buka inspektor WebView2 dan konsol profil aktif.</p>
                    </div>
                    <button
                      class="btn btn-secondary btn-xs"
                      type="button"
                      disabled={busy || !active}
                      onclick={() => run("devtools", () => Workspace.openDevTools())}
                    >
                      Buka DevTools
                    </button>
                  </div>
                </div>
              </section>
            </Tabs.Content>

            <Tabs.Content value="about" class="settings-sections">
              <AboutSettings {appVersion} />
            </Tabs.Content>
          </div>
        </Tabs.Root>

        <div class="modal-footer">
          {#if settingsMessage}
            <div class="modal-status-msg success" role="status">
              <CircleCheck size={14} strokeWidth={2} />
              <span>{settingsMessage}</span>
            </div>
          {/if}
          <div class="modal-footer-btns">
            <Dialog.Close class="btn btn-primary" type="button">
              Selesai
            </Dialog.Close>
          </div>
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>

  <!-- FORM MODALS (Create, Rename, Delete) -->
  <Dialog.Root
    open={form !== "none"}
    onOpenChange={(nextOpen) => {
      if (!nextOpen) void closeForm();
    }}
  >
    <Dialog.Portal>
      <Dialog.Overlay class="modal-backdrop" />
      <Dialog.Content class="modal modal-sm">
        {#if form === "create"}
          <div class="modal-header">
            <div class="modal-header-info">
              <div>
                <Dialog.Title class="modal-title">Tambah Profil Baru</Dialog.Title>
                <p class="modal-subtitle">Setiap profil memiliki sesi login dan folder data mandiri.</p>
              </div>
            </div>
            <button class="modal-close-btn" type="button" onclick={() => closeForm()} aria-label="Batal" title="Batal (Esc)">
              <X size={14} strokeWidth={2} />
            </button>
          </div>
          <form onsubmit={submitForm}>
            <div class="modal-body form-stack">
              <div class="form-group">
                <label for="create-profile-name" class="form-label">Nama Profil</label>
                <input
                  id="create-profile-name"
                  class="modal-input"
                  bind:this={nameField}
                  bind:value={name}
                  maxlength="60"
                  autocomplete="off"
                  placeholder="Contoh: Kantor, Toko Online, Pribadi…"
                  required
                />
              </div>

              <div class="form-group">
                <span class="form-label">Ikon Profil</span>
                <div class="icon-picker-strip" role="listbox" aria-label="Pilih ikon profil baru">
                  {#each PROFILE_ICONS as opt (opt.id)}
                    {@const selected = formIcon === opt.id}
                    <button
                      type="button"
                      class="icon-picker-cell"
                      class:selected
                      disabled={busy}
                      onclick={() => (formIcon = opt.id)}
                      title={opt.label}
                      aria-label={opt.label}
                      aria-selected={selected}
                      role="option"
                    >
                      <ProfileIcon icon={opt.id} size={15} strokeWidth={1.9} />
                    </button>
                  {/each}
                </div>
              </div>
            </div>
            <div class="modal-footer">
              <div class="modal-footer-btns">
                <button class="btn btn-secondary" type="button" onclick={() => closeForm()} disabled={busy}>Batal</button>
                <button class="btn btn-primary" type="submit" disabled={busy}>
                  {busy ? "Membuat…" : "Buat Profil"}
                </button>
              </div>
            </div>
          </form>

        {:else if form === "rename"}
          <div class="modal-header">
            <div class="modal-header-info">
              <div>
                <Dialog.Title class="modal-title">Ganti Nama Profil</Dialog.Title>
                <p class="modal-subtitle">Ubah nama atau ikon profil yang tampil di bilah tab.</p>
              </div>
            </div>
            <button class="modal-close-btn" type="button" onclick={() => closeForm()} aria-label="Batal" title="Batal (Esc)">
              <X size={14} strokeWidth={2} />
            </button>
          </div>
          <form onsubmit={submitForm}>
            <div class="modal-body form-stack">
              <div class="form-group">
                <label for="rename-profile-name" class="form-label">Nama Baru</label>
                <input
                  id="rename-profile-name"
                  class="modal-input"
                  bind:this={nameField}
                  bind:value={name}
                  maxlength="60"
                  autocomplete="off"
                  required
                />
              </div>

              <div class="form-group">
                <span class="form-label">Ikon Profil</span>
                <div class="icon-picker-strip" role="listbox" aria-label="Pilih ikon profil">
                  {#each PROFILE_ICONS as opt (opt.id)}
                    {@const selected = formIcon === opt.id}
                    <button
                      type="button"
                      class="icon-picker-cell"
                      class:selected
                      disabled={busy}
                      onclick={() => (formIcon = opt.id)}
                      title={opt.label}
                      aria-label={opt.label}
                      aria-selected={selected}
                      role="option"
                    >
                      <ProfileIcon icon={opt.id} size={15} strokeWidth={1.9} />
                    </button>
                  {/each}
                </div>
              </div>
            </div>
            <div class="modal-footer">
              <div class="modal-footer-btns">
                <button class="btn btn-secondary" type="button" onclick={() => closeForm()} disabled={busy}>Batal</button>
                <button class="btn btn-primary" type="submit" disabled={busy}>
                  {busy ? "Menyimpan…" : "Simpan Perubahan"}
                </button>
              </div>
            </div>
          </form>

        {:else if form === "delete"}
          <div class="modal-header">
            <div class="modal-header-info">
              <div>
                <Dialog.Title class="modal-title">Hapus Profil?</Dialog.Title>
                <p class="modal-subtitle">Tindakan ini permanen dan tidak dapat dibatalkan.</p>
              </div>
            </div>
            <button class="modal-close-btn" type="button" onclick={() => closeForm()} aria-label="Batal" title="Batal (Esc)">
              <X size={14} strokeWidth={2} />
            </button>
          </div>
          <div class="modal-body">
            <p class="delete-warning-text">
              Apakah Anda yakin ingin menghapus profil <strong>“{targetTab?.name ?? ""}”</strong>? Seluruh sesi login WhatsApp Web dan folder data profil ini akan dihapus dari penyimpanan.
            </p>
          </div>
          <div class="modal-footer">
            <div class="modal-footer-btns">
              <button class="btn btn-secondary" type="button" onclick={() => closeForm()} disabled={busy}>Batal</button>
              <button class="btn btn-danger" type="button" onclick={confirmRemove} disabled={busy}>
                {busy ? "Menghapus…" : "Ya, Hapus Profil"}
              </button>
            </div>
          </div>
        {/if}
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>

  <!-- DOWNLOAD CONFIRMATION MODAL -->
  {#if !loading && currentPrompt}
    <DownloadConfirmModal
      prompt={currentPrompt}
      bind:name={promptName}
      previewPath={promptPreviewPath}
      busy={promptBusy}
      bind:nameField={promptNameField}
      onPickFolder={pickPromptFolder}
      onReply={replyDownloadPrompt}
    />
  {/if}

  <!-- DOWNLOADS LIST MODAL -->
  <DownloadsModal
    bind:open={downloadsOpen}
    {downloads}
    {downloadDir}
    previews={downloadPreviews}
    copiedId={copiedDownloadId}
    hasActiveProfile={Boolean(active)}
    onClose={() => (downloadsOpen = false)}
    onCopyPath={copyDownloadPath}
    onShowFolder={showDownloadItem}
    onOpenFile={openDownloadItem}
    onChangeDefaultDir={changeDefaultDownloadDir}
  />

  <!-- Active Profile Viewport (Where native child window is placed) -->
  <div
    id="profile-view"
    class="view"
    role="tabpanel"
    aria-label={active ? active.name : "Tampilan profil"}
    bind:this={view}
  >
    {#if backdrop && isModalOpen}
      <!-- Stands in for the child window while a dialog hides it. -->
      <img class="view-backdrop" src={backdrop} alt="" aria-hidden="true" />
    {/if}
    {#if loading}
      <div class="viewport-placeholder">
        <span class="loading-spinner"></span>
        <p>Memuat profil WhatsApp…</p>
      </div>
    {:else if !model.tabs.length}
      <div class="empty">
        <h2>Belum Ada Profil WhatsApp</h2>
        <p>Mulai dengan menambahkan profil WhatsApp pertama Anda. Setiap profil memiliki sesi akun terpisah.</p>
        <button class="btn btn-primary btn-lg" type="button" onclick={() => openForm("create")} disabled={busy}>
          Buat Profil Pertama
        </button>
      </div>
    {:else if !active}
      <div class="viewport-placeholder">
        <p>Pilih profil di bilah tab atas untuk mulai menggunakan WhatsApp.</p>
      </div>
    {/if}
  </div>

  <!-- Live Download Preview & Path Shelf (outside #profile-view so HWND never covers it) -->
  {#if !loading && downloadPreviewVisible && latestDownload}
    <DownloadPreviewBar
      item={latestDownload}
      previewUrl={downloadPreviews[latestDownload.id] ?? ""}
      copied={copiedDownloadId === latestDownload.id}
      onCopyPath={() => copyDownloadPath(latestDownload.id, latestDownload.path)}
      onShowFolder={() => showDownloadItem(latestDownload.id)}
      onOpenFile={() => openDownloadItem(latestDownload.id)}
      onShowAll={openDownloadsModal}
      onDismiss={() => (downloadPreviewVisible = false)}
    />
  {/if}
</div>
