package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	stdruntime "runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"lansync/internal/auth"
	"lansync/internal/clipboard"
	"lansync/internal/config"
	"lansync/internal/models"
	"lansync/internal/power"
)

// ── CONTEXT-AWARE TRANSFER REGISTRY ──
var (
	transferMutex   sync.Mutex
	nextTransferID  uint64
	activeTransfers = make(map[string]map[uint64]context.CancelFunc)
)

func registerTransfer(ip string, cancel context.CancelFunc) func() {
	transferMutex.Lock()
	nextTransferID++
	id := nextTransferID
	if activeTransfers[ip] == nil {
		activeTransfers[ip] = make(map[uint64]context.CancelFunc)
	}
	activeTransfers[ip][id] = cancel
	transferMutex.Unlock()

	return func() {
		transferMutex.Lock()
		if m, exists := activeTransfers[ip]; exists {
			delete(m, id)
			if len(m) == 0 {
				delete(activeTransfers, ip)
			}
		}
		transferMutex.Unlock()
	}
}

// CancelTransfersForIP cancels all active inbound upload streams for a peer IP.
func CancelTransfersForIP(ip string) {
	transferMutex.Lock()
	m, exists := activeTransfers[ip]
	if exists {
		delete(activeTransfers, ip)
	}
	transferMutex.Unlock()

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

// ServerCallbacks decouples the HTTP server from Wails (desktop) and gomobile (Android).
type ServerCallbacks struct {
	OnConnectionRequested  func(req models.ConnectionRequest)
	OnConnectionLost       func(ip string)
	OnAutoConnectRequested func(req models.AutoConnectPayload)
	OnAutoConnectDisabled  func(req models.AutoConnectPayload)
	OnCancelTransfers      func(ip string)
	OnTransferProgress     func(progress models.TransferProgress)
	OnTransferComplete     func(id string)
}

type transferProgressTracker struct {
	id          string
	filename    string
	direction   string
	total       int64
	transferred int64
	lastEmit    time.Time
	lastBytes   int64
	onProgress  func(models.TransferProgress)
}

func newTransferProgressTracker(prefix, filename, direction string, total int64, onProgress func(models.TransferProgress)) *transferProgressTracker {
	return &transferProgressTracker{
		id:         fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano()),
		filename:   filename,
		direction:  direction,
		total:      total,
		lastEmit:   time.Now(),
		onProgress: onProgress,
	}
}

func (t *transferProgressTracker) add(n int) {
	if n <= 0 || t.onProgress == nil {
		return
	}
	t.transferred += int64(n)
	now := time.Now()
	elapsed := now.Sub(t.lastEmit).Seconds()
	if elapsed < 0.25 && (t.total <= 0 || t.transferred < t.total) {
		return
	}
	speedBps := 0.0
	if elapsed > 0 {
		speedBps = float64(t.transferred-t.lastBytes) / elapsed
	}
	eta := 0
	if speedBps > 0 && t.total > t.transferred {
		eta = int(float64(t.total-t.transferred) / speedBps)
	}
	percent := 0
	if t.total > 0 {
		percent = int((float64(t.transferred) / float64(t.total)) * 100)
		if percent > 100 {
			percent = 100
		}
	}
	t.onProgress(models.TransferProgress{
		ID:          t.id,
		Filename:    t.filename,
		Total:       t.total,
		Transferred: t.transferred,
		Percent:     percent,
		SpeedMBps:   speedBps / 1024 / 1024,
		ETASeconds:  eta,
		Direction:   t.direction,
	})
	t.lastEmit = now
	t.lastBytes = t.transferred
}

type progressReader struct {
	r       io.Reader
	tracker *transferProgressTracker
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	pr.tracker.add(n)
	return n, err
}

type progressResponseWriter struct {
	http.ResponseWriter
	tracker *transferProgressTracker
}

func (pw *progressResponseWriter) Write(p []byte) (int, error) {
	n, err := pw.ResponseWriter.Write(p)
	pw.tracker.add(n)
	return n, err
}

type DesktopServer struct {
	ctx                context.Context
	sessionManager     *auth.SessionManager
	clipboardManager   *clipboard.ClipboardManager
	powerManager       *power.Manager
	callbacks          ServerCallbacks
	getIdentity        func() models.DeviceIdentity
	getSharedDir       func() string
	getDownloadDir     func() string
	pendingAutoConnect map[string]chan bool
	pendingRequests    map[string]chan bool
	pendingRequestData map[string]models.ConnectionRequest
	SharedDir          string
	allowEmptyMissing  bool
	mu                 sync.Mutex
}

func NewDesktopServer(sm *auth.SessionManager, cm *clipboard.ClipboardManager) *DesktopServer {
	cfg := config.Load()
	startupDir := cfg.SharedDir
	if startupDir == "" {
		startupDir, _ = os.UserHomeDir()
	}

	if stdruntime.GOOS != "android" && stdruntime.GOOS != "ios" {
		homeDir, _ := os.UserHomeDir()
		os.MkdirAll(filepath.Join(homeDir, "Downloads", "LANSync"), 0755)
	}

	return &DesktopServer{
		sessionManager:     sm,
		clipboardManager:   cm,
		pendingAutoConnect: make(map[string]chan bool),
		pendingRequests:    make(map[string]chan bool),
		pendingRequestData: make(map[string]models.ConnectionRequest),
		SharedDir:          startupDir,
	}
}

func (s *DesktopServer) SetContext(ctx context.Context)           { s.ctx = ctx }
func (s *DesktopServer) SetCallbacks(cb ServerCallbacks)          { s.callbacks = cb }
func (s *DesktopServer) SetIdentityProvider(fn func() models.DeviceIdentity) { s.getIdentity = fn }
func (s *DesktopServer) SetSharedDirProvider(fn func() string)    { s.getSharedDir = fn }
func (s *DesktopServer) SetDownloadDirProvider(fn func() string)  { s.getDownloadDir = fn }
func (s *DesktopServer) SetAllowEmptyMissingDir(allow bool)       { s.allowEmptyMissing = allow }
func (s *DesktopServer) SetPowerManager(pm *power.Manager)        { s.powerManager = pm }

func (s *DesktopServer) getBaseDir() string {
	if s.getSharedDir != nil {
		return s.getSharedDir()
	}
	return s.SharedDir
}

func (s *DesktopServer) getDefaultDownloadDir() string {
	if s.getDownloadDir != nil {
		if dir := s.getDownloadDir(); dir != "" {
			return dir
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return s.getBaseDir()
	}
	return filepath.Join(home, "Downloads", "LANSync")
}

func (s *DesktopServer) identity() models.DeviceIdentity {
	if s.getIdentity != nil {
		return s.getIdentity()
	}
	cfg := config.Load()
	name := cfg.DeviceName
	if name == "" {
		name, _ = os.Hostname()
	}
	return models.DeviceIdentity{
		DeviceID:   cfg.DeviceID,
		DeviceName: name,
		OS:         stdruntime.GOOS,
		Type:       "desktop",
		Port:       "34931",
	}
}

func getClientIP(r *http.Request) string {
	clientIP, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		clientIP = r.RemoteAddr
	}
	clientIP = strings.TrimPrefix(clientIP, "::ffff:")
	if clientIP == "::1" {
		clientIP = "127.0.0.1"
	}
	return clientIP
}

func corsHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *DesktopServer) Start(port string) {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/connect", s.handleConnect)
	mux.HandleFunc("/api/identify", s.handleIdentify)
	mux.HandleFunc("/api/ping", s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	mux.HandleFunc("/api/files/list", s.authMiddleware(s.handleListFiles))
	mux.HandleFunc("/api/files/download", s.authMiddleware(s.handleDownload))
	mux.HandleFunc("/api/files/stream", s.authMiddleware(s.handleDownload))
	mux.HandleFunc("/api/files/thumbnail", s.authMiddleware(s.handleThumbnail))
	mux.HandleFunc("/api/files/upload", s.authMiddleware(s.handleUpload))
	mux.HandleFunc("/api/files/mkdir", s.authMiddleware(s.handleMkdir))
	mux.HandleFunc("/api/clipboard/share", s.authMiddleware(s.handleClipboardShare))
	mux.HandleFunc("/api/disconnect", s.authMiddleware(s.handleDisconnect))
	mux.HandleFunc("/api/autoconnect", s.authMiddleware(s.handleAutoConnectRequest))
	mux.HandleFunc("/api/autoconnect/disable", s.authMiddleware(s.handleDisableAutoConnect))
	mux.HandleFunc("/api/files/cancel", s.authMiddleware(s.handleCancel))
	mux.HandleFunc("/api/system/space", s.authMiddleware(s.handleSpace))

	http.ListenAndServe(":"+port, corsHandler(mux))
}

func (s *DesktopServer) handleSpace(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	target := s.getBaseDir()
	if r.URL.Query().Get("target") == "downloads" {
		target = s.getDefaultDownloadDir()
	}
	free, err := getFreeSpaceBytes(target)
	if err != nil {
		http.Error(w, "Unable to determine free space", http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]uint64{
		"free_space": free,
	})
}

func (s *DesktopServer) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clientIP := getClientIP(r)
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" && r.Method == http.MethodGet &&
			(r.URL.Path == "/api/files/thumbnail" || r.URL.Path == "/api/files/download" || r.URL.Path == "/api/files/stream") {
			token = r.URL.Query().Get("token")
		}
		if !s.sessionManager.ValidateInbound(clientIP, token) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *DesktopServer) resolvePath(reqPath string) (string, string, error) {
	if reqPath == "" {
		reqPath = "/"
	}
	cleanVirtual := filepath.Clean("/" + reqPath)
	baseDir := filepath.Clean(s.getBaseDir())
	absPhysical := filepath.Join(baseDir, cleanVirtual)

	rel, err := filepath.Rel(baseDir, absPhysical)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("path traversal denied")
	}
	return absPhysical, cleanVirtual, nil
}

func (s *DesktopServer) handleConnect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req models.ConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	clientIP := getClientIP(r)
	req.IP = clientIP

	decisionChan := make(chan bool)
	s.mu.Lock()
	s.pendingRequests[clientIP] = decisionChan
	s.pendingRequestData[clientIP] = req
	s.mu.Unlock()

	if s.callbacks.OnConnectionRequested != nil {
		s.callbacks.OnConnectionRequested(req)
	}

	select {
	case accepted := <-decisionChan:
		if accepted {
			tokenForA := s.sessionManager.GenerateToken()
			s.sessionManager.RegisterSession(clientIP, tokenForA, req.TokenForB)

			go func(ip, port, token string) {
				for {
					time.Sleep(5 * time.Second)
					if s.sessionManager.GetOutboundToken(ip) != token {
						break
					}
					pingReq, _ := http.NewRequest("GET", fmt.Sprintf("http://%s:%s/api/ping", ip, port), nil)
					pingReq.Header.Set("Authorization", "Bearer "+token)
					client := http.Client{Timeout: 3 * time.Second}

					resp, err := client.Do(pingReq)
					if err != nil || resp.StatusCode != http.StatusOK {
						if resp != nil {
							resp.Body.Close()
						}
						if !s.sessionManager.RemoveSessionIfOutboundToken(ip, token) {
							break
						}
						CancelTransfersForIP(ip)
						if s.callbacks.OnCancelTransfers != nil {
							s.callbacks.OnCancelTransfers(ip)
						}
						if s.callbacks.OnConnectionLost != nil {
							s.callbacks.OnConnectionLost(ip)
						}
						break
					}
					resp.Body.Close()
				}
			}(clientIP, req.Port, req.TokenForB)

			id := s.identity()
			json.NewEncoder(w).Encode(models.ConnectionResponse{
				Accepted:   true,
				TokenForA:  tokenForA,
				DeviceName: id.DeviceName,
				DeviceID:   id.DeviceID,
			})
		} else {
			json.NewEncoder(w).Encode(models.ConnectionResponse{Accepted: false})
		}
	case <-time.After(30 * time.Second):
		json.NewEncoder(w).Encode(models.ConnectionResponse{Accepted: false})
	}

	s.mu.Lock()
	delete(s.pendingRequests, clientIP)
	delete(s.pendingRequestData, clientIP)
	s.mu.Unlock()
}

// GetPendingRequests returns any connection requests currently waiting for a decision.
// Used by the frontend on startup to replay requests that arrived before the WebView mounted.
func (s *DesktopServer) GetPendingRequests() []models.ConnectionRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]models.ConnectionRequest, 0, len(s.pendingRequestData))
	for _, req := range s.pendingRequestData {
		list = append(list, req)
	}
	return list
}

func (s *DesktopServer) handleAutoConnectRequest(w http.ResponseWriter, r *http.Request) {
	var req models.AutoConnectPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	clientIP := getClientIP(r)
	req.IP = clientIP

	decisionChan := make(chan bool)
	s.mu.Lock()
	s.pendingAutoConnect[clientIP] = decisionChan
	s.mu.Unlock()

	if s.callbacks.OnAutoConnectRequested != nil {
		s.callbacks.OnAutoConnectRequested(req)
	}

	select {
	case accepted := <-decisionChan:
		if accepted {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusForbidden)
		}
	case <-time.After(30 * time.Second):
		w.WriteHeader(http.StatusRequestTimeout)
	}

	s.mu.Lock()
	delete(s.pendingAutoConnect, clientIP)
	s.mu.Unlock()
}

func (s *DesktopServer) ResolveAutoConnect(ip string, accept bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, exists := s.pendingAutoConnect[ip]; exists {
		ch <- accept
	}
}

func (s *DesktopServer) handleDisableAutoConnect(w http.ResponseWriter, r *http.Request) {
	var req models.AutoConnectPayload
	json.NewDecoder(r.Body).Decode(&req)
	req.IP = getClientIP(r)

	if s.callbacks.OnAutoConnectDisabled != nil {
		s.callbacks.OnAutoConnectDisabled(req)
	}
	w.WriteHeader(http.StatusOK)
}

func (s *DesktopServer) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	clientIP := getClientIP(r)

	CancelTransfersForIP(clientIP)
	if s.callbacks.OnCancelTransfers != nil {
		s.callbacks.OnCancelTransfers(clientIP)
	}
	s.sessionManager.RemoveSession(clientIP)
	if s.callbacks.OnConnectionLost != nil {
		s.callbacks.OnConnectionLost(clientIP)
	}
	w.WriteHeader(http.StatusOK)
}

func (s *DesktopServer) handleCancel(w http.ResponseWriter, r *http.Request) {
	clientIP := getClientIP(r)

	CancelTransfersForIP(clientIP)
	if s.callbacks.OnCancelTransfers != nil {
		s.callbacks.OnCancelTransfers(clientIP)
	}
	w.WriteHeader(http.StatusOK)
}

func (s *DesktopServer) ResolveConnection(ip string, accept bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, exists := s.pendingRequests[ip]; exists {
		ch <- accept
	}
}

func (s *DesktopServer) handleIdentify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.identity())
}

func (s *DesktopServer) handleListFiles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	absPhysical, cleanVirtual, err := s.resolvePath(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	entries, err := os.ReadDir(absPhysical)
	if err != nil {
		if s.allowEmptyMissing {
			parent := filepath.Dir(cleanVirtual)
			if cleanVirtual == "/" {
				parent = ""
			}
			json.NewEncoder(w).Encode(map[string]interface{}{
				"path":   cleanVirtual,
				"parent": parent,
				"files":  []models.FileInfo{},
			})
			return
		}
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	files := []models.FileInfo{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}

		files = append(files, models.FileInfo{
			Name:    entry.Name(),
			Path:    filepath.ToSlash(filepath.Join(cleanVirtual, entry.Name())),
			Size:    info.Size(),
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime().Format("2006-01-02 15:04"),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})

	parent := filepath.Dir(cleanVirtual)
	if cleanVirtual == "/" {
		parent = ""
	}

	json.NewEncoder(w).Encode(map[string]interface{}{"path": cleanVirtual, "parent": parent, "files": files})
}

func mediaMimeType(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	case ".3gp":
		return "video/3gpp"
	case ".flv":
		return "video/x-flv"
	case ".wmv":
		return "video/x-ms-wmv"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	case ".aac":
		return "audio/aac"
	case ".ogg":
		return "audio/ogg"
	case ".opus":
		return "audio/opus"
	case ".m4a":
		return "audio/mp4"
	case ".wma":
		return "audio/x-ms-wma"
	}
	if detected := mime.TypeByExtension(ext); detected != "" {
		return detected
	}
	return "application/octet-stream"
}

func (s *DesktopServer) handleDownload(w http.ResponseWriter, r *http.Request) {
	absPhysical, _, err := s.resolvePath(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	info, err := os.Stat(absPhysical)
	if err != nil || info.IsDir() {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	f, err := os.Open(absPhysical)
	if err != nil {
		http.Error(w, "Cannot read file", http.StatusInternalServerError)
		return
	}
	defer f.Close()

	filename := filepath.Base(absPhysical)
	isStream := r.URL.Path == "/api/files/stream" || r.URL.Query().Get("stream") == "1"

	if isStream {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, filename))
		w.Header().Set("Content-Type", mediaMimeType(filename))
	} else {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		w.Header().Set("Content-Type", "application/octet-stream")
	}

	if s.powerManager != nil {
		s.powerManager.Acquire()
		defer s.powerManager.Release()
	}

	// Skip transfer progress tracking for streaming/range playback requests.
	if !isStream && s.callbacks.OnTransferProgress != nil {
		tracker := newTransferProgressTracker("srv_ul", filename, "upload", info.Size(), s.callbacks.OnTransferProgress)
		s.callbacks.OnTransferProgress(models.TransferProgress{
			ID:        tracker.id,
			Filename:  filename,
			Total:     info.Size(),
			Direction: "upload",
		})
		if s.callbacks.OnTransferComplete != nil {
			defer s.callbacks.OnTransferComplete(tracker.id)
		}
		http.ServeContent(&progressResponseWriter{ResponseWriter: w, tracker: tracker}, r, filename, info.ModTime(), f)
		return
	}

	http.ServeContent(w, r, filename, info.ModTime(), f)
}

var (
	thumbCacheMu sync.RWMutex
	thumbCache   = make(map[string][]byte)
	thumbKeys    []string
)

const (
	maxThumbCacheEntries = 200
	thumbMaxDim          = 480
	thumbJPEGQuality     = 90
)

func getCachedThumb(key string) ([]byte, bool) {
	thumbCacheMu.RLock()
	data, ok := thumbCache[key]
	thumbCacheMu.RUnlock()
	return data, ok
}

func putCachedThumb(key string, data []byte) {
	if len(data) == 0 || len(data) > 512*1024 {
		return
	}
	thumbCacheMu.Lock()
	defer thumbCacheMu.Unlock()
	if _, exists := thumbCache[key]; !exists {
		if len(thumbKeys) >= maxThumbCacheEntries {
			oldest := thumbKeys[0]
			thumbKeys = thumbKeys[1:]
			delete(thumbCache, oldest)
		}
		thumbKeys = append(thumbKeys, key)
	}
	thumbCache[key] = data
}

// resizeImage downscales using fast area-averaging so thumbnails stay crisp
// on HiDPI/Retina displays without adding external dependencies.
func resizeImage(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		return src
	}
	var nw, nh int
	if w >= h {
		nw = maxDim
		nh = (h * maxDim) / w
	} else {
		nh = maxDim
		nw = (w * maxDim) / h
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		y0 := b.Min.Y + (y*h)/nh
		y1 := b.Min.Y + ((y+1)*h)/nh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		// Cap sample steps per axis for speed on huge 12MP+ photos
		stepY := 1
		if y1-y0 > 3 {
			stepY = (y1 - y0) / 3
		}
		for x := 0; x < nw; x++ {
			x0 := b.Min.X + (x*w)/nw
			x1 := b.Min.X + ((x+1)*w)/nw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			stepX := 1
			if x1-x0 > 3 {
				stepX = (x1 - x0) / 3
			}
			var rSum, gSum, bSum, count uint32
			for sy := y0; sy < y1; sy += stepY {
				for sx := x0; sx < x1; sx += stepX {
					r, g, bl, _ := src.At(sx, sy).RGBA()
					rSum += r
					gSum += g
					bSum += bl
					count++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((rSum / count) >> 8),
				G: uint8((gSum / count) >> 8),
				B: uint8((bSum / count) >> 8),
				A: 255,
			})
		}
	}
	return dst
}

func (s *DesktopServer) handleThumbnail(w http.ResponseWriter, r *http.Request) {
	absPhysical, _, err := s.resolvePath(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	info, err := os.Stat(absPhysical)
	if err != nil || info.IsDir() {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	cacheKey := fmt.Sprintf("%s|%d|%d", absPhysical, info.ModTime().UnixNano(), info.Size())
	w.Header().Set("Cache-Control", "private, max-age=86400")

	if cached, ok := getCachedThumb(cacheKey); ok {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(cached)
		return
	}

	ext := strings.ToLower(filepath.Ext(absPhysical))

	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif":
		f, err := os.Open(absPhysical)
		if err != nil {
			http.Error(w, "Cannot read file", http.StatusInternalServerError)
			return
		}
		defer f.Close()

		img, _, err := image.Decode(f)
		if err != nil {
			// Fallback to serving raw file if decode fails (e.g. unusual encoding).
			_, _ = f.Seek(0, io.SeekStart)
			http.ServeContent(w, r, filepath.Base(absPhysical), info.ModTime(), f)
			return
		}

		thumb := resizeImage(img, thumbMaxDim)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: thumbJPEGQuality}); err != nil {
			http.Error(w, "Failed to encode thumbnail", http.StatusInternalServerError)
			return
		}
		data := buf.Bytes()
		putCachedThumb(cacheKey, data)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(data)
		return

	case ".webp", ".svg", ".bmp", ".ico":
		f, err := os.Open(absPhysical)
		if err != nil {
			http.Error(w, "Cannot read file", http.StatusInternalServerError)
			return
		}
		defer f.Close()
		http.ServeContent(w, r, filepath.Base(absPhysical), info.ModTime(), f)
		return

	case ".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi":
		ffmpeg, err := exec.LookPath("ffmpeg")
		if err != nil {
			http.Error(w, "No video thumbnail generator", http.StatusNotFound)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(
			ctx, ffmpeg,
			"-ss", "0.5",
			"-i", absPhysical,
			"-vframes", "1",
			"-vf", "scale=480:-1",
			"-q:v", "3",
			"-f", "image2pipe",
			"-vcodec", "mjpeg",
			"pipe:1",
		)
		out, err := cmd.Output()
		if err != nil || len(out) == 0 {
			http.Error(w, "Thumbnail failed", http.StatusNotFound)
			return
		}
		putCachedThumb(cacheKey, out)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(out)
		return

	default:
		http.Error(w, "Unsupported media type", http.StatusUnsupportedMediaType)
		return
	}
}

func (s *DesktopServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	var absPhysical string
	var err error
	if r.URL.Query().Get("target") == "downloads" {
		absPhysical = s.getDefaultDownloadDir()
	} else {
		absPhysical, _, err = s.resolvePath(r.URL.Query().Get("dir"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	os.MkdirAll(absPhysical, 0755)

	clientIP := getClientIP(r)

	transferCtx, cancelTransfer := context.WithCancel(r.Context())
	unregister := registerTransfer(clientIP, cancelTransfer)
	defer unregister()
	defer cancelTransfer()

	if s.powerManager != nil {
		s.powerManager.Acquire()
		defer s.powerManager.Release()
	}

	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "Failed to read multipart stream", http.StatusBadRequest)
		return
	}

	var copyFailed error
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			copyFailed = err
			break
		}

		if part.FormName() == "files" {
			filename := filepath.Base(part.FileName())
			if filename == "" || filename == "." || filename == "/" {
				continue
			}

			dst, err := os.Create(filepath.Join(absPhysical, filename))
			if err != nil {
				copyFailed = err
				break
			}
			var reader io.Reader = &ctxReader{r: part, ctx: transferCtx}
			var tracker *transferProgressTracker
			if s.callbacks.OnTransferProgress != nil {
				total := r.ContentLength
				if total < 0 {
					total = 0
				}
				tracker = newTransferProgressTracker("srv_dl", filename, "download", total, s.callbacks.OnTransferProgress)
				s.callbacks.OnTransferProgress(models.TransferProgress{
					ID:        tracker.id,
					Filename:  filename,
					Total:     total,
					Direction: "download",
				})
				reader = &progressReader{r: reader, tracker: tracker}
			}
			_, copyErr := io.Copy(dst, reader)
			dst.Close()
			if tracker != nil && s.callbacks.OnTransferComplete != nil {
				s.callbacks.OnTransferComplete(tracker.id)
			}

			if copyErr != nil {
				os.Remove(dst.Name())
				copyFailed = copyErr
				break
			}
		}
	}

	if copyFailed != nil {
		if transferCtx.Err() != nil {
			http.Error(w, "Transfer cancelled", http.StatusRequestTimeout)
			return
		}
		http.Error(w, fmt.Sprintf("Upload failed: %v", copyFailed), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (s *DesktopServer) handleMkdir(w http.ResponseWriter, r *http.Request) {
	absPhysical, _, err := s.resolvePath(r.URL.Query().Get("dir"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	folderName := r.URL.Query().Get("name")
	if folderName == "" || strings.ContainsAny(folderName, "/\\") || strings.Contains(folderName, "..") {
		http.Error(w, "Invalid folder name", http.StatusBadRequest)
		return
	}

	os.MkdirAll(filepath.Join(absPhysical, folderName), 0755)
	w.WriteHeader(http.StatusOK)
}

func (s *DesktopServer) handleClipboardShare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.clipboardManager.HandleClipboardPost(w, r)
}
