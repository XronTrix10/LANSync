package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	stdruntime "runtime"
	"strings"
	"sync"
	"time"

	"lansync/internal/auth"
	"lansync/internal/models"
	"lansync/internal/power"
	"lansync/internal/sys"
)

var (
	clientTransferMutex   sync.Mutex
	nextClientTransferID  uint64
	activeClientTransfers = make(map[string]map[uint64]context.CancelFunc)
)

func registerClientTransfer(ip string, cancel context.CancelFunc) func() {
	clientTransferMutex.Lock()
	nextClientTransferID++
	id := nextClientTransferID
	if activeClientTransfers[ip] == nil {
		activeClientTransfers[ip] = make(map[uint64]context.CancelFunc)
	}
	activeClientTransfers[ip][id] = cancel
	clientTransferMutex.Unlock()

	return func() {
		clientTransferMutex.Lock()
		if m, exists := activeClientTransfers[ip]; exists {
			delete(m, id)
			if len(m) == 0 {
				delete(activeClientTransfers, ip)
			}
		}
		clientTransferMutex.Unlock()
	}
}

func CancelClientTransfersForIP(ip string) {
	clientTransferMutex.Lock()
	m, exists := activeClientTransfers[ip]
	if exists {
		delete(activeClientTransfers, ip)
	}
	clientTransferMutex.Unlock()

	for _, c := range m {
		c()
	}
}

type ctxReader struct {
	r   io.Reader
	ctx context.Context
}

func (cr *ctxReader) Read(p []byte) (int, error) {
	select {
	case <-cr.ctx.Done():
		return 0, cr.ctx.Err()
	default:
		return cr.r.Read(p)
	}
}

type AndroidClient struct {
	ctx              context.Context
	sessionManager   *auth.SessionManager
	powerManager     *power.Manager
	onEvent          func(name string, data ...interface{})
	OnConnectionDrop func(ip string)
}

func NewAndroidClient(ctx context.Context, sm *auth.SessionManager) *AndroidClient {
	return &AndroidClient{ctx: ctx, sessionManager: sm}
}

func (c *AndroidClient) SetPowerManager(pm *power.Manager) {
	c.powerManager = pm
}

func (c *AndroidClient) SetEventEmitter(fn func(name string, data ...interface{})) {
	c.onEvent = fn
}

func (c *AndroidClient) emit(name string, data ...interface{}) {
	if c.onEvent != nil {
		c.onEvent(name, data...)
	}
}

func (c *AndroidClient) SetDropCallback(cb func(string)) {
	c.OnConnectionDrop = cb
}

func (c *AndroidClient) IdentifyDevice(inputIP string) (models.DeviceIdentity, error) {
	portsToTry := []string{"34931", "34932"}

	if strings.Contains(inputIP, ":") {
		parts := strings.Split(inputIP, ":")
		inputIP = parts[0]
		portsToTry = []string{parts[1]}
	}

	for _, port := range portsToTry {
		client := http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(fmt.Sprintf("http://%s:%s/api/identify", inputIP, port))
		if err == nil && resp.StatusCode == http.StatusOK {
			var result models.DeviceIdentity
			json.NewDecoder(resp.Body).Decode(&result)
			result.IP = inputIP
			result.Port = port
			resp.Body.Close()
			return result, nil
		}
	}
	return models.DeviceIdentity{}, fmt.Errorf("Could not reach device")
}

func (c *AndroidClient) RequestConnection(targetIP string, targetPort string, myDeviceID string, myDeviceName string) (models.ConnectionResponse, error) {
	var result models.ConnectionResponse
	tokenForB := c.sessionManager.GenerateToken()

	ips := sys.GetLocalIPs()
	myIP := "127.0.0.1"
	if len(ips) > 0 {
		myIP = ips[0]
	}

	reqPayload := models.ConnectionRequest{
		DeviceIdentity: models.DeviceIdentity{
			DeviceID:   myDeviceID,
			DeviceName: myDeviceName,
			IP:         myIP,
			Port:       "34931",
			OS:         stdruntime.GOOS,
			Type:       "desktop",
		},
		TokenForB: tokenForB,
	}

	jsonData, _ := json.Marshal(reqPayload)
	resp, err := http.Post(fmt.Sprintf("http://%s:%s/api/connect", targetIP, targetPort), "application/json", bytes.NewBuffer(jsonData))
	if err != nil || resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("device did not respond")
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return result, err
	}

	if result.Accepted {
		c.sessionManager.RegisterSession(targetIP, tokenForB, result.TokenForA)
		go c.startHeartbeatLoop(targetIP, targetPort, result.TokenForA)

		if result.DeviceName == "" {
			result.DeviceName = "Unknown Device"
		}
		return result, nil
	}
	return result, fmt.Errorf("connection rejected")
}

func (c *AndroidClient) RequestAutoConnect(targetIP, targetPort, myDeviceID, myDeviceName string) error {
	token := c.sessionManager.GetOutboundToken(targetIP)
	if token == "" {
		return fmt.Errorf("not connected")
	}

	payload := models.AutoConnectPayload{
		DeviceID:   myDeviceID,
		DeviceName: myDeviceName,
	}
	jsonData, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", fmt.Sprintf("http://%s:%s/api/autoconnect", targetIP, targetPort), bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 35 * time.Second} // Wait for user to click
	resp, err := client.Do(req)

	if err != nil {
		return fmt.Errorf("device did not respond")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return nil // They accepted!
	}
	return fmt.Errorf("request rejected")
}

func (c *AndroidClient) DisableAutoConnect(targetIP, targetPort, myDeviceID, myDeviceName string) error {
	token := c.sessionManager.GetOutboundToken(targetIP)
	if token == "" {
		return fmt.Errorf("not connected")
	}

	payload := models.AutoConnectPayload{
		DeviceID:   myDeviceID,
		DeviceName: myDeviceName,
	}
	jsonData, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", fmt.Sprintf("http://%s:%s/api/autoconnect/disable", targetIP, targetPort), bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to disable on remote device")
	}
	return nil
}

func (c *AndroidClient) startHeartbeatLoop(targetIP string, targetPort string, initialToken string) {
	for {
		time.Sleep(5 * time.Second)
		token := c.sessionManager.GetOutboundToken(targetIP)
		if token == "" || token != initialToken {
			return
		}
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://%s:%s/api/ping", targetIP, targetPort), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		client := http.Client{Timeout: 3 * time.Second}

		resp, err := client.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				resp.Body.Close()
			}
			if !c.sessionManager.RemoveSessionIfOutboundToken(targetIP, initialToken) {
				return
			}
			CancelClientTransfersForIP(targetIP)

			if c.OnConnectionDrop != nil {
				c.OnConnectionDrop(targetIP) // Mobile callback
			} else {
				c.emit("connection_lost", targetIP) // Desktop fallback
			}
			return
		}
		resp.Body.Close()
	}
}

func (c *AndroidClient) GetRemoteFiles(targetIP string, targetPort string, targetPath string) (map[string]interface{}, error) {
	if targetPath == "" {
		targetPath = "/"
	}
	baseURL, _ := url.Parse(fmt.Sprintf("http://%s:%s/api/files/list", targetIP, targetPort))
	params := url.Values{}
	params.Add("path", targetPath)
	baseURL.RawQuery = params.Encode()

	req, _ := http.NewRequest("GET", baseURL.String(), nil)
	req.Header.Set("Authorization", "Bearer "+c.sessionManager.GetOutboundToken(targetIP))

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unauthorized")
	}

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	return result, nil
}

func (c *AndroidClient) StreamFileFromAndroid(ip string, port string, path string, destPath string) error {
	baseURL, _ := url.Parse(fmt.Sprintf("http://%s:%s/api/files/download", ip, port))
	params := url.Values{}
	params.Add("path", path)
	baseURL.RawQuery = params.Encode()

	transferCtx, cancelTransfer := context.WithCancel(c.ctx)
	unregister := registerClientTransfer(ip, cancelTransfer)
	defer unregister()
	defer cancelTransfer()

	if c.powerManager != nil {
		c.powerManager.Acquire()
		defer c.powerManager.Release()
	}

	req, _ := http.NewRequestWithContext(transferCtx, "GET", baseURL.String(), nil)
	req.Header.Set("Authorization", "Bearer "+c.sessionManager.GetOutboundToken(ip))
	req.Header.Set("Accept-Encoding", "identity")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("error: %s", resp.Status)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}

	tracker := NewProgressTracker(c.onEvent, resp.Body, filepath.Base(destPath), resp.ContentLength, "dl")
	defer c.emit("transfer_complete", tracker.GetID())

	_, copyErr := io.Copy(f, &ctxReader{r: tracker, ctx: transferCtx})
	f.Close()

	if copyErr != nil {
		os.Remove(destPath)
		if transferCtx.Err() != nil {
			return fmt.Errorf("Transfer was cancelled")
		}
		return copyErr
	}
	return nil
}

func (c *AndroidClient) PullDirectoryRecursive(ip, port, path, destDir string) error {
	result, err := c.GetRemoteFiles(ip, port, path)
	if err != nil {
		return err
	}

	filesInt, ok := result["files"].([]interface{})
	if !ok {
		return nil
	}

	for _, f := range filesInt {
		fileMap := f.(map[string]interface{})
		destPath := filepath.Join(destDir, fileMap["name"].(string))
		if fileMap["isDir"].(bool) {
			os.MkdirAll(destPath, 0755)
			err = c.PullDirectoryRecursive(ip, port, fileMap["path"].(string), destPath)
			if err != nil {
				return err
			}
		} else {
			err = c.StreamFileFromAndroid(ip, port, fileMap["path"].(string), destPath)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *AndroidClient) PushToAndroid(ip, port, targetDir string, filePaths []string) error {
	for _, path := range filePaths {
		if err := c.uploadSingleFile(ip, port, targetDir, path); err != nil {
			return err
		}
	}
	return nil
}

func (c *AndroidClient) PushFolderToAndroid(ip, port, targetDir, localFolder string) error {
	cleanTarget := strings.TrimSuffix(targetDir, "/")
	baseTarget := cleanTarget + "/" + filepath.Base(localFolder)
	return filepath.Walk(localFolder, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		relPath, err := filepath.Rel(localFolder, path)
		if err != nil {
			return err
		}
		relDir := filepath.ToSlash(filepath.Dir(relPath))
		fileTargetDir := baseTarget
		if relDir != "." {
			fileTargetDir = baseTarget + "/" + relDir
		}
		return c.uploadSingleFile(ip, port, fileTargetDir, path)
	})
}

func (c *AndroidClient) uploadSingleFile(ip, port, targetDir, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	stat, _ := file.Stat()

	baseURL, _ := url.Parse(fmt.Sprintf("http://%s:%s/api/files/upload", ip, port))
	params := url.Values{}
	params.Add("dir", targetDir)
	params.Add("name", filepath.Base(filePath))
	baseURL.RawQuery = params.Encode()

	transferCtx, cancelTransfer := context.WithCancel(c.ctx)
	unregister := registerClientTransfer(ip, cancelTransfer)
	defer unregister()
	defer cancelTransfer()

	if c.powerManager != nil {
		c.powerManager.Acquire()
		defer c.powerManager.Release()
	}

	pr, pw := io.Pipe()
	writer := multipart.NewWriter(pw)
	tracker := NewProgressTracker(c.onEvent, file, filepath.Base(filePath), stat.Size(), "ul")

	go func() {
		defer pw.Close()
		defer writer.Close()
		defer c.emit("transfer_complete", tracker.GetID())
		part, _ := writer.CreateFormFile("files", filepath.Base(filePath))
		io.Copy(part, &ctxReader{r: tracker, ctx: transferCtx})
	}()

	req, _ := http.NewRequestWithContext(transferCtx, "POST", baseURL.String(), pr)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.sessionManager.GetOutboundToken(ip))

	client := &http.Client{}
	c.emit("upload_start")
	resp, err := client.Do(req)
	c.emit("upload_complete")

	if err != nil {
		if transferCtx.Err() != nil {
			return fmt.Errorf("Transfer was cancelled")
		}
		return fmt.Errorf("upload failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Server Error %d: %s", resp.StatusCode, string(bodyBytes))
	}
	return nil
}

func (c *AndroidClient) MakeDirectory(ip string, port string, targetDir string, folderName string) error {
	baseURL, _ := url.Parse(fmt.Sprintf("http://%s:%s/api/files/mkdir", ip, port))
	params := url.Values{}
	params.Add("dir", targetDir)
	params.Add("name", folderName)
	baseURL.RawQuery = params.Encode()

	req, _ := http.NewRequest("POST", baseURL.String(), nil)
	req.Header.Set("Authorization", "Bearer "+c.sessionManager.GetOutboundToken(ip))

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("device rejected folder creation")
	}
	return nil
}
