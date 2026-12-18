import { useEffect, useRef, useState } from "react";
import { GetDeviceID, RequestConnection } from "../../wailsjs/go/main/App";
import type { Device, DiscoveredDevice } from "../types";
import { loadRecentDevices } from "../utils/deviceUtils";

export function useAutoConnect(
  availableDevices: DiscoveredDevice[],
  connectedDevices: Device[],
  onConnected: (device: DiscoveredDevice) => void,
) {
  const [localId, setLocalId] = useState<string>("");
  const inFlightRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    GetDeviceID().then(setLocalId);
  }, []);

  useEffect(() => {
    if (!localId || availableDevices.length === 0) return;

    const recentList = loadRecentDevices();

    availableDevices.forEach((availableDevice) => {
      const savedDevice = recentList.find(
        (d) =>
          (availableDevice.deviceId && d.deviceId === availableDevice.deviceId) ||
          d.ip === availableDevice.ip,
      );

      if (!savedDevice || !savedDevice.autoConnect) return;
      if (localId <= availableDevice.deviceId) return;

      const isAlreadyConnected = connectedDevices.some(
        (d) =>
          d.ip === availableDevice.ip ||
          (availableDevice.deviceId && d.deviceId === availableDevice.deviceId),
      );
      if (isAlreadyConnected) return;

      const lockKey = availableDevice.deviceId || availableDevice.ip;
      if (inFlightRef.current.has(lockKey)) return;

      inFlightRef.current.add(lockKey);
      RequestConnection(availableDevice.ip, "34931")
        .then((resp) => {
          if (resp.accepted) {
            onConnected(availableDevice);
          }
        })
        .catch((err) => console.error("Auto-connect failed", err))
        .finally(() => {
          inFlightRef.current.delete(lockKey);
        });
    });
  }, [availableDevices, connectedDevices, localId, onConnected]);
}
