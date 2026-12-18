/** Sends a native OS notification via the Go backend (with Web Notification fallback). */
export function sendOSNotification(title: string, body: string): void {
  const goApp = (window as any)?.go?.main?.App;
  if (typeof goApp?.SendNotification === "function") {
    goApp.SendNotification(title, body);
    return;
  }
  if (!("Notification" in window)) return;
  if (Notification.permission === "granted") {
    new Notification(title, { body });
  }
}
