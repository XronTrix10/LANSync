package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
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
}

type DesktopServer struct {
	ctx                context.Context
	sessionManager     *auth.SessionManager
	clipboardManager   *clipboard.ClipboardManager
	callbacks          ServerCallbacks
	getIdentity        func() models.DeviceIdentity
	getSharedDir       func() string
	pendingAutoConnect map[string]chan bool
	pendingRequests    map[string]chan bool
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
		SharedDir:          startupDir,
	}
}

func (s *DesktopServer) SetContext(ctx context.Context)           { s.ctx = ctx }
func (s *DesktopServer) SetCallbacks(cb ServerCallbacks)          { s.callbacks = cb }
func (s *DesktopServer) SetIdentityProvider(fn func() models.DeviceIdentity) { s.getIdentity = fn }
func (s *DesktopServer) SetSharedDirProvider(fn func() string)    { s.getSharedDir = fn }
func (s *DesktopServer) SetAllowEmptyMissingDir(allow bool)       { s.allowEmptyMissing = allow }

func (s *DesktopServer) getBaseDir() string {
	if s.getSharedDir != nil {
		return s.getSharedDir()
	}
	return s.SharedDir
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
	mux.HandleFunc("/api/files/upload", s.authMiddleware(s.handleUpload))
	mux.HandleFunc("/api/files/mkdir", s.authMiddleware(s.handleMkdir))
	mux.HandleFunc("/api/clipboard/share", s.authMiddleware(s.handleClipboardShare))
	mux.HandleFunc("/api/disconnect", s.authMiddleware(s.handleDisconnect))
	mux.HandleFunc("/api/autoconnect", s.authMiddleware(s.handleAutoConnectRequest))
	mux.HandleFunc("/api/autoconnect/disable", s.authMiddleware(s.handleDisableAutoConnect))
	mux.HandleFunc("/api/files/cancel", s.authMiddleware(s.handleCancel))

	http.ListenAndServe(":"+port, corsHandler(mux))
}

func (s *DesktopServer) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clientIP := getClientIP(r)
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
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
					if s.sessionManager.GetOutboundToken(ip) == "" {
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
						s.sessionManager.RemoveSession(ip)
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
	s.mu.Unlock()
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

	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(absPhysical)))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, filepath.Base(absPhysical), info.ModTime(), f)
}

func (s *DesktopServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	absPhysical, _, err := s.resolvePath(r.URL.Query().Get("dir"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	os.MkdirAll(absPhysical, 0755)

	clientIP := getClientIP(r)

	transferCtx, cancelTransfer := context.WithCancel(r.Context())
	unregister := registerTransfer(clientIP, cancelTransfer)
	defer unregister()
	defer cancelTransfer()

	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "Failed to read multipart stream", http.StatusBadRequest)
		return
	}

	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		if part.FormName() == "files" {
			filename := filepath.Base(part.FileName())
			if filename == "" || filename == "." || filename == "/" {
				continue
			}

			dst, err := os.Create(filepath.Join(absPhysical, filename))
			if err == nil {
				_, copyErr := io.Copy(dst, &ctxReader{r: part, ctx: transferCtx})
				dst.Close()

				if copyErr != nil {
					os.Remove(dst.Name())
					continue
				}
			}
		}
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
