package workspace

import (
	"os"

	"github.com/egoist/mygo"
)

func Run() error {
	// Only the workspace takes the lock; --profile workers enter profile.Run.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	startInTray := workspace.features.StartInTray && !workspace.safeMode && firstDeepLink(os.Args[1:]) == ""
	mygo.Bind(workspace)
	go func() { _ = registerProtocol() }()
	go workspace.autoPruneCaches()
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		workspace.showWindow()
		if link := firstDeepLink(args); link != "" {
			go func() { _ = workspace.navigateActiveProfile(link) }()
		}
	})
	mygo.App.WhenReady(func() {
		// The workspace window runs WebView2 in this process; a crash before the
		// first profile is ready may have come from here, so use software
		// rendering for this process too on that start.
		if workspace.crashFallbackNeeded() {
			_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--autoplay-policy=no-user-gesture-required --disable-gpu")
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "WhatsApp Workspace", Width: 1280, Height: 860,
			MinWidth: 720, MinHeight: 540, StateKey: "workspace",
			BackgroundColor: "#10191d", URL: "/", Hidden: true,
			TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
			Page: mygo.PageOptions{ZoomControl: true},
		})
		workspace.window = win
		win.Page().SetPermissionHandler(func(req mygo.PermissionRequest) bool {
			for _, p := range req.Permissions {
				switch p {
				case mygo.PermissionCamera, mygo.PermissionMicrophone, mygo.PermissionNotifications:
				default:
					return false
				}
			}
			return len(req.Permissions) > 0
		})
		// MyGo restores partially visible windows too. Fit before Show so an
		// oversized/restored window cannot leave its caption controls off-screen.
		if !win.IsMaximized() && !win.IsFullScreen() {
			bounds := win.Bounds()
			area := mygo.Screen.DisplayMatching(bounds).WorkArea
			if area.Width > 0 && area.Height > 0 {
				win.SetMinimumSize(min(720, area.Width), min(540, area.Height))
				win.SetBounds(fitWorkArea(bounds, area))
			}
		}
		trayReady := workspace.setupTray()
		workspace.window.OnClose(func(e *mygo.CloseEvent) {
			if workspace.closing.Load() || !trayReady {
				return
			}
			// Closing the window keeps the app running in the tray, so the
			// profiles keep counting messages; Quit in the tray menu leaves.
			e.PreventDefault()
			workspace.hideWindow()
		})
		go func() {
			if err := workspace.cleanupDeleted(); err != nil {
				WorkerError.Emit(workspace.window, "Pembersihan data profil masih tertunda: "+err.Error())
			}
		}()
		if !startInTray || !trayReady {
			win.Show()
		}
		// Profile placement holds w.mu while dispatching to the main thread.
		// Never acquire that lock from WhenReady.
		go workspace.applyGlobalShortcut()
		go workspace.watchIdleProfiles()
		go workspace.checkUpdatesOnStartup()
	})
	return mygo.App.Run()
}

func fitWorkArea(bounds, area mygo.Rectangle) mygo.Rectangle {
	bounds.Width = min(bounds.Width, area.Width)
	bounds.Height = min(bounds.Height, area.Height)
	bounds.X = max(area.X, min(bounds.X, area.X+area.Width-bounds.Width))
	bounds.Y = max(area.Y, min(bounds.Y, area.Y+area.Height-bounds.Height))
	return bounds
}
