//go:build desktop && (windows || (linux && cgo))

package main

import (
	"fmt"
	"os"
	"strings"

	"edda-expediente/frontend"
	"edda-expediente/internal/app"
	"edda-expediente/internal/auth"
	"edda-expediente/internal/crypto"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// DesktopService wraps app.Service with native OS file/folder pickers for Wails v3 IPC.
// Errors are intentionally sanitized and must never contain PHI.
type DesktopService struct {
	*app.Service
	wailsApp *application.App
	window   *application.WebviewWindow
}

// PickDirectory opens a native directory selection dialog and returns the selected path,
// or an empty string if the user cancelled.
func (d *DesktopService) PickDirectory(title, defaultDir string) (string, error) {
	if d.wailsApp == nil {
		return "", nil
	}
	dialog := d.wailsApp.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true)
	if defaultDir != "" {
		if info, err := os.Stat(defaultDir); err == nil && info.IsDir() {
			dialog.SetDirectory(defaultDir)
		}
	}
	if d.window != nil {
		dialog.AttachToWindow(d.window)
	}
	selected, err := dialog.PromptForSingleSelection()
	if err != nil {
		if isDialogCancelled(err) {
			return "", nil
		}
		return "", fmt.Errorf("desktop: select directory: %w", err)
	}
	return selected, nil
}

// PickBackupFile opens a native file picker filtered for Edda encrypted backups (.sqlite.age).
func (d *DesktopService) PickBackupFile(title string) (string, error) {
	if d.wailsApp == nil {
		return "", nil
	}
	dialog := d.wailsApp.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Respaldo cifrado de Edda (*.sqlite.age)", "*.sqlite.age;*.age")
	if d.window != nil {
		dialog.AttachToWindow(d.window)
	}
	selected, err := dialog.PromptForSingleSelection()
	if err != nil {
		if isDialogCancelled(err) {
			return "", nil
		}
		return "", fmt.Errorf("desktop: select backup file: %w", err)
	}
	return selected, nil
}

// PickManifestFile opens a native file picker filtered for backup verification manifests (.meta.json).
func (d *DesktopService) PickManifestFile(title string) (string, error) {
	if d.wailsApp == nil {
		return "", nil
	}
	dialog := d.wailsApp.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Archivo de verificación (*.meta.json)", "*.meta.json;*.json")
	if d.window != nil {
		dialog.AttachToWindow(d.window)
	}
	selected, err := dialog.PromptForSingleSelection()
	if err != nil {
		if isDialogCancelled(err) {
			return "", nil
		}
		return "", fmt.Errorf("desktop: select manifest file: %w", err)
	}
	return selected, nil
}

func isDialogCancelled(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cancelled by user") || strings.Contains(msg, "canceled by user")
}

func runDesktop(vaultDirOverride string) error {
	var settingsPath string
	vaultDir := strings.TrimSpace(vaultDirOverride)
	if vaultDir == "" {
		if sp, err := auth.DefaultSettingsPath(); err == nil {
			settingsPath = sp
			if settings, err := auth.LoadSettings(sp); err == nil && strings.TrimSpace(settings.ActiveVaultDir) != "" {
				if info, statErr := os.Stat(settings.ActiveVaultDir); statErr == nil && info.IsDir() {
					vaultDir = settings.ActiveVaultDir
				}
			}
		}
	}
	if vaultDir == "" {
		var err error
		vaultDir, err = auth.DefaultVaultDir()
		if err != nil {
			return fmt.Errorf("resolve default vault directory: %w", err)
		}
	}
	params := crypto.DefaultArgon2Params()
	authMgr, err := auth.NewManager(vaultDir, params)
	if err != nil {
		return fmt.Errorf("init auth manager: %w", err)
	}
	appSvc, err := app.NewService(authMgr, Version, params)
	if err != nil {
		return fmt.Errorf("init application service: %w", err)
	}
	if settingsPath != "" {
		appSvc.SetSettingsPath(settingsPath)
	}
	distFS, err := frontend.DistFS()
	if err != nil {
		return fmt.Errorf("load embedded frontend assets: %w", err)
	}

	desktopSvc := &DesktopService{Service: appSvc}
	wailsApp := application.New(application.Options{
		Name:        "Edda",
		Description: "Expediente clínico psicológico, local y cifrado.",
		Services: []application.Service{
			application.NewService(desktopSvc),
		},
		Assets: application.AssetOptions{
			// BundledAssetFileServer serves /wails/runtime.js required by bindings generated with -b.
			Handler:        application.BundledAssetFileServer(distFS),
			DisableLogging: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.ouarit.edda",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if desktopSvc.window != nil {
					desktopSvc.window.Restore()
					desktopSvc.window.Focus()
				}
			},
		},
		// Always close SQLite handles cleanly and zeroize keys on shutdown (critical on Windows).
		OnShutdown: func() {
			_ = appSvc.Lock()
		},
	})

	window := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Edda — Expediente clínico psicológico",
		Width:     1180,
		Height:    760,
		MinWidth:  900,
		MinHeight: 620,
		URL:       "/",
		Windows: application.WindowsWindow{
			GeneralAutofillEnabled:  false,
			PasswordAutosaveEnabled: false,
		},
	})

	desktopSvc.wailsApp = wailsApp
	desktopSvc.window = window

	return wailsApp.Run()
}
