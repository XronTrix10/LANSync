//go:build darwin && cgo

package notify

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework UserNotifications

#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>
#include <stdlib.h>

@interface LanSyncNotificationDelegate : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation LanSyncNotificationDelegate
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions options))completionHandler {
    if (@available(macOS 11.0, *)) {
        completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionSound);
    } else {
        completionHandler(UNNotificationPresentationOptionAlert | UNNotificationPresentationOptionSound);
    }
}
@end

static LanSyncNotificationDelegate *lanSyncDelegate = nil;

static int lanSyncHasBundleID(void) {
    @autoreleasepool {
        return ([[NSBundle mainBundle] bundleIdentifier] != nil) ? 1 : 0;
    }
}

static void lanSyncInitNotifications(void) {
    if (!lanSyncHasBundleID()) return;
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            if (lanSyncDelegate == nil) {
                lanSyncDelegate = [[LanSyncNotificationDelegate alloc] init];
            }
            UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
            center.delegate = lanSyncDelegate;
            [center requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
                                  completionHandler:^(BOOL granted, NSError * _Nullable error) {}];
        }
    });
}

static void lanSyncSendNotification(const char *titleCStr, const char *bodyCStr) {
    if (!lanSyncHasBundleID()) return;
    NSString *title = [NSString stringWithUTF8String:titleCStr];
    NSString *body = [NSString stringWithUTF8String:bodyCStr];

    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
            content.title = title;
            content.body = body;
            content.sound = [UNNotificationSound defaultSound];

            NSString *identifier = [[NSUUID UUID] UUIDString];
            UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:identifier
                                                                                  content:content
                                                                                  trigger:nil];
            UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
            if (lanSyncDelegate == nil) {
                lanSyncDelegate = [[LanSyncNotificationDelegate alloc] init];
                center.delegate = lanSyncDelegate;
            }
            [center addNotificationRequest:request withCompletionHandler:nil];
        }
    });
}
*/
import "C"
import (
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"unsafe"
)

var darwinInitOnce sync.Once

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func sendPlatform(title, body string) {
	if C.lanSyncHasBundleID() == 0 {
		// Fallback for unbundled dev binaries (avoid UNUserNotificationCenter crash).
		script := fmt.Sprintf(
			`display notification "%s" with title "%s"`,
			escapeAppleScript(body),
			escapeAppleScript(title),
		)
		_ = exec.Command("osascript", "-e", script).Run()
		return
	}

	darwinInitOnce.Do(func() {
		C.lanSyncInitNotifications()
	})
	cTitle := C.CString(title)
	cBody := C.CString(body)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cBody))
	C.lanSyncSendNotification(cTitle, cBody)
}
