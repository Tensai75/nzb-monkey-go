#import <AppKit/AppKit.h>

@interface NZBMonkeyAppDelegate : NSObject <NSApplicationDelegate>
@property(nonatomic, strong) NSMutableArray<NSTask *> *activeTasks;
@property(nonatomic) BOOL receivedURL;
@end

@implementation NZBMonkeyAppDelegate

- (instancetype)init {
    self = [super init];
    if (self) {
        _activeTasks = [NSMutableArray array];
    }
    return self;
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    (void)notification;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(NSEC_PER_SEC)),
                   dispatch_get_main_queue(), ^{
        if (!self.receivedURL && self.activeTasks.count == 0) {
            [self showAlert:@"NZB Monkey Go handles nzblnk links."
            informativeText:@"Open an nzblnk:// link in your browser to download its NZB file."];
            [NSApp terminate:nil];
        }
    });
}

- (void)application:(NSApplication *)application openURLs:(NSArray<NSURL *> *)urls {
    (void)application;
    for (NSURL *url in urls) {
        if ([[url.scheme lowercaseString] isEqualToString:@"nzblnk"]) {
            self.receivedURL = YES;
            [self runCLIWithURL:url.absoluteString];
        }
    }
}

- (void)runCLIWithURL:(NSString *)url {
    NSURL *cliURL = [[NSBundle.mainBundle.bundleURL
        URLByAppendingPathComponent:@"Contents"]
        URLByAppendingPathComponent:@"MacOS/nzb-monkey-go"];
    NSTask *task = [[NSTask alloc] init];
    task.launchPath = cliURL.path;
    task.arguments = @[ url ];
    task.currentDirectoryPath = cliURL.URLByDeletingLastPathComponent.path;

    NSURL *logURL = nil;
    @try {
        logURL = [self configureLogForTask:task];
        [self.activeTasks addObject:task];
        __weak NSTask *weakTask = task;
        __weak typeof(self) weakSelf = self;
        task.terminationHandler = ^(NSTask *finishedTask) {
            dispatch_async(dispatch_get_main_queue(), ^{
                typeof(self) strongSelf = weakSelf;
                if (strongSelf == nil) {
                    return;
                }
                NSTask *strongTask = weakTask;
                if (strongTask != nil) {
                    [strongSelf.activeTasks removeObjectIdenticalTo:strongTask];
                }
                if (finishedTask.terminationStatus != 0) {
                    [strongSelf showAlert:@"NZB Monkey Go could not process the link."
                          informativeText:[NSString stringWithFormat:@"Details were written to %@.",
                                                                      logURL.path]];
                }
                if (strongSelf.activeTasks.count == 0) {
                    [NSApp terminate:nil];
                }
            });
        };
        [task launch];
    } @catch (NSException *exception) {
        [self.activeTasks removeObjectIdenticalTo:task];
        [self showAlert:@"NZB Monkey Go could not start."
        informativeText:exception.reason ?: @"Unknown error"];
        [NSApp terminate:nil];
    }
}

- (NSURL *)configureLogForTask:(NSTask *)task {
    NSFileManager *fileManager = NSFileManager.defaultManager;
    NSURL *logsDirectory = [[fileManager homeDirectoryForCurrentUser]
        URLByAppendingPathComponent:@"Library/Logs"];
    NSError *error = nil;
    if (![fileManager createDirectoryAtURL:logsDirectory
               withIntermediateDirectories:YES
                                attributes:nil
                                     error:&error]) {
        @throw [NSException exceptionWithName:@"NZBMonkeyLogError"
                                       reason:error.localizedDescription
                                     userInfo:nil];
    }

    NSURL *logURL = [logsDirectory URLByAppendingPathComponent:@"nzb-monkey-go.log"];
    if (![fileManager fileExistsAtPath:logURL.path]) {
        [fileManager createFileAtPath:logURL.path contents:nil attributes:nil];
    }
    NSFileHandle *handle = [NSFileHandle fileHandleForWritingAtPath:logURL.path];
    if (handle == nil) {
        @throw [NSException exceptionWithName:@"NZBMonkeyLogError"
                                       reason:@"Unable to open the NZB Monkey Go log file."
                                     userInfo:nil];
    }
    [handle seekToEndOfFile];
    NSString *marker = [NSString stringWithFormat:@"\n--- nzblnk request %@ ---\n", NSDate.date];
    [handle writeData:[marker dataUsingEncoding:NSUTF8StringEncoding]];
    task.standardOutput = handle;
    task.standardError = handle;
    return logURL;
}

- (void)showAlert:(NSString *)message informativeText:(NSString *)informativeText {
    [NSApp activateIgnoringOtherApps:YES];
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = message;
    alert.informativeText = informativeText;
    alert.alertStyle = NSAlertStyleWarning;
    [alert runModal];
}

@end

int main(int argc, const char *argv[]) {
    (void)argc;
    (void)argv;
    @autoreleasepool {
        NSApplication *application = NSApplication.sharedApplication;
        NZBMonkeyAppDelegate *delegate = [[NZBMonkeyAppDelegate alloc] init];
        [application setActivationPolicy:NSApplicationActivationPolicyAccessory];
        application.delegate = delegate;
        [application run];
    }
    return 0;
}
