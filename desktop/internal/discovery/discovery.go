package discovery

import (
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type DiscoveryPacket struct {
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	OS         string `json:"os"`
	Port       string `json:"port"`
}

type DiscoveredDevice struct {
	DeviceID   string    `json:"deviceId"`
	IP         string    `json:"ip"`
	DeviceName string    `json:"deviceName"`
	OS         string    `json:"os"`
	LastSeen   time.Time `json:"-"`
}

var (
	devices  = make(map[string]*DiscoveredDevice)
	mu       sync.RWMutex
	onChange func(devices []DiscoveredDevice)
)

const discoveryPort = 34933

// Start now requires getDeviceID
func Start(getDeviceID func() string, getDeviceName func() string, myOS string, getLocalIPs func() []string, onChangeCallback func(devices []DiscoveredDevice)) {
	onChange = onChangeCallback

	go listenForBroadcasts(getDeviceID, getLocalIPs)
	go broadcastPresence(getDeviceID, getDeviceName, myOS, getLocalIPs)
	go pruneStaleDevices()
}

func getBroadcastAddresses(getLocalIPs func() []string) []string {
	var addresses []string

	if getLocalIPs != nil {
		for _, ipStr := range getLocalIPs() {
			ip := net.ParseIP(ipStr)
			if ip != nil && ip.To4() != nil {
				ip4 := ip.To4()
				bcastIP := make(net.IP, 4)
				copy(bcastIP, ip4)
				bcastIP[3] = 255
				addresses = append(addresses, bcastIP.String())
			}
		}
	}

	interfaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range interfaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
					ip := ipNet.IP.To4()
					mask := ipNet.Mask
					if len(mask) == 4 {
						bcastIP := make(net.IP, 4)
						for i := 0; i < 4; i++ {
							bcastIP[i] = ip[i] | ^mask[i]
						}
						bcastStr := bcastIP.String()

						exists := false
						for _, a := range addresses {
							if a == bcastStr {
								exists = true
								break
							}
						}
						if !exists {
							addresses = append(addresses, bcastStr)
						}
					}
				}
			}
		}
	}

	if len(addresses) == 0 {
		addresses = append(addresses, "255.255.255.255")
	}
	return addresses
}

func broadcastPresence(getDeviceID func() string, getDeviceName func() string, myOS string, getLocalIPs func() []string) {
	for {
		name := getDeviceName()
		id := getDeviceID()
		if name != "" && id != "" {
			packet := DiscoveryPacket{
				DeviceID:   id,
				DeviceName: name,
				OS:         myOS,
				Port:       "34931",
			}

			packetBytes, err := json.Marshal(packet)
			if err == nil {
				conn, err := net.ListenPacket("udp4", ":0")
				if err == nil {
					bcastAddrs := getBroadcastAddresses(getLocalIPs)
					for _, addr := range bcastAddrs {
						destAddr, _ := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", addr, discoveryPort))
						if destAddr != nil {
							conn.WriteTo(packetBytes, destAddr)
						}
					}
					globalAddr, _ := net.ResolveUDPAddr("udp4", fmt.Sprintf("255.255.255.255:%d", discoveryPort))
					if globalAddr != nil {
						conn.WriteTo(packetBytes, globalAddr)
					}
					conn.Close()
				}
			}
		}
		time.Sleep(3 * time.Second)
	}
}

func listenForBroadcasts(getDeviceID func() string, getLocalIPs func() []string) {
	addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("0.0.0.0:%d", discoveryPort))
	if err != nil {
		return
	}

	for {
		conn, err := net.ListenUDP("udp4", addr)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}

		buffer := make([]byte, 1024)
		for {
			n, peer, err := conn.ReadFromUDP(buffer)
			if err != nil {
				break
			}

			var packet DiscoveryPacket
			if err := json.Unmarshal(buffer[:n], &packet); err == nil && packet.DeviceID != "" {

				// ── 1. BULLETPROOF ID FILTER ──
				// If this packet came from ourselves, drop it instantly.
				if getDeviceID != nil && packet.DeviceID == getDeviceID() {
					continue
				}

				ip := peer.IP.String()

				// Normalize IPv6-mapped IPv4 addresses to standard IPv4
				if after, ok := strings.CutPrefix(ip, "::ffff:"); ok {
					ip = after
				}

				// ── 2. FALLBACK IP FILTER ──
				if getLocalIPs != nil {
					isSelf := slices.Contains(getLocalIPs(), ip) || ip == "127.0.0.1" || ip == "::1"
					if isSelf {
						continue
					}
				}

				mu.Lock()
				d, exists := devices[packet.DeviceID]
				if !exists {
					devices[packet.DeviceID] = &DiscoveredDevice{
						DeviceID:   packet.DeviceID,
						IP:         ip,
						DeviceName: packet.DeviceName,
						OS:         packet.OS,
						LastSeen:   time.Now(),
					}
				} else {
					d.LastSeen = time.Now()
					d.IP = ip
					d.DeviceName = packet.DeviceName
					d.OS = packet.OS
				}
				mu.Unlock()

				notifyChange()
			}
		}
		conn.Close()
	}
}

func pruneStaleDevices() {
	for {
		time.Sleep(5 * time.Second)
		mu.Lock()
		now := time.Now()
		triggerUpdate := false

		for id, device := range devices {
			if now.Sub(device.LastSeen) > 15*time.Second {
				delete(devices, id)
				triggerUpdate = true
			}
		}
		mu.Unlock()

		if triggerUpdate {
			notifyChange()
		}
	}
}

func notifyChange() {
	if onChange == nil {
		return
	}

	mu.RLock()
	list := make([]DiscoveredDevice, 0, len(devices))
	for _, dev := range devices {
		list = append(list, *dev)
	}
	mu.RUnlock()

	sort.Slice(list, func(i, j int) bool {
		ni := strings.ToLower(list[i].DeviceName)
		nj := strings.ToLower(list[j].DeviceName)
		if ni != nj {
			return ni < nj
		}
		return list[i].IP < list[j].IP
	})

	onChange(list)
}
