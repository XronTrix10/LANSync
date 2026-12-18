package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"lansync/internal/auth"
	"lansync/internal/client"
	"lansync/internal/clipboard"
	"lansync/internal/discovery"
	"lansync/internal/models"
	"lansync/internal/server"
	"lansync/internal/sys"

	_ "golang.org/x/mobile/bind"
)

var (
	ctx              context.Context
	cancel           context.CancelFunc
	sessionManager   *auth.SessionManager
	androidClient    *client.AndroidClient
	desktopServer    *server.DesktopServer
	clipboardManager *clipboard.ClipboardManager

	mobileDeviceName  = "Android Phone"
	mobileDeviceID    = ""
	currentExposedDir string
	dirMutex          sync.RWMutex

	currentDownloadDir string
	dlMutex            sync.RWMutex

	mobileLocalIP string
	ipMutex       sync.RWMutex

	cbProxy       *androidBridgeProxy
	startupMu     sync.Mutex
	initialized   bool
	serverStarted bool
)

// ── Updated Interface for Kotlin ──
type BridgeCallback interface {
	OnDeviceDropped(ip string)
	OnClipboardDataReceived(data []byte, contentType string)
	OnConnectionRequested(ip string, deviceName string)
	OnDevicesDiscovered(jsonString string)
	OnAutoConnectRequested(ip string, deviceName string, deviceId string)
	OnAutoConnectDisabled(ip string, deviceName string, deviceId string)
	OnTransferProgress(jsonString string)
	OnTransferComplete(id string)
}

type androidBridgeProxy struct{ cb BridgeCallback }

func (p *androidBridgeProxy) OnClipboardReceived(data []byte, contentType string) {
	p.cb.OnClipboardDataReceived(data, contentType)
}

func UpdateLocalIP(ip string) {
	ipMutex.Lock()
	mobileLocalIP = ip
	ipMutex.Unlock()
}

func StartupWithCallback(cb BridgeCallback) {
	startupMu.Lock()
	defer startupMu.Unlock()

	if cbProxy == nil {
		cbProxy = &androidBridgeProxy{cb: cb}
	} else {
		cbProxy.cb = cb
	}

	if initialized {
		return
	}
	initialized = true

	ctx, cancel = context.WithCancel(context.Background())

	sessionManager = auth.NewSessionManager(func(droppedIP string) {
		if cbProxy != nil && cbProxy.cb != nil {
			cbProxy.cb.OnDeviceDropped(droppedIP)
		}
	})

	clipboardManager = clipboard.NewClipboardManager(ctx, sessionManager, true)
	clipboardManager.SetAndroidCallback(cbProxy)

	androidClient = client.NewAndroidClient(ctx, sessionManager)
	androidClient.SetDropCallback(func(ip string) {
		server.CancelTransfersForIP(ip)
		if cbProxy != nil && cbProxy.cb != nil {
			cbProxy.cb.OnDeviceDropped(ip)
		}
	})

	desktopServer = server.NewDesktopServer(sessionManager, clipboardManager)
	desktopServer.SetContext(ctx)
	desktopServer.SetSharedDirProvider(getExposedDir)
	desktopServer.SetDownloadDirProvider(getDownloadDir)
	desktopServer.SetAllowEmptyMissingDir(true)
	desktopServer.SetIdentityProvider(func() models.DeviceIdentity {
		return models.DeviceIdentity{
			DeviceID:   mobileDeviceID,
			DeviceName: mobileDeviceName,
			OS:         "android",
			Type:       "mobile",
			Port:       "34931",
		}
	})
	desktopServer.SetCallbacks(server.ServerCallbacks{
		OnConnectionRequested: func(req models.ConnectionRequest) {
			if cbProxy != nil && cbProxy.cb != nil {
				cbProxy.cb.OnConnectionRequested(req.IP, req.DeviceName)
			}
		},
		OnConnectionLost: func(ip string) {
			if cbProxy != nil && cbProxy.cb != nil {
				cbProxy.cb.OnDeviceDropped(ip)
			}
		},
		OnAutoConnectRequested: func(req models.AutoConnectPayload) {
			if cbProxy != nil && cbProxy.cb != nil {
				cbProxy.cb.OnAutoConnectRequested(req.IP, req.DeviceName, req.DeviceID)
			}
		},
		OnAutoConnectDisabled: func(req models.AutoConnectPayload) {
			if cbProxy != nil && cbProxy.cb != nil {
				cbProxy.cb.OnAutoConnectDisabled(req.IP, req.DeviceName, req.DeviceID)
			}
		},
		OnTransferProgress: func(progress models.TransferProgress) {
			if cbProxy != nil && cbProxy.cb != nil {
				jsonBytes, _ := json.Marshal(progress)
				cbProxy.cb.OnTransferProgress(string(jsonBytes))
			}
		},
		OnTransferComplete: func(id string) {
			if cbProxy != nil && cbProxy.cb != nil {
				cbProxy.cb.OnTransferComplete(id)
			}
		},
	})

	discovery.Start(
		func() string { return mobileDeviceID },
		func() string { return mobileDeviceName },
		"android",
		func() []string {
			ipMutex.RLock()
			defer ipMutex.RUnlock()
			if mobileLocalIP != "" {
				return []string{mobileLocalIP}
			}
			return sys.GetLocalIPs()
		},
		func(devices []discovery.DiscoveredDevice) {
			if cbProxy != nil && cbProxy.cb != nil {
				jsonBytes, _ := json.Marshal(devices)
				cbProxy.cb.OnDevicesDiscovered(string(jsonBytes))
			}
		},
	)
}

func SetDeviceID(id string)     { mobileDeviceID = id }
func SetDeviceName(name string) { mobileDeviceName = name }

func UpdateExposedDir(dir string) {
	dirMutex.Lock()
	currentExposedDir = dir
	dirMutex.Unlock()
}

func UpdateDownloadDir(dir string) {
	dlMutex.Lock()
	currentDownloadDir = dir
	dlMutex.Unlock()
}

func getDownloadDir() string {
	dlMutex.RLock()
	defer dlMutex.RUnlock()
	if currentDownloadDir == "" {
		return "/storage/emulated/0/Download/LANSync"
	}
	return currentDownloadDir
}

func getExposedDir() string {
	dirMutex.RLock()
	defer dirMutex.RUnlock()
	if currentExposedDir == "ROOT" {
		return "/storage/emulated/0"
	}
	if currentExposedDir == "" {
		return "/storage/emulated/0/Download/LANSync"
	}
	return currentExposedDir
}

func ResolveConnection(ip string, accept bool) {
	if desktopServer != nil {
		desktopServer.ResolveConnection(ip, accept)
	}
}

// ── New Outbound Auto-Connect Wrappers ──
func RequestAutoConnect(ip string) error {
	return androidClient.RequestAutoConnect(ip, "34931", mobileDeviceID, mobileDeviceName)
}

func DisableAutoConnect(ip string) error {
	return androidClient.DisableAutoConnect(ip, "34931", mobileDeviceID, mobileDeviceName)
}

func ResolveAutoConnect(ip string, accept bool) {
	if desktopServer != nil {
		desktopServer.ResolveAutoConnect(ip, accept)
	}
}

func RequestConnection(ip string, port string) (string, error) {
	resp, err := androidClient.RequestConnection(ip, port, mobileDeviceID, mobileDeviceName)
	if err != nil {
		return "", err
	}
	jsonBytes, _ := json.Marshal(resp)
	return string(jsonBytes), nil
}

func DisconnectDevice(ip string) {
	token := sessionManager.GetOutboundToken(ip)
	if token != "" {
		req, _ := http.NewRequest("POST", fmt.Sprintf("http://%s:34931/api/disconnect", ip), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		client := http.Client{Timeout: 2 * time.Second}
		go client.Do(req)
	}
	sessionManager.RemoveSession(ip)
	server.CancelTransfersForIP(ip)
}

func GetSessionToken(ip string) string { return sessionManager.GetOutboundToken(ip) }

func ShareMobileClipboard(ip string, port string, data []byte, contentType string) error {
	return clipboardManager.ShareMobileData(ip, port, data, contentType)
}

func GetRemoteFilesJson(ip string, port string, path string) (string, error) {
	result, err := androidClient.GetRemoteFiles(ip, port, path)
	if err != nil {
		return "", err
	}
	jsonBytes, err := json.Marshal(result)
	return string(jsonBytes), err
}

func MakeDirectory(ip string, port string, dir string, name string) error {
	return androidClient.MakeDirectory(ip, port, dir, name)
}

func StartMobileServer() {
	startupMu.Lock()
	if desktopServer == nil || serverStarted {
		startupMu.Unlock()
		return
	}
	serverStarted = true
	startupMu.Unlock()
	go desktopServer.Start("34931")
}

func Shutdown() {
	startupMu.Lock()
	defer startupMu.Unlock()
	// Keep the Go server/session alive across Activity recreations (e.g. Share Sheet).
	// Just detach the destroyed Activity's callback reference.
	if cbProxy != nil {
		cbProxy.cb = nil
	}
}
