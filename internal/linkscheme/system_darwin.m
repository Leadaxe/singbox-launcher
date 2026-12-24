//go:build darwin

// Ссылки lxbox:// на macOS: кто их открывает (LaunchServices) и приём
// события «открой адрес» (kAEGetURL).

#import <Cocoa/Cocoa.h>
#include <string.h>

// Реализована в system_darwin.go (//export).
extern void launcherLinkOpened(char *link);

char *launcherLinkHandlerPath(const char *scheme) {
    @autoreleasepool {
        NSURL *url = [NSURL URLWithString:[NSString stringWithFormat:@"%s://", scheme]];
        NSURL *app = [[NSWorkspace sharedWorkspace] URLForApplicationToOpenURL:url];
        const char *path = [[app path] UTF8String];
        return path != NULL ? strdup(path) : NULL;
    }
}

// NULL — назначено, иначе текст ошибки (освобождает вызывающий). Звать не с
// главного потока: на macOS 12+ ответ приходит асинхронно.
char *launcherSetLinkHandler(const char *scheme, const char *bundlePath) {
    @autoreleasepool {
        NSString *name = [NSString stringWithUTF8String:scheme];
        NSURL *app = [NSURL fileURLWithPath:[NSString stringWithUTF8String:bundlePath]];
        if (@available(macOS 12.0, *)) {
            dispatch_semaphore_t done = dispatch_semaphore_create(0);
            __block char *failure = NULL;
            [[NSWorkspace sharedWorkspace] setDefaultApplicationAtURL:app
                                                 toOpenURLsWithScheme:name
                                                    completionHandler:^(NSError *error) {
                if (error != nil) {
                    failure = strdup([[error localizedDescription] UTF8String]);
                }
                dispatch_semaphore_signal(done);
            }];
            if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 60 * NSEC_PER_SEC)) != 0) {
                return strdup("macOS did not answer in time");
            }
            return failure;
        }
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
        OSStatus status = LSRegisterURL((CFURLRef)app, true);
        if (status == noErr) {
            status = LSSetDefaultHandlerForURLScheme((CFStringRef)name,
                (CFStringRef)[[NSBundle bundleWithURL:app] bundleIdentifier]);
        }
#pragma clang diagnostic pop
        if (status != noErr) {
            return strdup([[NSString stringWithFormat:@"LaunchServices error %d", (int)status] UTF8String]);
        }
        return NULL;
    }
}

@interface SingboxLauncherLinkEvent : NSObject
@end

@implementation SingboxLauncherLinkEvent

- (void)install {
    [[NSAppleEventManager sharedAppleEventManager] setEventHandler:self
                                                       andSelector:@selector(open:reply:)
                                                     forEventClass:kInternetEventClass
                                                        andEventID:kAEGetURL];
}

- (void)willFinishLaunching:(NSNotification *)note {
    [self install];
}

- (void)open:(NSAppleEventDescriptor *)event reply:(NSAppleEventDescriptor *)reply {
    const char *link = [[[event paramDescriptorForKeyword:keyDirectObject] stringValue] UTF8String];
    if (link != NULL) {
        launcherLinkOpened((char *)link);
    }
}

@end

// Дважды: сразу и по applicationWillFinishLaunching. При запуске AppKit
// ставит свои обработчики событий, а событие с адресом приходит после этого
// уведомления, но до конца запуска.
void launcherInstallLinkEvent(void) {
    static SingboxLauncherLinkEvent *handler = nil;
    if (handler != nil) {
        return;
    }
    handler = [[SingboxLauncherLinkEvent alloc] init];
    [handler install];
    [[NSNotificationCenter defaultCenter] addObserver:handler
                                             selector:@selector(willFinishLaunching:)
                                                 name:NSApplicationWillFinishLaunchingNotification
                                               object:nil];
}
